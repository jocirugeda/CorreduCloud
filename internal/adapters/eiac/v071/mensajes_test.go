package v071_test

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac/v071"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

var update = flag.Bool("update", false, "regenera los ficheros .golden.json")

func leerMensajes(t *testing.T, path string) []ports.EIACRecord {
	t.Helper()
	f, err := os.Open(path) //nolint:gosec // fichero de test
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // solo lectura

	var recs []ports.EIACRecord
	err = v071.NewLectorMensajes().Read(context.Background(), f, func(r ports.EIACRecord) error {
		recs = append(recs, r)
		return nil
	})
	if err != nil {
		t.Fatalf("leer %s: %v", path, err)
	}
	return recs
}

// TestMensajesGolden compara los registros de mensajes.xml con su golden.
// Para regenerarlo: go test ./internal/adapters/eiac/v071 -update
func TestMensajesGolden(t *testing.T) {
	recs := leerMensajes(t, filepath.Join(testdataDir, "v071", "mensajes.xml"))
	got, err := json.MarshalIndent(recs, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join(testdataDir, "v071", "mensajes.golden.json")
	if *update {
		if err := os.WriteFile(golden, append(got, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden) //nolint:gosec // fichero de test
	if err != nil {
		t.Fatalf("leer %s (¿falta -update?): %v", golden, err)
	}
	if strings.TrimSpace(string(got)) != strings.TrimSpace(string(want)) {
		t.Errorf("el resultado no coincide con %s:\n%s", golden, got)
	}
}

func TestMensajes(t *testing.T) {
	recs := leerMensajes(t, filepath.Join(testdataDir, "v071", "mensajes.xml"))
	if len(recs) != 4 {
		t.Fatalf("registros = %d, want 4", len(recs))
	}

	m := recs[0].Mensaje
	if m == nil || m.CompaniaDGS != "C0058" || m.NumeroSiniestro != "S-AUT-0001-01" || m.IDMensaje != "M-0001" ||
		m.Sistema || m.Ambito != "RC" || m.Titulo != "RC-01" || len(m.Adjuntos) != 2 {
		t.Fatalf("mensaje 1 = %+v", m)
	}
	if a := m.Adjuntos[0]; a.Nombre != "parte_amistoso.pdf" || a.ClaseDocumento != "SIN-03" ||
		a.XPath != "/ProcesosEIAC/Objetos/Mensaje[1]/DatosMensaje/Adjuntos/Adjunto[1]" {
		t.Errorf("adjunto 1 = %+v", a)
	}
	if !recs[1].Mensaje.Sistema {
		t.Error("el mensaje 2 es de sistema")
	}

	// Adjuntos con nombre no utilizable: el mensaje se guarda sin ellos.
	m4 := recs[3]
	if m4.Mensaje == nil || len(m4.Mensaje.Adjuntos) != 0 || m4.HasErrors() {
		t.Fatalf("mensaje 4 = %+v", m4)
	}
	codigos := map[string]bool{}
	for _, inc := range m4.Incidencias {
		codigos[inc.Codigo] = true
	}
	if !codigos[v071.CodAdjuntoNombreInvalido] || !codigos[v071.CodAdjuntoSinNombre] {
		t.Errorf("incidencias del mensaje 4 = %+v", m4.Incidencias)
	}
}

func TestMensajeSinIdentificadores(t *testing.T) {
	xml := strings.NewReplacer(
		"<IdMensaje>M-0002</IdMensaje>", "<IdMensaje> </IdMensaje>",
		"<Fecha>2026-11-19T12:00:00</Fecha>", "<Fecha>no-es-fecha</Fecha>",
	).Replace(leerFichero(t, filepath.Join(testdataDir, "v071", "mensajes.xml")))

	var recs []ports.EIACRecord
	err := v071.NewLectorMensajes().Read(context.Background(), strings.NewReader(xml), func(r ports.EIACRecord) error {
		recs = append(recs, r)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	r := recs[1]
	if r.Mensaje != nil || !r.HasErrors() || len(r.Incidencias) != 2 {
		t.Errorf("mensaje sin identificador ni fecha = %+v", r)
	}
}

func TestMensajesSupports(t *testing.T) {
	l := v071.NewLectorMensajes()
	if !l.Supports(ports.EIACHeader{Version: ports.EIACVersionV071, TipoMensaje: ports.EIACMensajeMensaje}) {
		t.Error("debe soportar mensajes V07.1")
	}
	for _, h := range []ports.EIACHeader{
		{Version: ports.EIACVersionV06, TipoMensaje: ports.EIACMensajeMensaje},
		{Version: ports.EIACVersionV071, TipoMensaje: ports.EIACMensajePoliza},
	} {
		if l.Supports(h) {
			t.Errorf("no debe soportar %+v", h)
		}
	}

	err := l.Read(context.Background(), strings.NewReader(leerFichero(t, filepath.Join(testdataDir, "v071", "polizas_autos.xml"))),
		func(ports.EIACRecord) error { return nil })
	if !errors.Is(err, v071.ErrMensajesNoSoportado) {
		t.Errorf("leer pólizas con el lector de mensajes: %v", err)
	}
}

// TestMensajeEjemploOficial lee el ejemplo de CIMA si está en xsd/v07_1
// (los ficheros oficiales no se versionan).
func TestMensajeEjemploOficial(t *testing.T) {
	path := filepath.Join(xsdDir, "EIAC_Ejemplo_mensaje_V07-1_V06.xml")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("sin ejemplo oficial: %v", err)
	}
	recs := leerMensajes(t, path)
	if len(recs) != 1 || recs[0].Mensaje == nil {
		t.Fatalf("registros = %+v", recs)
	}
	m := recs[0].Mensaje
	if m.NumeroSiniestro != "S00001" || m.IDMensaje != "M00001" || len(m.Adjuntos) != 1 ||
		m.Adjuntos[0].Nombre != "Doc-2024-01-01.pdf" {
		t.Errorf("mensaje = %+v", m)
	}
}

func leerFichero(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path) //nolint:gosec // fichero de test
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
