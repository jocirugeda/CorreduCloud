package v071_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac"
	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac/v06"
	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac/v071"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

const (
	testdataDir = "../../../../testdata/eiac"
	xsdDir      = "../../../../xsd/v07_1"
)

func leer(t *testing.T, path string) []ports.EIACRecord {
	t.Helper()
	f, err := os.Open(path) //nolint:gosec // fichero de test
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // solo lectura

	var recs []ports.EIACRecord
	err = v071.NewReader().Read(context.Background(), f, func(r ports.EIACRecord) error {
		recs = append(recs, r)
		return nil
	})
	if err != nil {
		t.Fatalf("leer %s: %v", path, err)
	}
	return recs
}

// TestMismoResultadoQueV06: los ficheros de testdata/eiac/v071 son los de V06
// convertidos al formato V07.1 (versión 7.1, <CodigoEntidad> con el código
// DGS, <Numero> sin tilde), así que deben dar exactamente los registros de
// los golden de V06.
func TestMismoResultadoQueV06(t *testing.T) {
	for _, name := range []string{"polizas_autos", "polizas_hogar", "polizas_vida", "polizas_incidencias"} {
		t.Run(name, func(t *testing.T) {
			got, err := json.MarshalIndent(leer(t, filepath.Join(testdataDir, "v071", name+".xml")), "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(filepath.Join(testdataDir, "v06", name+".golden.json"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(string(got)) != strings.TrimSpace(string(want)) {
				t.Errorf("el resultado V07.1 difiere del golden V06:\n%s", got)
			}
		})
	}
}

func TestDatosOrigenV071(t *testing.T) {
	recs := leer(t, filepath.Join(testdataDir, "v071", "polizas_autos.xml"))
	var origen struct {
		DatosPoliza struct {
			CodigoEntidad struct {
				CodigoDGS string `json:"codigoDGS"`
			} `json:"codigoEntidad"`
		} `json:"datosPoliza"`
	}
	if err := json.Unmarshal(recs[0].Poliza.Movimiento.DatosOrigen, &origen); err != nil {
		t.Fatal(err)
	}
	if origen.DatosPoliza.CodigoEntidad.CodigoDGS != "C0058" {
		t.Errorf("datos_origen sin el código DGS: %s", recs[0].Poliza.Movimiento.DatosOrigen)
	}
}

func TestSupports(t *testing.T) {
	f, err := os.Open(filepath.Join(testdataDir, "v071", "polizas_autos.xml"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // solo lectura
	h, err := eiac.DetectHeader(f)
	if err != nil {
		t.Fatal(err)
	}

	if h.Version != ports.EIACVersionV071 || !v071.NewReader().Supports(h) {
		t.Errorf("el lector V07.1 no acepta la cabecera %+v", h)
	}
	if v06.NewReader().Supports(h) {
		t.Error("el lector V06 no debe aceptar un fichero V07.1")
	}
	if v071.NewReader().Version() != ports.EIACVersionV071 {
		t.Errorf("Version() = %s", v071.NewReader().Version())
	}

	h.Version = ports.EIACVersionV06
	if v071.NewReader().Supports(h) {
		t.Error("el lector V07.1 no debe aceptar un fichero V06")
	}
}

func TestRechazaV06(t *testing.T) {
	f, err := os.Open(filepath.Join(testdataDir, "v06", "polizas_autos.xml"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // solo lectura
	err = v071.NewReader().Read(context.Background(), f, func(ports.EIACRecord) error { return nil })
	if !errors.Is(err, v06.ErrNoSoportado) {
		t.Errorf("err = %v, se esperaba ErrNoSoportado", err)
	}
}

// TestEjemplosOficiales procesa los ejemplos de CIMA si están en xsd/v07_1
// (no se redistribuyen). Sus documentos son ficticios y no pasan la
// validación del dígito de control: el tomador da ERROR, pero la póliza debe
// leerse entera (compañía en el formato V07.1 incluida).
func TestEjemplosOficiales(t *testing.T) {
	for _, name := range []string{"EIAC_Ejemplo_polizas_V07-1_V06.xml", "EIAC_Ejemplo_pol-colectiva_V07-1_V06.xml"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(xsdDir, name)
			if _, err := os.Stat(path); err != nil {
				t.Skipf("ejemplo oficial no disponible: %v", err)
			}
			recs := leer(t, path)
			if len(recs) == 0 {
				t.Fatal("el ejemplo no produjo registros")
			}
			for _, rec := range recs {
				if !rec.HasErrors() {
					t.Errorf("registro %s: se esperaba ERROR por documento ficticio, incidencias %+v", rec.XPath, rec.Incidencias)
				}
				for _, inc := range rec.Incidencias {
					if strings.Contains(inc.Mensaje, "compañía") {
						t.Errorf("registro %s: la compañía no se ha leído: %+v", rec.XPath, inc)
					}
				}
			}
		})
	}
}
