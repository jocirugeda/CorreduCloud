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

func leerRecibos(t *testing.T, path string) []ports.EIACRecord {
	t.Helper()
	f, err := os.Open(path) //nolint:gosec // fichero de test
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // solo lectura

	var recs []ports.EIACRecord
	err = v071.NewLectorRecibos().Read(context.Background(), f, func(r ports.EIACRecord) error {
		recs = append(recs, r)
		return nil
	})
	if err != nil {
		t.Fatalf("leer %s: %v", path, err)
	}
	return recs
}

// TestRecibosMismoResultadoQueV06: testdata/eiac/v071/recibos.xml es el de
// V06 convertido al formato V07.1, así que da los registros del golden V06.
func TestRecibosMismoResultadoQueV06(t *testing.T) {
	got, err := json.MarshalIndent(leerRecibos(t, filepath.Join(testdataDir, "v071", "recibos.xml")), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(testdataDir, "v06", "recibos.golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != strings.TrimSpace(string(want)) {
		t.Errorf("el resultado V07.1 difiere del golden V06:\n%s", got)
	}
}

func TestRecibosSupports(t *testing.T) {
	l := v071.NewLectorRecibos()
	if !l.Supports(ports.EIACHeader{Version: ports.EIACVersionV071, TipoMensaje: ports.EIACMensajeRecibo}) ||
		l.Supports(ports.EIACHeader{Version: ports.EIACVersionV06, TipoMensaje: ports.EIACMensajeRecibo}) {
		t.Error("solo recibos V07.1")
	}
}

// TestReciboEjemploOficialV071 lee el ejemplo de CIMA si está en xsd/v07_1.
func TestReciboEjemploOficialV071(t *testing.T) {
	path := filepath.Join(xsdDir, "EIAC_Ejemplo_recibos_V07-1_V06.xml")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("sin ejemplo oficial: %v", err)
	}
	recs := leerRecibos(t, path)
	if len(recs) == 0 {
		t.Fatal("sin registros")
	}
	for _, r := range recs {
		if r.HasErrors() || r.Recibo == nil {
			t.Errorf("%s: %+v", r.XPath, r.Incidencias)
		}
	}
}
