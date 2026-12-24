package render_test

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/render"
)

func TestPanelesDGSFPAnio(t *testing.T) {
	ficheros, err := render.PanelesDGSFPAnio(2024)
	if err != nil {
		t.Fatal(err)
	}
	fijos, err := render.Estaticos()
	if err != nil {
		t.Fatal(err)
	}
	panelesFijos := 0
	for _, f := range fijos {
		if strings.HasPrefix(f.Path, render.CarpetaDGSFP+"/") && strings.HasSuffix(f.Path, ".base") {
			panelesFijos++
		}
	}
	if len(ficheros) != panelesFijos+1 {
		t.Fatalf("%d ficheros para %d paneles DGSFP", len(ficheros), panelesFijos)
	}

	// Una nota de 2024 de cada tipo que debe aparecer en los paneles de 2024.
	loc := time.UTC
	nota := func(ruta, fm string) render.NotaPanel {
		return render.LeerNotaPanel(ruta, []byte("---\n"+fm+"---\n"), loc)
	}
	notas := []render.NotaPanel{
		nota("R24.md", "tipo: recibo\nestado: COBRADO\nfecha_efecto: 2024-05-01\ntipo_persona: fisica\ncompania: \"AXA\"\nramo: \"Vida\"\ngrupo_ramo: \"Vida\"\nccaa: \"13 Madrid\"\nprima_total: 10.00\ncomision: 1.00\nnueva_produccion: true\n"),
		nota("R25.md", "tipo: recibo\nestado: COBRADO\nfecha_efecto: 2025-05-01\ntipo_persona: fisica\ncompania: \"AXA\"\nprima_total: 99.00\n"),
		nota("P.md", "tipo: poliza\nestado: ANULADA\ncolectiva: true\nfecha_efecto_inicial: 2023-01-01\nfecha_vencimiento: 2025-01-01\ntipo_persona: fisica\ncompania: \"AXA\"\nnumero_poliza: \"C1\"\ncertificado: \"1\"\n"),
	}
	hoy := time.Date(2026, 12, 16, 0, 0, 0, 0, loc)
	for _, f := range ficheros {
		s := string(f.Contenido)
		if !strings.HasPrefix(f.Path, render.CarpetaDGSFP+"/2024/") {
			t.Errorf("ruta %s", f.Path)
		}
		if strings.HasSuffix(f.Path, ".md") {
			if f.Path != render.RutaIndiceDGSFP(2024) || !strings.Contains(s, "[[Volumen por entidad 2024.base|Volumen por entidad]]") {
				t.Errorf("índice %s:\n%s", f.Path, s)
			}
			continue
		}
		if !strings.HasSuffix(f.Path, " 2024.base") || strings.Contains(s, "today()") || strings.Contains(s, "ejercicio anterior") {
			t.Errorf("%s:\n%s", f.Path, s)
		}
		md, res := render.PanelMarkdown(f.Path, f.Contenido, notas, func(string, string) (string, bool) { return "", false }, hoy)
		if len(res.Avisos) != 0 || res.Filas == 0 || strings.Contains(string(md), "R25") {
			t.Errorf("%s: %+v\n%s", f.Path, res, md)
		}
	}
}

// Las versiones anteriores de un fichero fijo son de un fichero que existe y
// no incluyen la actual (si no, bootstrap-vault lo reescribiría siempre).
func TestEstaticosAnteriores(t *testing.T) {
	fijos, err := render.Estaticos()
	if err != nil {
		t.Fatal(err)
	}
	actual := map[string]string{}
	for _, f := range fijos {
		h := sha256.Sum256(f.Contenido)
		actual[f.Path] = hex.EncodeToString(h[:])
	}
	for rel, anteriores := range render.EstaticosAnteriores {
		sha, ok := actual[rel]
		if !ok {
			t.Errorf("%s no es un fichero fijo", rel)
		}
		if slices.Contains(anteriores, sha) {
			t.Errorf("%s: la versión actual figura entre las anteriores", rel)
		}
	}
}
