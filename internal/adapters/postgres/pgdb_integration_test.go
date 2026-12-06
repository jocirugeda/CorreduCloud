package postgres_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/postgres/pgdb"
)

// Los tests de integración necesitan una base de datos migrada y con semillas:
//
//	make db-up migrate-up seed
//	TEST_DB_DSN=postgres://corredu:corredu@localhost:5432/corredu?sslmode=disable go test ./internal/adapters/postgres/...
//
// Cada test trabaja dentro de una transacción que se revierte al terminar.
func beginTx(t *testing.T) (context.Context, pgx.Tx) {
	t.Helper()

	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TEST_DB_DSN no definido: se omite el test de integración")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("conectar a %s: %v", dsn, err)
	}
	t.Cleanup(func() {
		if err := conn.Close(context.Background()); err != nil {
			t.Errorf("cerrar conexión: %v", err)
		}
	})

	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("iniciar transacción: %v", err)
	}
	t.Cleanup(func() {
		if err := tx.Rollback(context.Background()); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Errorf("revertir transacción: %v", err)
		}
	})

	return ctx, tx
}

func date(t *testing.T, s string) pgtype.Date {
	t.Helper()

	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatalf("fecha %q: %v", s, err)
	}
	return pgtype.Date{Time: d, Valid: true}
}

func polizaParams(t *testing.T, ctx context.Context, q *pgdb.Queries) pgdb.UpsertPolizaParams {
	t.Helper()

	compania, err := q.GetCompaniaByCodigoDGS(ctx, "C0058")
	if err != nil {
		t.Fatalf("obtener compañía semilla (¿falta make seed?): %v", err)
	}
	ramo, err := q.GetRamoByCodigo(ctx, "AUTOS")
	if err != nil {
		t.Fatalf("obtener ramo semilla: %v", err)
	}

	return pgdb.UpsertPolizaParams{
		CompaniaID:       compania.ID,
		RamoID:           ramo.ID,
		NumeroPoliza:     "TEST-0960123456",
		Estado:           "VIGENTE",
		FechaEfecto:      date(t, "2026-03-01"),
		FechaVencimiento: date(t, "2027-03-01"),
		FormaPago:        pgtype.Text{String: "ANUAL", Valid: true},
	}
}

func TestUpsertPolizaIdempotente(t *testing.T) {
	ctx, tx := beginTx(t)
	q := pgdb.New(tx)
	params := polizaParams(t, ctx, q)

	first, err := q.UpsertPoliza(ctx, params)
	if err != nil {
		t.Fatalf("primer upsert: %v", err)
	}
	if !first.Insertado {
		t.Fatal("primer upsert: se esperaba una inserción")
	}

	same, err := q.UpsertPoliza(ctx, params)
	if err != nil {
		t.Fatalf("segundo upsert: %v", err)
	}
	if same.Insertado || same.ID != first.ID {
		t.Fatalf("segundo upsert: se esperaba actualizar la fila %s, se obtuvo %s (insertado=%v)",
			first.ID, same.ID, same.Insertado)
	}
	if !same.ActualizadoEn.Time.Equal(first.ActualizadoEn.Time) {
		t.Errorf("reingesta sin cambios: actualizado_en cambió de %v a %v",
			first.ActualizadoEn.Time, same.ActualizadoEn.Time)
	}

	params.Estado = "ANULADA"
	changed, err := q.UpsertPoliza(ctx, params)
	if err != nil {
		t.Fatalf("upsert con cambios: %v", err)
	}
	if !changed.ActualizadoEn.Time.After(first.ActualizadoEn.Time) {
		t.Errorf("upsert con cambios: actualizado_en no avanzó (%v)", changed.ActualizadoEn.Time)
	}

	var rows int
	err = tx.QueryRow(ctx,
		"SELECT count(*) FROM poliza WHERE compania_id = $1 AND numero_poliza = $2",
		params.CompaniaID, params.NumeroPoliza).Scan(&rows)
	if err != nil {
		t.Fatalf("contar pólizas: %v", err)
	}
	if rows != 1 {
		t.Errorf("se esperaba 1 fila, hay %d", rows)
	}
}

func TestInsertFicheroEIACDuplicado(t *testing.T) {
	ctx, tx := beginTx(t)
	q := pgdb.New(tx)

	params := pgdb.InsertFicheroEIACParams{
		NombreOriginal: "polizas.xml",
		Sha256:         strings.Repeat("ab", 32),
		VersionEiac:    "V06",
		TipoMensaje:    pgtype.Text{String: "POLIZA", Valid: true},
	}

	if _, err := q.InsertFicheroEIAC(ctx, params); err != nil {
		t.Fatalf("primer registro: %v", err)
	}

	_, err := q.InsertFicheroEIAC(ctx, params)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("fichero duplicado: se esperaba pgx.ErrNoRows, se obtuvo %v", err)
	}
}

func TestVencimientosUsaIndiceParcial(t *testing.T) {
	ctx, tx := beginTx(t)

	// Con tablas casi vacías el planificador prefiere un seq scan; se desactiva
	// para comprobar que el índice parcial es aplicable a la consulta.
	if _, err := tx.Exec(ctx, "SET LOCAL enable_seqscan = off"); err != nil {
		t.Fatalf("desactivar seqscan: %v", err)
	}

	rows, err := tx.Query(ctx, `EXPLAIN SELECT * FROM poliza
		WHERE estado = 'VIGENTE'
		  AND fecha_vencimiento BETWEEN current_date AND current_date + 60`)
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	plan, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("leer plan: %v", err)
	}

	if !strings.Contains(strings.Join(plan, "\n"), "poliza_vencimiento_vigente_idx") {
		t.Errorf("el plan no usa poliza_vencimiento_vigente_idx:\n%s", strings.Join(plan, "\n"))
	}
}

func TestDocumentoRequiereVinculo(t *testing.T) {
	ctx, tx := beginTx(t)
	q := pgdb.New(tx)

	_, err := q.UpsertDocumento(ctx, pgdb.UpsertDocumentoParams{
		Tipo:     "OTRO",
		NcFileID: pgtype.Text{String: "999999", Valid: true},
		NcPath:   "/Clientes/huérfano.pdf",
	})
	if err == nil || !strings.Contains(err.Error(), "documento_vinculo_ck") {
		t.Fatalf("se esperaba violación de documento_vinculo_ck, se obtuvo %v", err)
	}
}
