package eiac

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// LeerObjetos recorre en streaming los objetos de <Objetos>, con el
// decodificador situado justo después de la cabecera (ReadHeader).
//
// Por cada objeto llama a leer con su elemento de apertura y un registro con
// Indice y XPath ya rellenos; leer debe consumir el elemento (DecodeElement o
// Skip) y completar el registro, que se pasa a emit. Al terminar comprueba
// que el documento se cierra bien, para detectar ficheros truncados.
func LeerObjetos(ctx context.Context, dec *xml.Decoder,
	leer func(start *xml.StartElement, rec *ports.EIACRecord) error,
	emit func(ports.EIACRecord) error) error {
	objetos, err := NextStart(dec)
	if err != nil {
		return fmt.Errorf("buscar <Objetos>: %w", err)
	}
	if objetos == nil || objetos.Name.Local != ElementoObjetos {
		return fmt.Errorf("%w: falta <Objetos> tras la cabecera", ErrNoEIAC)
	}

	porTipo := map[string]int{}
	for indice := 1; ; indice++ {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("lectura EIAC interrumpida en el objeto %d: %w", indice, err)
		}

		start, err := NextStart(dec)
		if err != nil {
			return fmt.Errorf("leer objeto %d: %w", indice, err)
		}
		if start == nil {
			break // fin de <Objetos>
		}

		nombre := start.Name.Local
		porTipo[nombre]++
		rec := ports.EIACRecord{Indice: indice, XPath: RutaObjeto(nombre, porTipo[nombre]).String()}
		if err := leer(start, &rec); err != nil {
			return err
		}
		if err := emit(rec); err != nil {
			return fmt.Errorf("procesar %s: %w", rec.XPath, err)
		}
	}

	for {
		if _, err := dec.Token(); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("cierre del documento EIAC: %w", err)
		}
	}
}
