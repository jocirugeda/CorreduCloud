package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/postgres/pgdb"
	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// GuardarSiniestro implementa ports.Lote.
func (l *lote) GuardarSiniestro(ctx context.Context, s domain.Siniestro) ([]ports.EIACRecordError, error) {
	return l.enPuntoDeGuardado(ctx, "el siniestro "+s.NumeroSiniestro, func(q *pgdb.Queries) ([]ports.EIACRecordError, error) {
		return l.guardarSiniestro(ctx, q, s)
	})
}

func (l *lote) guardarSiniestro(ctx context.Context, q *pgdb.Queries, s domain.Siniestro) ([]ports.EIACRecordError, error) {
	pol, incs, err := l.polizaCargada(ctx, q, s.CompaniaDGS, s.NumeroPoliza, s.Certificado, "el siniestro "+s.NumeroSiniestro)
	if err != nil || incs != nil {
		return incs, err
	}

	anterior, err := q.GetSiniestroByNumero(ctx, pgdb.GetSiniestroByNumeroParams{PolizaID: pol, NumeroSiniestro: s.NumeroSiniestro})
	existe := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("buscar siniestro: %w", err)
	}

	fila, err := q.UpsertSiniestro(ctx, pgdb.UpsertSiniestroParams{
		PolizaID:        pol,
		NumeroSiniestro: s.NumeroSiniestro,
		FechaOcurrencia: fecha(&s.FechaOcurrencia),
		FechaApertura:   fecha(s.FechaApertura),
		FechaCierre:     fecha(s.FechaCierre),
		Estado:          string(s.Estado),
		Descripcion:     texto(s.Descripcion),
		ImporteReserva:  importe(s.ImporteReserva),
		ImportePagado:   importe(s.ImportePagado),
	})
	if err != nil {
		return nil, fmt.Errorf("guardar siniestro: %w", err)
	}

	objetoCambia, err := l.guardarObjeto(ctx, q, agregadoSiniestro, fila.ID, s.Objeto, false)
	if err != nil {
		return nil, err
	}
	if objetoCambia || fila.Insertado || !existe || !fila.ActualizadoEn.Time.Equal(anterior.ActualizadoEn.Time) {
		if err := l.encolar(ctx, q, agregadoSiniestro, fila.ID); err != nil {
			return nil, err
		}
	}
	return nil, nil
}
