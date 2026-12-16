package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/postgres/pgdb"
	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

const agregadoRecibo = "RECIBO"

// GuardarRecibo implementa ports.Lote.
func (l *lote) GuardarRecibo(ctx context.Context, r domain.Recibo) ([]ports.EIACRecordError, error) {
	return l.enPuntoDeGuardado(ctx, "el recibo "+r.NumeroRecibo, func(q *pgdb.Queries) ([]ports.EIACRecordError, error) {
		return l.guardarRecibo(ctx, q, r)
	})
}

func (l *lote) guardarRecibo(ctx context.Context, q *pgdb.Queries, r domain.Recibo) ([]ports.EIACRecordError, error) {
	polizaID, incs, err := l.polizaCargada(ctx, q, r.CompaniaDGS, r.NumeroPoliza, r.Certificado, "el recibo "+r.NumeroRecibo)
	if err != nil || incs != nil {
		return incs, err
	}

	anterior, err := q.GetReciboByNumero(ctx, pgdb.GetReciboByNumeroParams{PolizaID: polizaID, NumeroRecibo: r.NumeroRecibo})
	existe := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("buscar recibo: %w", err)
	}

	fila, err := q.UpsertRecibo(ctx, pgdb.UpsertReciboParams{
		PolizaID:         polizaID,
		NumeroRecibo:     r.NumeroRecibo,
		Tipo:             texto(string(r.Tipo)),
		Estado:           string(r.EstadoAlGuardar(domain.EstadoRecibo(anterior.Estado))),
		FechaEfecto:      fecha(&r.FechaEfecto),
		FechaVencimiento: fecha(r.FechaVencimiento),
		PrimaNeta:        importe(r.PrimaNeta),
		Impuestos:        importe(r.Impuestos),
		PrimaTotal:       importe(&r.PrimaTotal),
		Comision:         importe(r.Comision),
		FicheroID:        uuid.NullUUID{UUID: l.ficheroID, Valid: true},
		LiquidadoCia:     r.Liquidado,
		FechaLiquidacion: fecha(r.FechaLiquidacion),
		RetenidoCia:      r.Retenido,
	})
	if err != nil {
		return nil, fmt.Errorf("guardar recibo: %w", err)
	}

	objetoCambia, err := l.guardarObjeto(ctx, q, agregadoRecibo, fila.ID, r.Objeto, true)
	if err != nil {
		return nil, err
	}
	if objetoCambia || fila.Insertado || !existe || !fila.ActualizadoEn.Time.Equal(anterior.ActualizadoEn.Time) {
		if err := l.encolar(ctx, q, agregadoRecibo, fila.ID); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

// polizaCargada busca la póliza de un recibo o siniestro (que debe estar ya
// en la cartera). Si la compañía o la póliza no están, devuelve un ERROR del
// registro en lugar del id.
func (l *lote) polizaCargada(ctx context.Context, q *pgdb.Queries, dgs, numero, certificado, que string) (uuid.UUID, []ports.EIACRecordError, error) {
	companiaID, ok, err := l.compania(ctx, q, dgs)
	if err != nil {
		return uuid.Nil, nil, err
	}
	if !ok {
		return uuid.Nil, errorRegistro(ports.CodCompaniaDesconocida, "la compañía %s no está en el catálogo", dgs), nil
	}
	pol, err := q.GetPolizaByNumero(ctx, pgdb.GetPolizaByNumeroParams{
		CompaniaID: companiaID, NumeroPoliza: numero, Certificado: certificado,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, errorRegistro(ports.CodPolizaDesconocida,
			"la póliza %s de la compañía %s no está en la cartera: %s se descarta",
			numeroConCertificado(numero, certificado), dgs, que), nil
	}
	if err != nil {
		return uuid.Nil, nil, fmt.Errorf("buscar póliza: %w", err)
	}
	return pol.ID, nil, nil
}

func numeroConCertificado(numero, certificado string) string {
	if certificado == "" {
		return numero
	}
	return numero + "-" + certificado
}
