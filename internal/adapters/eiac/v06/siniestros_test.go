package v06

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

func leerSiniestros(t *testing.T, contenido string) []ports.EIACRecord {
	t.Helper()
	var recs []ports.EIACRecord
	err := NewLectorSiniestros().Read(context.Background(), strings.NewReader(contenido), func(r ports.EIACRecord) error {
		recs = append(recs, r)
		return nil
	})
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return recs
}

func ficheroSiniestros(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(testdataDir, "siniestros.xml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestSiniestrosGolden compara los registros de siniestros.xml con su golden.
// Para regenerarlo: go test ./internal/adapters/eiac/v06 -update
func TestSiniestrosGolden(t *testing.T) {
	got, err := json.MarshalIndent(leerSiniestros(t, ficheroSiniestros(t)), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join(testdataDir, "siniestros.golden.json")
	if *update {
		if err := os.WriteFile(golden, append(got, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("leer %s (¿falta -update?): %v", golden, err)
	}
	if strings.TrimSpace(string(got)) != strings.TrimSpace(string(want)) {
		t.Errorf("el resultado no coincide con %s:\n%s", golden, got)
	}
}

func TestSiniestros(t *testing.T) {
	recs := leerSiniestros(t, ficheroSiniestros(t))
	if len(recs) != 5 {
		t.Fatalf("registros = %d, want 5", len(recs))
	}
	por := map[string]*domain.Siniestro{}
	for _, r := range recs {
		if r.HasErrors() || r.Siniestro == nil {
			t.Fatalf("%s: %+v", r.XPath, r.Incidencias)
		}
		por[r.Siniestro.NumeroSiniestro] = r.Siniestro
	}

	abierto := por["S-AUT-0001-01"]
	if abierto.Estado != domain.SiniestroAbierto || abierto.FechaCierre != nil || abierto.FechaApertura == nil ||
		abierto.FechaApertura.Format("2006-01-02") != "2026-11-16" || *abierto.ImporteReserva != 150000 || abierto.ImportePagado != nil {
		t.Errorf("abierto = %+v", abierto)
	}

	// Cerrado: fecha de cierre de la situación CE; pagado = suma de pagos.
	cerrado := por["S-AUT-0001-02"]
	if cerrado.Estado != domain.SiniestroCerrado || cerrado.FechaCierre == nil ||
		cerrado.FechaCierre.Format("2006-01-02") != "2026-06-30" || *cerrado.ImportePagado != 37050 {
		t.Errorf("cerrado = %+v", cerrado)
	}

	// Reabierto (RA, la situación más reciente aunque no sea la última): ABIERTO sin cierre.
	reabierto := por["S-AUT-0002-01"]
	if reabierto.Estado != domain.SiniestroAbierto || reabierto.FechaCierre != nil || *reabierto.ImportePagado != 30000 {
		t.Errorf("reabierto = %+v", reabierto)
	}

	if r := por["S-AUT-0002-02"]; r.Estado != domain.SiniestroRechazado || r.FechaCierre == nil {
		t.Errorf("rechazado = %+v", r)
	}
}

func TestSiniestroErrores(t *testing.T) {
	contenido := strings.NewReplacer(
		"<SituacionSiniestro>AP</SituacionSiniestro><FechaSituacion>2026-11-16", "<SituacionSiniestro>XX</SituacionSiniestro><FechaSituacion>2026-11-16",
		"<IdSiniestroEntidad>S-AUT-0002-02</IdSiniestroEntidad>", "<IdSiniestroEntidad></IdSiniestroEntidad>",
		// Cierre anterior a la ocurrencia.
		"<SituacionSiniestro>CE</SituacionSiniestro><FechaSituacion>2026-06-30", "<SituacionSiniestro>CE</SituacionSiniestro><FechaSituacion>2026-04-01",
	).Replace(ficheroSiniestros(t))
	// Sin esto, la CE del 1 de abril no sería la más reciente.
	contenido = strings.Replace(contenido, "<SituacionSiniestro>AP</SituacionSiniestro><FechaSituacion>2026-04-03", "<SituacionSiniestro>AP</SituacionSiniestro><FechaSituacion>2026-03-01", 1)

	codigos := map[string]string{}
	for _, r := range leerSiniestros(t, contenido) {
		if r.HasErrors() {
			codigos[r.XPath] = r.Incidencias[0].Codigo
		}
	}
	want := map[string]string{
		"/ProcesosEIAC/Objetos/Siniestro[1]": codSituacionSiniestroDesc,
		"/ProcesosEIAC/Objetos/Siniestro[2]": codSiniestroInvalido, // cierre antes de la ocurrencia
		"/ProcesosEIAC/Objetos/Siniestro[4]": codSiniestroInvalido, // sin número
	}
	for xpath, cod := range want {
		if codigos[xpath] != cod {
			t.Errorf("%s: %q, want %q", xpath, codigos[xpath], cod)
		}
	}
	if len(codigos) != len(want) {
		t.Errorf("registros con ERROR = %v", codigos)
	}
}

// TestSiniestrosEjemplosOficiales lee los ejemplos de CIMA si están en xsd/v06.
func TestSiniestrosEjemplosOficiales(t *testing.T) {
	for _, nombre := range []string{"EIAC_Ejemplo_siniestro_dec_V06.xml", "EIAC_Ejemplo_siniestro_mov-pagos_V06.xml"} {
		t.Run(nombre, func(t *testing.T) {
			b, err := os.ReadFile(filepath.Join(xsdDir, nombre))
			if err != nil {
				t.Skipf("sin ejemplo oficial: %v", err)
			}
			recs := leerSiniestros(t, string(b))
			if len(recs) != 1 || recs[0].HasErrors() || recs[0].Siniestro == nil {
				t.Fatalf("registros = %+v", recs)
			}
			if s := recs[0].Siniestro; s.NumeroSiniestro == "" || s.Estado == "" {
				t.Errorf("siniestro = %+v", s)
			}
		})
	}
}
