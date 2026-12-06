package v06

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// ErrNoSoportado indica un fichero que este lector no procesa (otra versión
// u otro tipo de mensaje).
var ErrNoSoportado = errors.New("fichero no soportado por el lector EIAC V06 de pólizas")

const elementoPoliza = "Poliza"

// Reader lee ficheros EIAC V06 de pólizas en streaming: decodifica cada
// <Poliza> por separado, de modo que la memoria no depende del tamaño del fichero.
type Reader struct{}

var _ ports.EIACReader = Reader{}

// NewReader crea un lector EIAC V06 de pólizas.
func NewReader() Reader { return Reader{} }

// Version implementa ports.EIACReader.
func (Reader) Version() string { return ports.EIACVersionV06 }

// Supports implementa ports.EIACReader.
func (Reader) Supports(h ports.EIACHeader) bool {
	return h.Version == ports.EIACVersionV06 && h.TipoMensaje == ports.EIACMensajePoliza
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

	objetos, err := eiac.NextStart(dec)
	if err != nil {
		return fmt.Errorf("buscar <Objetos>: %w", err)
	}
	if objetos == nil || objetos.Name.Local != eiac.ElementoObjetos {
		return fmt.Errorf("%w: falta <Objetos> tras la cabecera", eiac.ErrNoEIAC)
	}

	porTipo := map[string]int{}
	for indice := 1; ; indice++ {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("lectura EIAC interrumpida en el objeto %d: %w", indice, err)
		}

		start, err := eiac.NextStart(dec)
		if err != nil {
			return fmt.Errorf("leer objeto %d: %w", indice, err)
		}
		if start == nil {
			break // fin de <Objetos>
		}

		nombre := start.Name.Local
		porTipo[nombre]++
		rec := ports.EIACRecord{Indice: indice, XPath: eiac.RutaObjeto(nombre, porTipo[nombre]).String()}

		if nombre == elementoPoliza {
			var x xmlPoliza
			if err := dec.DecodeElement(&x, start); err != nil {
				return fmt.Errorf("decodificar %s: %w", rec.XPath, err)
			}
			rec.Poliza, rec.Incidencias, err = mapPoliza(&x, eiac.XPath(rec.XPath))
			if err != nil {
				return fmt.Errorf("mapear %s: %w", rec.XPath, err)
			}
		} else {
			if err := dec.Skip(); err != nil {
				return fmt.Errorf("saltar %s: %w", rec.XPath, err)
			}
			rec.Incidencias = []ports.EIACRecordError{{
				Severidad: ports.SeveridadAviso,
				Codigo:    codObjetoNoSoportado,
				Mensaje:   fmt.Sprintf("objeto <%s> no soportado por el lector de pólizas V06: se ignora", nombre),
				XPath:     rec.XPath,
			}}
		}

		if err := emit(rec); err != nil {
			return fmt.Errorf("procesar %s: %w", rec.XPath, err)
		}
	}

	// Se recorre el resto del documento para detectar ficheros truncados.
	for {
		if _, err := dec.Token(); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("cierre del documento EIAC: %w", err)
		}
	}
}
