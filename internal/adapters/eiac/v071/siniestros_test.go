package v071_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac/v071"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

func leerSiniestros(t *testing.T, path string) []ports.EIACRecord {
	t.Helper()
	f, err := os.Open(path) //nolint:gosec // fichero de test
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // solo lectura

	var recs []ports.EIACRecord
	err = v071.NewLectorSiniestros().Read(context.Background(), f, func(r ports.EIACRecord) error {
		recs = append(recs, r)
		return nil
	})
	if err != nil {
		t.Fatalf("leer %s: %v", path, err)
	}
	return recs
}

// TestSiniestrosMismoResultadoQueV06: testdata/eiac/v071/siniestros.xml es el
// de V06 convertido al formato V07.1, así que da los registros del golden V06.
func TestSiniestrosMismoResultadoQueV06(t *testing.T) {
	got, err := json.MarshalIndent(leerSiniestros(t, filepath.Join(testdataDir, "v071", "siniestros.xml")), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(testdataDir, "v06", "siniestros.golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != strings.TrimSpace(string(want)) {
		t.Errorf("el resultado V07.1 difiere del golden V06:\n%s", got)
	}
}

func TestSiniestrosSupports(t *testing.T) {
	l := v071.NewLectorSiniestros()
	if !l.Supports(ports.EIACHeader{Version: ports.EIACVersionV071, TipoMensaje: ports.EIACMensajeSiniestro}) ||
		l.Supports(ports.EIACHeader{Version: ports.EIACVersionV06, TipoMensaje: ports.EIACMensajeSiniestro}) {
		t.Error("solo siniestros V07.1")
	}
}

// TestSiniestrosEjemplosOficialesV071 lee los ejemplos de CIMA si están en xsd/v07_1.
func TestSiniestrosEjemplosOficialesV071(t *testing.T) {
	for _, nombre := range []string{"EIAC_Ejemplo_siniestro-dec_V07-1_V06.xml", "EIAC_Ejemplo_siniestro-mov-pagos_V07-1_V06.xml"} {
		t.Run(nombre, func(t *testing.T) {
			path := filepath.Join(xsdDir, nombre)
			if _, err := os.Stat(path); err != nil {
				t.Skipf("sin ejemplo oficial: %v", err)
			}
			recs := leerSiniestros(t, path)
			if len(recs) != 1 || recs[0].HasErrors() || recs[0].Siniestro == nil {
				t.Fatalf("registros = %+v", recs)
			}
		})
	}
}
