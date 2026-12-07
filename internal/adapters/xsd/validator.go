// Package xsd valida ficheros EIAC contra los XSD oficiales con xmllint
// (libxml2) en modo streaming, de modo que la memoria no depende del tamaño
// del fichero.
package xsd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// MaxErroresPorDefecto limita las incidencias que se guardan de un fichero
// inválido: con las primeras basta para corregirlo.
const MaxErroresPorDefecto = 100

// dirVersion es el subdirectorio de cada versión dentro de EIAC_XSD_DIR.
var dirVersion = map[string]string{
	ports.EIACVersionV06:  "v06",
	ports.EIACVersionV071: "v07_1",
}

// Validator implementa ports.XSDValidator con xmllint.
type Validator struct {
	Dir        string // EIAC_XSD_DIR: contiene v06/ y v07_1/ con ProcesosEIAC*.xsd
	Bin        string // ejecutable; por defecto "xmllint"
	MaxErrores int    // por defecto MaxErroresPorDefecto
}

var _ ports.XSDValidator = Validator{}

// lineaError reconoce "<fichero>:<línea>: <mensaje>" en la salida de xmllint.
var lineaError = regexp.MustCompile(`^.*:(\d+): (.+)$`)

// Validate implementa ports.XSDValidator.
func (v Validator) Validate(ctx context.Context, version, path string) ([]ports.EIACRecordError, error) {
	schema, err := v.schema(version)
	if err != nil {
		return nil, err
	}

	bin := v.Bin
	if bin == "" {
		bin = "xmllint"
	}
	// --nonet: nunca descargar DTD ni entidades externas (XXE).
	cmd := exec.CommandContext(ctx, bin, "--noout", "--nonet", "--stream", "--schema", schema, path)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	err = cmd.Run()
	if err == nil {
		return nil, nil
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return nil, fmt.Errorf("%w: ejecutar %s: %v", ports.ErrInfraestructura, bin, err)
	}
	salida := stderr.String()
	if strings.Contains(salida, "failed to compile") {
		return nil, fmt.Errorf("%w: el XSD %s no compila: %s", ports.ErrInfraestructura, schema, primeraLinea(salida))
	}

	errores := v.parse(salida)
	if len(errores) == 0 {
		// Código de salida distinto de 0 sin líneas reconocibles.
		errores = []ports.EIACRecordError{{
			Severidad: ports.SeveridadError,
			Codigo:    ports.CodXSDInvalido,
			Mensaje:   fmt.Sprintf("xmllint terminó con código %d: %s", exitErr.ExitCode(), primeraLinea(salida)),
		}}
	}
	return errores, nil
}

// schema localiza el XSD principal (ProcesosEIAC*.xsd) de la versión.
func (v Validator) schema(version string) (string, error) {
	sub, ok := dirVersion[version]
	if !ok {
		return "", fmt.Errorf("%w: versión %q desconocida", ports.ErrXSDNoDisponible, version)
	}
	patron := filepath.Join(v.Dir, sub, "ProcesosEIAC*.xsd")
	encontrados, err := filepath.Glob(patron)
	if err != nil {
		return "", fmt.Errorf("buscar %s: %w", patron, err)
	}
	if len(encontrados) == 0 {
		return "", fmt.Errorf("%w: %s (no hay %s)", ports.ErrXSDNoDisponible, version, patron)
	}
	return encontrados[0], nil
}

// parse convierte la salida de xmllint en incidencias, una por error, con la
// línea del XML en el mensaje (xmllint no informa del XPath).
func (v Validator) parse(salida string) []ports.EIACRecordError {
	limite := v.MaxErrores
	if limite <= 0 {
		limite = MaxErroresPorDefecto
	}

	var errores []ports.EIACRecordError
	omitidos := 0
	for _, linea := range strings.Split(salida, "\n") {
		if strings.HasSuffix(linea, " : failed to parse") {
			// En modo streaming xmllint no da la línea del error de sintaxis.
			errores = append(errores, ports.EIACRecordError{
				Severidad: ports.SeveridadError,
				Codigo:    ports.CodXMLInvalido,
				Mensaje:   "el XML no está bien formado",
			})
			continue
		}
		m := lineaError.FindStringSubmatch(linea)
		if m == nil {
			continue
		}
		codigo := ports.CodXSDInvalido
		if strings.Contains(m[2], "parser error") {
			codigo = ports.CodXMLInvalido
		}
		if len(errores) >= limite {
			omitidos++
			continue
		}
		errores = append(errores, ports.EIACRecordError{
			Severidad: ports.SeveridadError,
			Codigo:    codigo,
			Mensaje:   fmt.Sprintf("línea %s: %s", m[1], limpiar(m[2])),
		})
	}
	if omitidos > 0 {
		errores = append(errores, ports.EIACRecordError{
			Severidad: ports.SeveridadError,
			Codigo:    ports.CodXSDInvalido,
			Mensaje:   fmt.Sprintf("%d errores más no se muestran", omitidos),
		})
	}
	return errores
}

// limpiar quita el prefijo de tipo de error y el espacio de nombres EIAC, que
// solo alargan el mensaje.
func limpiar(msg string) string {
	msg = strings.TrimPrefix(msg, "Schemas validity error : ")
	msg = strings.TrimPrefix(msg, "parser error : ")
	return strings.ReplaceAll(msg, "{http://www.tirea.es/EIAC/ProcesosEIAC}", "")
}

func primeraLinea(s string) string {
	linea, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return linea
}
