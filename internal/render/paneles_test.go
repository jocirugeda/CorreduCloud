package render_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/render"
)

func notasPanel(loc *time.Location) []render.NotaPanel {
	nota := func(ruta, fm string) render.NotaPanel {
		return render.LeerNotaPanel(ruta, []byte("---\n"+fm+"---\n# x\n"), loc)
	}
	return []render.NotaPanel{
		nota("Clientes/A/R1.md", "tipo: recibo\ncliente: \"[[A]]\"\ncompania: \"MAPFRE\"\nprima_total: 100.50\ncomision: 10\nfecha_efecto: 2025-03-01\npagado: true\n"),
		nota("Clientes/A/R2.md", "tipo: recibo\ncliente: \"[[A]]\"\ncompania: \"AXA\"\nprima_total: 200.25\ncomision: 20\nfecha_efecto: 2025-01-01\npagado: false\n"),
		nota("Clientes/B/R3.md", "tipo: recibo\ncliente: \"[[B|Cliente B]]\"\ncompania: \"MAPFRE\"\nprima_total: 50.00\ncomision: 5\nfecha_efecto: 2025-02-01\n"),
		nota("Clientes/B/R4 (editado 2026-01-01).md", "tipo: recibo\ncliente: \"[[B]]\"\ncompania: \"MAPFRE\"\nprima_total: 999\nfecha_efecto: 2025-02-01\n"),
		nota("Clientes/B/R5.md", "tipo: recibo\ncliente: \"[[B]]\"\ncompania: \"AXA\"\nprima_total: 7\nfecha_efecto: 2024-02-01\n"),
		nota("Clientes/A/A.md", "tipo: cliente\nnombre: \"Uno | Dos *x*\"\n"),
		nota("Inicio.md", ""),
	}
}

func TestPanelMarkdown(t *testing.T) {
	loc := time.FixedZone("CET", 3600)
	hoy := time.Date(2026, 12, 16, 10, 0, 0, 0, loc)
	base := `# DGSFP: primas del ejercicio anterior.
# Segunda línea.
filters:
  and:
    - tipo == "recibo"
    - fecha_efecto.year == today().year - 1
    - '!file.name.contains("(editado ")'
properties:
  note.prima_total:
    displayName: Prima
views:
  - type: table
    name: Todos
    order: [file.name, note.cliente, fecha_efecto, prima_total, pagado]
    sort:
      - property: fecha_efecto
        direction: DESC
    summaries:
      prima_total: Sum
      note.pagado: Checked
  - type: table
    name: Por compañía
    groupBy:
      property: note.compania
      direction: DESC
    order: [file.name, compania, prima_total, comision]
    summaries:
      note.prima_total: Sum
      comision: Average
  - type: cards
    name: Solo AXA
    filters:
      or:
        - compania == "AXA"
    limit: 1
`
	resolver := resolverFijo(map[string]string{"A": "Clientes/A/A.md", "B": "Clientes/B/B.md"})
	md, res := render.PanelMarkdown("Paneles/DGSFP/Primas.base", []byte(base), notasPanel(loc), resolver, hoy)
	s := string(md)
	if res.Vistas != 3 || res.Filas != 7 || len(res.Avisos) != 0 || res.SinResolver != 0 {
		t.Errorf("resumen = %+v\n%s", res, s)
	}
	for _, want := range []string{
		"# Primas\n",
		"(`Paneles/DGSFP/Primas.base`) convertido a tablas con los datos del 2026-12-16",
		"DGSFP: primas del ejercicio anterior. Segunda línea.",
		"  - `fecha_efecto.year == today().year - 1`",
		"## Todos (3)",
		"| Nombre | Cliente | Fecha de efecto | Prima | Pagado |\n|---|---|---|---:|---|\n" +
			"| [R1](../../Clientes/A/R1.md) | [A](../../Clientes/A/A.md) | 2025-03-01 | 100.50 | Sí |\n" +
			"| [R3](../../Clientes/B/R3.md) | [Cliente B](../../Clientes/B/B.md) | 2025-02-01 | 50.00 |  |\n" +
			"| [R2](../../Clientes/A/R2.md) | [A](../../Clientes/A/A.md) | 2025-01-01 | 200.25 | No |\n" +
			"| **Resumen** |  |  | **Suma: 350.75** | **Marcadas: 1** |\n",
		"## Por compañía (3)",
		"### Resumen por compañía\n\n| Compañía | Notas | Suma de prima | Media de comisión |\n|---|---:|---:|---:|\n" +
			"| MAPFRE | 2 | 150.50 | 7.50 |\n| AXA | 1 | 200.25 | 20.00 |\n| **Total** | **3** | **350.75** | **11.67** |\n",
		"### MAPFRE (2)",
		"## Solo AXA (1)",
		"Vista de tipo `cards` en Obsidian; aquí, como tabla.",
		"- Alguna de estas:\n  - `compania == \"AXA\"`",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("falta %q en:\n%s", want, s)
		}
	}
	if strings.Contains(s, "[[") || strings.Contains(s, "R4") || strings.Contains(s, "R5") {
		t.Errorf("sobran wikilinks o notas filtradas:\n%s", s)
	}
}

func TestPanelMarkdownErrores(t *testing.T) {
	loc := time.UTC
	hoy := time.Date(2026, 12, 16, 0, 0, 0, 0, loc)
	for _, tc := range []struct{ nombre, base, want string }{
		{"yaml roto", "filters: [", "el panel no se puede convertir"},
		{"filtro desconocido", "filters:\n  xor:\n    - a\n", `filtro "xor" no soportado`},
		{"expresión mal formada", "filters:\n  and:\n    - 'tipo =='\n", "el panel no se puede convertir"},
		{"función desconocida", "views:\n  - type: table\n    name: V\n    filters:\n      and:\n        - rara() == 1\n", "la vista \"V\" no se puede evaluar"},
		{"sin vistas", "filters:\n  and:\n    - tipo == \"recibo\"\n", "El panel no tiene vistas."},
	} {
		md, _ := render.PanelMarkdown("P.base", []byte(tc.base), notasPanel(loc), resolverFijo(nil), hoy)
		if !strings.Contains(string(md), tc.want) {
			t.Errorf("%s: falta %q en:\n%s", tc.nombre, tc.want, md)
		}
	}
	// Las celdas se escapan: | y * no rompen la tabla.
	md, _ := render.PanelMarkdown("P.base", []byte("filters:\n  and:\n    - tipo == \"cliente\"\nviews:\n  - type: table\n    order: [nombre]\n"),
		notasPanel(loc), resolverFijo(nil), hoy)
	if !strings.Contains(string(md), `| Uno \| Dos \*x\* |`) {
		t.Errorf("celda sin escapar:\n%s", md)
	}
}
