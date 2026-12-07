package xsd_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/xsd"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// dirXSD es xsd/ en la raíz del repositorio. Los XSD oficiales no se suben a
// git: sin ellos (o sin xmllint) los tests se omiten.
var dirXSD = filepath.Join("..", "..", "..", "xsd")

func validador(t *testing.T) xsd.Validator {
	t.Helper()
	if _, err := exec.LookPath("xmllint"); err != nil {
		t.Skip("xmllint no está instalado")
	}
	if m, _ := filepath.Glob(filepath.Join(dirXSD, "v06", "ProcesosEIAC*.xsd")); len(m) == 0 {
		t.Skip("faltan los XSD oficiales V06 en xsd/v06 (no se redistribuyen)")
	}
	return xsd.Validator{Dir: dirXSD, MaxErrores: 3}
}

func escribir(t *testing.T, contenido string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fichero.xml")
	if err := os.WriteFile(path, []byte(contenido), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func leer(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestValidateFicherosValidos(t *testing.T) {
	v := validador(t)
	ficheros, _ := filepath.Glob(filepath.Join("..", "..", "..", "testdata", "eiac", "v06", "*.xml"))
	if len(ficheros) == 0 {
		t.Fatal("no hay ficheros de prueba")
	}
	for _, f := range ficheros {
		errores, err := v.Validate(context.Background(), ports.EIACVersionV06, f)
		if err != nil || len(errores) > 0 {
			t.Errorf("%s: se esperaba válido, err=%v errores=%v", filepath.Base(f), err, errores)
		}
	}
}

func TestValidateErroresXSD(t *testing.T) {
	v := validador(t)
	base := leer(t, filepath.Join("..", "..", "..", "testdata", "eiac", "v06", "polizas_autos.xml"))
	mal := strings.Replace(base, "<FechaCreacion>2026-11-02T00:00:00</FechaCreacion>",
		"<FechaCreacion>mal</FechaCreacion>", 1)

	errores, err := v.Validate(context.Background(), ports.EIACVersionV06, escribir(t, mal))
	if err != nil {
		t.Fatal(err)
	}
	if len(errores) != 1 {
		t.Fatalf("errores = %v, se esperaba 1", errores)
	}
	e := errores[0]
	if e.Severidad != ports.SeveridadError || e.Codigo != ports.CodXSDInvalido ||
		!strings.HasPrefix(e.Mensaje, "línea 5: Element 'FechaCreacion'") {
		t.Errorf("incidencia inesperada: %+v", e)
	}
}

func TestValidateXMLMalFormado(t *testing.T) {
	v := validador(t)
	errores, err := v.Validate(context.Background(), ports.EIACVersionV06, escribir(t, "<a><b></a>"))
	if err != nil {
		t.Fatal(err)
	}
	if len(errores) == 0 {
		t.Fatal("se esperaban errores")
	}
	hayMalFormado := false
	for _, e := range errores {
		hayMalFormado = hayMalFormado || e.Codigo == ports.CodXMLInvalido
	}
	if !hayMalFormado {
		t.Errorf("falta una incidencia %s: %v", ports.CodXMLInvalido, errores)
	}
}

func TestValidateLimitaErrores(t *testing.T) {
	v := validador(t)
	var b strings.Builder
	b.WriteString(`<ProcesosEIAC xmlns="http://www.tirea.es/EIAC/ProcesosEIAC">`)
	for range 10 {
		b.WriteString("<Desconocido/>\n")
	}
	b.WriteString("</ProcesosEIAC>")

	errores, err := v.Validate(context.Background(), ports.EIACVersionV06, escribir(t, b.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(errores) > 4 { // MaxErrores = 3, más la línea "N errores más"
		t.Errorf("se esperaban como mucho 4 incidencias, hay %d", len(errores))
	}
}

func TestValidateSinXSD(t *testing.T) {
	v := xsd.Validator{Dir: t.TempDir()}
	_, err := v.Validate(context.Background(), ports.EIACVersionV071, "x.xml")
	if !errors.Is(err, ports.ErrXSDNoDisponible) {
		t.Errorf("err = %v, se esperaba ErrXSDNoDisponible", err)
	}
}

func TestValidateFicherosV071(t *testing.T) {
	v := validador(t)
	if m, _ := filepath.Glob(filepath.Join(dirXSD, "v07_1", "ProcesosEIAC*.xsd")); len(m) == 0 {
		t.Skip("faltan los XSD oficiales V07.1 en xsd/v07_1")
	}
	ficheros, _ := filepath.Glob(filepath.Join("..", "..", "..", "testdata", "eiac", "v071", "*.xml"))
	if len(ficheros) == 0 {
		t.Fatal("no hay ficheros de prueba V07.1")
	}
	for _, f := range ficheros {
		errores, err := v.Validate(context.Background(), ports.EIACVersionV071, f)
		if err != nil || len(errores) > 0 {
			t.Errorf("%s: se esperaba válido con el XSD V07.1, err=%v errores=%v", filepath.Base(f), err, errores)
		}
	}

	// Un fichero V06 no es válido con el XSD V07.1 (<CodigoEntidad> cambia de tipo).
	v06 := filepath.Join("..", "..", "..", "testdata", "eiac", "v06", "polizas_autos.xml")
	errores, err := v.Validate(context.Background(), ports.EIACVersionV071, v06)
	if err != nil || len(errores) == 0 {
		t.Errorf("un fichero V06 debería fallar con el XSD V07.1: err=%v", err)
	}
}
