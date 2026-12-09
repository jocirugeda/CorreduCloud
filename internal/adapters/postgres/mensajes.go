package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/postgres/pgdb"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

const agregadoSiniestro = "SINIESTRO"

// Tipos de documento (documento.tipo) de los adjuntos según su clase EIAC
// (claves_clasedocumento). Las clases sin tipo propio van como OTRO; la clase
// original se guarda en documento.clase_eiac.
var tipoDocumentoClase = map[string]string{
	"SIN-03": "PARTE", // parte amistoso
}

// guardarMensaje guarda la nota del mensaje en su siniestro y registra sus
// adjuntos, que copiar deja en el vault.
func (l *lote) guardarMensaje(ctx context.Context, q *pgdb.Queries, m ports.EIACMensaje, copiar ports.CopiarAdjunto) ([]ports.EIACRecordError, error) {
	companiaID, ok, err := l.compania(ctx, q, m.CompaniaDGS)
	if err != nil {
		return nil, err
	}
	if !ok {
		return errorRegistro(ports.CodCompaniaDesconocida, "la compañía %s no está en el catálogo", m.CompaniaDGS), nil
	}

	sins, err := q.ListSiniestrosByNumero(ctx, pgdb.ListSiniestrosByNumeroParams{
		CompaniaID: companiaID, NumeroSiniestro: m.NumeroSiniestro,
	})
	if err != nil {
		return nil, fmt.Errorf("buscar siniestro: %w", err)
	}
	switch len(sins) {
	case 0:
		return errorRegistro(ports.CodSiniestroDesconocido,
			"el siniestro %s de la compañía %s no está en la cartera", m.NumeroSiniestro, m.CompaniaDGS), nil
	case 1:
	default:
		return errorRegistro(ports.CodSiniestroAmbiguo,
			"hay %d siniestros %s de la compañía %s (en pólizas distintas)", len(sins), m.NumeroSiniestro, m.CompaniaDGS), nil
	}
	sin := sins[0]

	notaID, cambia, err := guardarNota(ctx, q, sin.ID, m, l.ficheroID)
	if err != nil {
		return nil, err
	}

	destino := ports.SiniestroDestino{
		ID: sin.ID, CompaniaDGS: m.CompaniaDGS, Numero: sin.NumeroSiniestro,
	}
	var incs []ports.EIACRecordError
	for _, a := range m.Adjuntos {
		f, err := copiar(ctx, destino, m, a)
		if errors.Is(err, ports.ErrAdjuntoNoEncontrado) {
			incs = append(incs, ports.EIACRecordError{
				Severidad: ports.SeveridadAviso,
				Codigo:    ports.CodAdjuntoNoEncontrado,
				Mensaje:   fmt.Sprintf("no ha llegado el fichero %q (%s) junto al XML: el mensaje se guarda sin él", a.Nombre, a.Descripcion),
				XPath:     a.XPath,
			})
			continue
		}
		if err != nil {
			return nil, err
		}

		tipo := tipoDocumentoClase[a.ClaseDocumento]
		if tipo == "" {
			tipo = "OTRO"
		}
		_, err = q.UpsertDocumentoAdjunto(ctx, pgdb.UpsertDocumentoAdjuntoParams{
			SiniestroID:     uuid.NullUUID{UUID: sin.ID, Valid: true},
			NotaSiniestroID: pgtype.Int8{Int64: notaID, Valid: true},
			Tipo:            tipo,
			VaultPath:       f.Path,
			Sha256:          texto(f.SHA256),
			Descripcion:     texto(a.Descripcion),
			ClaseEiac:       texto(a.ClaseDocumento),
		})
		switch {
		case err == nil:
			cambia = true
		case !errors.Is(err, pgx.ErrNoRows): // ErrNoRows: ya estaba igual
			return nil, fmt.Errorf("registrar adjunto %s: %w", a.Nombre, err)
		}
	}

	objetoCambia, err := l.guardarObjeto(ctx, q, agregadoSiniestro, sin.ID, m.Objeto, false)
	if err != nil {
		return nil, err
	}
	if cambia || objetoCambia {
		if err := l.encolar(ctx, q, agregadoSiniestro, sin.ID); err != nil {
			return nil, err
		}
	}
	return incs, nil
}

// guardarNota inserta o actualiza la nota del mensaje y devuelve su id y si
// ha cambiado algo.
func guardarNota(ctx context.Context, q *pgdb.Queries, siniestroID uuid.UUID, m ports.EIACMensaje, ficheroID uuid.UUID) (int64, bool, error) {
	id, err := q.UpsertNotaMensaje(ctx, pgdb.UpsertNotaMensajeParams{
		SiniestroID:     siniestroID,
		Fecha:           pgtype.Timestamptz{Time: m.Fecha, Valid: true},
		Texto:           m.Contenido,
		IDMensaje:       texto(m.IDMensaje),
		Sistema:         pgtype.Bool{Bool: m.Sistema, Valid: true},
		Ambito:          texto(m.Ambito),
		Titulo:          texto(m.Titulo),
		TituloEntidad:   texto(m.TituloEntidad),
		OrigenFicheroID: uuid.NullUUID{UUID: ficheroID, Valid: true},
	})
	if err == nil {
		return id, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, false, fmt.Errorf("guardar nota del mensaje %s: %w", m.IDMensaje, err)
	}

	// Llega igual que estaba: la consulta no devuelve fila.
	nota, err := q.GetNotaMensaje(ctx, pgdb.GetNotaMensajeParams{SiniestroID: siniestroID, IDMensaje: texto(m.IDMensaje)})
	if err != nil {
		return 0, false, fmt.Errorf("buscar nota del mensaje %s: %w", m.IDMensaje, err)
	}
	return nota.ID, false, nil
}
