package v06

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// ErrNoSoportado indica un fichero que este lector no procesa (otra versión
// u otro tipo de mensaje).
var ErrNoSoportado = errors.New("fichero no soportado por el lector EIAC de pólizas")

const elementoPoliza = "Poliza"

// Reader lee ficheros EIAC de pólizas en streaming: decodifica cada
// <Poliza> por separado, de modo que la memoria no depende del tamaño del fichero.
//
// Cada Reader atiende una versión: V06 por defecto, o V07.1 (paquete v071),
// cuyo objeto <Poliza> es el de V06 con los cambios que resuelven los structs
// de xml.go.
type Reader struct {
	version string // "" equivale a V06
}

var _ ports.EIACReader = Reader{}

// NewReader crea un lector EIAC V06 de pólizas.
func NewReader() Reader { return Reader{version: ports.EIACVersionV06} }

// NewReaderVersion crea un lector de pólizas para una versión compatible con
// el esquema V06 (ports.EIACVersionV06 o ports.EIACVersionV071).
func NewReaderVersion(version string) Reader { return Reader{version: version} }

// Version implementa ports.EIACReader.
func (rd Reader) Version() string {
	if rd.version == "" {
		return ports.EIACVersionV06
	}
	return rd.version
}

// Supports implementa ports.EIACReader.
func (rd Reader) Supports(h ports.EIACHeader) bool {
	return h.Version == rd.Version() && h.TipoMensaje == ports.EIACMensajePoliza
}

// Read implementa ports.EIACReader.
func (rd Reader) Read(ctx context.Context, r io.Reader, emit func(ports.EIACRecord) error) error {
	dec := eiac.NewDecoder(r)

	h, err := eiac.ReadHeader(dec)
	if err != nil {
		return fmt.Errorf("leer cabecera EIAC: %w", err)
	}
	if !rd.Supports(h) {
		return fmt.Errorf("%w: versión %s, mensaje %q", ErrNoSoportado, h.Version, h.TipoMensaje)
	}

	return eiac.LeerObjetos(ctx, dec, func(start *xml.StartElement, rec *ports.EIACRecord) error {
		if start.Name.Local != elementoPoliza {
			if err := dec.Skip(); err != nil {
				return fmt.Errorf("saltar %s: %w", rec.XPath, err)
			}
			rec.Incidencias = []ports.EIACRecordError{{
				Severidad: ports.SeveridadAviso,
				Codigo:    codObjetoNoSoportado,
				Mensaje:   fmt.Sprintf("objeto <%s> no soportado por el lector de pólizas %s: se ignora", start.Name.Local, rd.Version()),
				XPath:     rec.XPath,
			}}
			return nil
		}

		var x xmlPoliza
		objeto, err := eiac.DecodificarObjeto(dec, start, &x)
		if err != nil {
			return fmt.Errorf("decodificar %s: %w", rec.XPath, err)
		}
		rec.Poliza, rec.Incidencias, err = mapPoliza(&x, eiac.XPath(rec.XPath))
		if err != nil {
			return fmt.Errorf("mapear %s: %w", rec.XPath, err)
		}
		if rec.Poliza != nil {
			rec.Poliza.Objeto = objeto
		}
		return nil
	}, emit)
}
