package postgres_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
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
	ramo, err := q.GetRamoByCodigo(ctx, "2101")
	if err != nil {
		t.Fatalf("obtener ramo semilla: %v", err)
	}

	return pgdb.UpsertPolizaParams{
		CompaniaID:         compania.ID,
		RamoID:             ramo.ID,
		NumeroPoliza:       "TEST-0960123456",
		Estado:             "VIGENTE",
		FechaEfecto:        date(t, "2026-03-01"),
		FechaEfectoInicial: date(t, "2026-03-01"),
		FechaVencimiento:   date(t, "2027-03-01"),
		FormaPago:          pgtype.Text{String: "ANUAL", Valid: true},
	}
}

// TestNuevaProduccion comprueba la columna generada poliza.nueva_produccion
// con los mismos casos que domain.Poliza.NuevaProduccion, y las restricciones
// de las fechas.
func TestNuevaProduccion(t *testing.T) {
	ctx, tx := beginTx(t)
	q := pgdb.New(tx)
	nula := pgtype.Date{}

	casos := []struct {
		name                  string
		efecto, inicial, venc string
		primerVto             pgtype.Date
		want                  bool
	}{
		{name: "alta", efecto: "2026-03-01", inicial: "2026-03-01", venc: "2027-03-01", primerVto: nula, want: true},
		{name: "suplemento", efecto: "2026-09-15", inicial: "2026-03-01", venc: "2027-03-01", primerVto: nula, want: true},
		{name: "renovada", efecto: "2027-03-01", inicial: "2026-03-01", venc: "2028-03-01", primerVto: nula, want: false},
		{name: "29 de febrero", efecto: "2029-02-28", inicial: "2028-02-29", venc: "2030-02-28", primerVto: nula, want: false},
		{name: "vencimiento ajustado", efecto: "2027-01-01", inicial: "2026-03-15", venc: "2028-01-01", primerVto: date(t, "2027-01-01"), want: false},
	}
	params := polizaParams(t, ctx, q)
	for _, c := range casos {
		params.FechaEfecto = date(t, c.efecto)
		params.FechaEfectoInicial = date(t, c.inicial)
		params.FechaVencimiento = date(t, c.venc)
		params.FechaPrimerVencimiento = c.primerVto
		fila, err := q.UpsertPoliza(ctx, params)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if fila.NuevaProduccion != c.want {
			t.Errorf("%s: nueva_produccion = %v, se esperaba %v", c.name, fila.NuevaProduccion, c.want)
		}
	}

	incoherentes := []struct {
		name  string
		mutar func(*pgdb.UpsertPolizaParams)
	}{
		{"efecto inicial posterior", func(p *pgdb.UpsertPolizaParams) { p.FechaEfectoInicial = date(t, "2030-01-01") }},
		{"primer vencimiento = efecto inicial", func(p *pgdb.UpsertPolizaParams) { p.FechaPrimerVencimiento = p.FechaEfectoInicial }},
	}
	for _, c := range incoherentes {
		// Punto de guardado: el error de la restricción aborta la transacción.
		sp, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		p := polizaParams(t, ctx, pgdb.New(sp))
		p.NumeroPoliza = "TEST-INCOHERENTE"
		c.mutar(&p)
		if _, err := pgdb.New(sp).UpsertPoliza(ctx, p); err == nil {
			t.Errorf("%s: la base de datos lo acepta", c.name)
		}
		if err := sp.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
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
		Tipo:      "OTRO",
		VaultPath: "Clientes/huérfano.pdf",
	})
	if err == nil || !strings.Contains(err.Error(), "documento_vinculo_ck") {
		t.Fatalf("se esperaba violación de documento_vinculo_ck, se obtuvo %v", err)
	}
}

func TestCertificadosDeColectiva(t *testing.T) {
	ctx, tx := beginTx(t)
	q := pgdb.New(tx)
	params := polizaParams(t, ctx, q)
	params.NumeroPoliza = "COL-0001"

	ids := map[string]uuid.UUID{}
	for _, cert := range []string{"", "CERT-1", "CERT-2", "CERT-1"} {
		params.Certificado = cert
		p, err := q.UpsertPoliza(ctx, params)
		if err != nil {
			t.Fatalf("upsert certificado %q: %v", cert, err)
		}
		if prev, ok := ids[cert]; ok && prev != p.ID {
			t.Errorf("certificado %q: se esperaba la fila %s, se obtuvo %s", cert, prev, p.ID)
		}
		ids[cert] = p.ID
	}
	if len(ids) != 3 {
		t.Errorf("se esperaban 3 pólizas distintas (individual y 2 certificados), hay %d", len(ids))
	}

	p, err := q.GetPolizaByNumero(ctx, pgdb.GetPolizaByNumeroParams{
		CompaniaID: params.CompaniaID, NumeroPoliza: "COL-0001", Certificado: "CERT-2",
	})
	if err != nil || p.ID != ids["CERT-2"] {
		t.Errorf("GetPolizaByNumero(CERT-2) = %s, %v; se esperaba %s", p.ID, err, ids["CERT-2"])
	}
}

func TestAuditoria(t *testing.T) {
	ctx, tx := beginTx(t)
	q := pgdb.New(tx)

	if err := q.SetAutorAuditoria(ctx, "ingesta:test.xml"); err != nil {
		t.Fatalf("fijar autor: %v", err)
	}
	params := pgdb.UpsertClienteParams{
		TipoDocumento: "NIF", Documento: "00000000T", TipoPersona: "F", Nombre: "Ana",
		Apellido1: pgtype.Text{String: "Ruiz", Valid: true},
	}
	cli, err := q.UpsertCliente(ctx, params)
	if err != nil {
		t.Fatalf("alta de cliente: %v", err)
	}
	// Reingesta sin cambios: no debe dejar rastro.
	if _, err := q.UpsertCliente(ctx, params); err != nil {
		t.Fatalf("reingesta: %v", err)
	}
	params.Apellido1 = pgtype.Text{String: "Ruiz Gil", Valid: true}
	if _, err := q.UpsertCliente(ctx, params); err != nil {
		t.Fatalf("cambio de apellido: %v", err)
	}

	regs, err := q.ListAuditoriaRegistro(ctx, pgdb.ListAuditoriaRegistroParams{
		Tabla: "cliente", RegistroID: pgtype.Text{String: cli.ID.String(), Valid: true},
	})
	if err != nil {
		t.Fatalf("leer auditoría: %v", err)
	}
	if len(regs) != 2 || regs[0].Accion != "INSERT" || regs[1].Accion != "UPDATE" {
		t.Fatalf("se esperaban INSERT y UPDATE, hay %+v", regs)
	}
	upd := regs[1]
	if upd.Autor != "ingesta:test.xml" || !upd.ClienteID.Valid || upd.ClienteID.UUID != cli.ID {
		t.Errorf("registro de auditoría = %+v", upd)
	}
	if string(upd.DatosAntes) != `{"apellido1": "Ruiz"}` || string(upd.DatosDespues) != `{"apellido1": "Ruiz Gil"}` {
		t.Errorf("solo debería guardar el campo cambiado: antes %s, después %s", upd.DatosAntes, upd.DatosDespues)
	}

	n, err := q.DeleteAuditoriaCliente(ctx, uuid.NullUUID{UUID: cli.ID, Valid: true})
	if err != nil || n != 2 {
		t.Errorf("supresión RGPD: borrados %d, %v; se esperaban 2", n, err)
	}
}

func TestContactoPrincipal(t *testing.T) {
	ctx, tx := beginTx(t)
	q := pgdb.New(tx)

	cli, err := q.UpsertCliente(ctx, pgdb.UpsertClienteParams{
		TipoDocumento: "NIF", Documento: "00000001R", TipoPersona: "F", Nombre: "Luis",
	})
	if err != nil {
		t.Fatalf("alta de cliente: %v", err)
	}

	guardar := func(valor string, principal bool) {
		t.Helper()
		if principal {
			err := q.ClearContactoPrincipal(ctx, pgdb.ClearContactoPrincipalParams{ClienteID: cli.ID, Tipo: "MOVIL", Valor: valor})
			if err != nil {
				t.Fatalf("desmarcar principal: %v", err)
			}
		}
		_, err := q.UpsertContactoCliente(ctx, pgdb.UpsertContactoClienteParams{
			ClienteID: cli.ID, Tipo: "MOVIL", Valor: valor, Principal: principal,
		})
		if err != nil {
			t.Fatalf("guardar contacto %s: %v", valor, err)
		}
	}
	guardar("+34600000001", true)  // como tomador
	guardar("+34600000001", false) // el mismo, como asegurado: conserva la marca
	guardar("+34600000002", false) // otro, como conductor
	guardar("+34600000003", true)  // nuevo móvil como tomador: pasa a principal

	contactos, err := q.ListContactosCliente(ctx, cli.ID)
	if err != nil {
		t.Fatalf("listar contactos: %v", err)
	}
	var principales []string
	for _, c := range contactos {
		if c.Principal {
			principales = append(principales, c.Valor)
		}
	}
	if len(contactos) != 3 || strings.Join(principales, ",") != "+34600000003" {
		t.Errorf("contactos = %+v; se esperaba solo +34600000003 como principal", contactos)
	}
}

func TestMoverDocumentosCarpeta(t *testing.T) {
	ctx, tx := beginTx(t)
	q := pgdb.New(tx)

	cli, err := q.UpsertCliente(ctx, pgdb.UpsertClienteParams{
		TipoDocumento: "NIF", Documento: "00000002W", TipoPersona: "F", Nombre: "Ana",
	})
	if err != nil {
		t.Fatalf("alta de cliente: %v", err)
	}

	antigua := "Clientes/00000002W - ANA"
	nueva := "Clientes/00000002W - ANA RUIZ"
	rutas := []string{
		antigua + "/00000002W - ANA.md",
		antigua + "/Documentación/DNI.pdf",
		antigua + " BIS/otro.md", // comparte prefijo pero es otra carpeta: no se mueve
	}
	for _, ruta := range rutas {
		_, err := q.UpsertDocumento(ctx, pgdb.UpsertDocumentoParams{
			ClienteID: uuid.NullUUID{UUID: cli.ID, Valid: true},
			Tipo:      "OTRO",
			VaultPath: ruta,
		})
		if err != nil {
			t.Fatalf("alta de documento %s: %v", ruta, err)
		}
	}

	movidos, err := q.MoverDocumentosCarpeta(ctx, pgdb.MoverDocumentosCarpetaParams{
		CarpetaNueva: nueva, CarpetaAntigua: antigua,
	})
	if err != nil {
		t.Fatalf("mover documentos: %v", err)
	}
	if movidos != 2 {
		t.Fatalf("documentos movidos = %d, se esperaban 2", movidos)
	}

	for _, ruta := range []string{nueva + "/Documentación/DNI.pdf", antigua + " BIS/otro.md"} {
		if _, err := q.GetDocumentoByVaultPath(ctx, ruta); err != nil {
			t.Errorf("no se encuentra %s: %v", ruta, err)
		}
	}
}
