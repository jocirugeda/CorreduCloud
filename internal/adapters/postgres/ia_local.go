package postgres

import (
	"context"

	"github.com/google/uuid"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/postgres/pgdb"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

var _ ports.CorpusIARepo = (*Repository)(nil)

// CorpusIA implementa ports.CorpusIARepo: toda la cartera en una misma
// instantánea (REPEATABLE READ), para que la wiki no mezcle dos ingestas.
func (r *Repository) CorpusIA(ctx context.Context) (ports.CorpusIA, error) {
	var out ports.CorpusIA
	tx, err := r.abrirLectura(ctx)
	if err != nil {
		return out, infra(err, "corpus IA: abrir transacción")
	}
	defer tx.Rollback(ctx) //nolint:errcheck // solo lectura
	q := pgdb.New(tx)

	if out.Clientes, err = personasAgenda(ctx, q); err != nil {
		return out, err
	}

	polizas, err := q.ListPolizasIA(ctx)
	if err != nil {
		return out, infra(err, "corpus IA: pólizas")
	}
	out.Polizas = make([]ports.PolizaIA, len(polizas))
	indice := make(map[uuid.UUID]int, len(polizas))
	for i, row := range polizas {
		p := row.Poliza
		out.Polizas[i] = ports.PolizaIA{
			ID:                 p.ID,
			CompaniaDGS:        row.CompaniaDgs,
			CompaniaNombre:     row.CompaniaNombre,
			RamoCodigo:         row.RamoCodigo,
			RamoNombre:         row.RamoNombre,
			DatosSalud:         row.DatosSalud,
			Numero:             p.NumeroPoliza,
			Certificado:        p.Certificado,
			Estado:             p.Estado,
			Producto:           p.Producto.String,
			DescripcionRiesgo:  p.DescripcionRiesgo.String,
			FormaPago:          p.FormaPago.String,
			FechaEfecto:        fechaBD(p.FechaEfecto),
			FechaVencimiento:   fechaBD(p.FechaVencimiento),
			FechaEfectoInicial: fechaBD(p.FechaEfectoInicial),
			PrimaTotal:         importeBD(p.PrimaTotal),
			NuevaProduccion:    p.NuevaProduccion,
			Actualizado:        p.ActualizadoEn.Time,
		}
		indice[p.ID] = i
	}

	intervinientes, err := q.ListIntervinientesIA(ctx)
	if err != nil {
		return out, infra(err, "corpus IA: intervinientes")
	}
	for _, iv := range intervinientes {
		if i, ok := indice[iv.PolizaID]; ok {
			out.Polizas[i].Intervinientes = append(out.Polizas[i].Intervinientes,
				ports.IntervinienteIA{ClienteID: iv.ClienteID, Rol: iv.Rol})
		}
	}

	recibos, err := q.ListRecibosIA(ctx)
	if err != nil {
		return out, infra(err, "corpus IA: recibos")
	}
	for _, rc := range recibos {
		if i, ok := indice[rc.PolizaID]; ok {
			out.Polizas[i].Recibos = append(out.Polizas[i].Recibos, ports.ReciboIA{
				Numero:           rc.NumeroRecibo,
				Tipo:             rc.Tipo.String,
				Estado:           rc.Estado,
				FechaEfecto:      fechaBD(rc.FechaEfecto),
				FechaVencimiento: fechaBD(rc.FechaVencimiento),
				PrimaNeta:        importeBD(rc.PrimaNeta),
				Impuestos:        importeBD(rc.Impuestos),
				PrimaTotal:       importeBD(rc.PrimaTotal),
				Comision:         importeBD(rc.Comision),
				LiquidadoCia:     rc.LiquidadoCia,
				Actualizado:      rc.ActualizadoEn.Time,
			})
		}
	}

	siniestros, err := q.ListSiniestrosIA(ctx)
	if err != nil {
		return out, infra(err, "corpus IA: siniestros")
	}
	for _, s := range siniestros {
		if i, ok := indice[s.PolizaID]; ok {
			out.Polizas[i].Siniestros = append(out.Polizas[i].Siniestros, ports.SiniestroIA{
				Numero:          s.NumeroSiniestro,
				Estado:          s.Estado,
				FechaOcurrencia: fechaBD(s.FechaOcurrencia),
				FechaApertura:   fechaBD(s.FechaApertura),
				FechaCierre:     fechaBD(s.FechaCierre),
				Descripcion:     s.Descripcion.String,
				ImporteReserva:  importeBD(s.ImporteReserva),
				ImportePagado:   importeBD(s.ImportePagado),
				Actualizado:     s.ActualizadoEn.Time,
			})
		}
	}
	return out, tx.Commit(ctx)
}
