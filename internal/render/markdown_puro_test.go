package render_test

import (
	"strings"
	"testing"

	"github.com/jocirugeda/CorreduCloud/internal/render"
)

// resolverFijo resuelve por nombre en un mapa nombre → ruta.
func resolverFijo(m map[string]string) render.ResolverNota {
	return func(nombre, _ string) (string, bool) {
		r, ok := m[nombre]
		return r, ok
	}
}

func TestMarkdownPuro(t *testing.T) {
	nota := "---\n" +
		"tipo: poliza\n" +
		"cliente: \"[[12345678Z - García López, María]]\"\n" +
		"tags:\n  - compania/MAPFRE\n" +
		"---\n\n" +
		"# MAPFRE-AUT-1 (auto)\n\n" +
		"> [!warning] No editar.\n\n" +
		"| | |\n|---|---|\n" +
		"| Tomador | [[12345678Z - García López, María]] |\n" +
		"| Alias en tabla | [[MAPFRE-AUT-1 (auto)\\|esta póliza]] |\n\n" +
		"Panel: [[Vencimientos.base|Vencimientos]] y [[No existe]].\n" +
		"Sección: [[#Datos EIAC]] · [[12345678Z - García López, María#Pólizas en vigor|pólizas]]\n\n" +
		"> [!note]+ 2026-11-18 · M-0001\n" +
		"> ![[parte amistoso.pdf]]\n" +
		"> ![[foto (1).jpg]]\n\n" +
		"Código `[[sin tocar]]` y ``a ` [[tampoco]]``.\n\n" +
		"```\n[[ni aquí]]\n> [!warning] ni esto\n```\n"
	resolver := resolverFijo(map[string]string{
		"12345678Z - García López, María": "Clientes/12345678Z - García López, María/12345678Z - García López, María.md",
		"MAPFRE-AUT-1 (auto)":             "Clientes/12345678Z - García López, María/Pólizas/MAPFRE-AUT-1 (auto)/MAPFRE-AUT-1 (auto).md",
		"parte amistoso.pdf":              "_EIAC/Adjuntos/S1/parte amistoso.pdf",
		"foto (1).jpg":                    "_EIAC/Adjuntos/S1/foto (1).jpg",
	})
	ruta := "Clientes/12345678Z - García López, María/Pólizas/MAPFRE-AUT-1 (auto)/MAPFRE-AUT-1 (auto).md"

	got, res := render.MarkdownPuro(ruta, []byte(nota), resolver)
	s := string(got)

	for _, want := range []string{
		"# MAPFRE-AUT-1 (auto)\n",
		"> **Aviso.** No editar.",
		"| Tomador | [12345678Z - García López, María](../../12345678Z%20-%20Garc%C3%ADa%20L%C3%B3pez%2C%20Mar%C3%ADa.md) |",
		"| Alias en tabla | [esta póliza](MAPFRE-AUT-1%20%28auto%29.md) |",
		"Panel: Vencimientos y No existe.",
		"Sección: [Datos EIAC](#datos-eiac) · [pólizas](../../12345678Z%20-%20Garc%C3%ADa%20L%C3%B3pez%2C%20Mar%C3%ADa.md#p%C3%B3lizas-en-vigor)",
		"> **Nota.** 2026-11-18 · M-0001",
		"> [parte amistoso.pdf](../../../../_EIAC/Adjuntos/S1/parte%20amistoso.pdf)",
		"> ![foto (1).jpg](../../../../_EIAC/Adjuntos/S1/foto%20%281%29.jpg)",
		"Código `[[sin tocar]]` y ``a ` [[tampoco]]``.",
		"```\n[[ni aquí]]\n> [!warning] ni esto\n```",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("falta %q en:\n%s", want, s)
		}
	}
	for _, no := range []string{"tipo: poliza", "tags:", "compania/MAPFRE", "[!warning] No editar"} {
		if strings.Contains(s, no) {
			t.Errorf("sobra %q en:\n%s", no, s)
		}
	}
	if !strings.HasPrefix(s, "# MAPFRE") {
		t.Errorf("debe empezar por el título, sin el front matter: %q", s[:min(40, len(s))])
	}
	if res.Enlaces != 6 || res.SinResolver != 2 {
		t.Errorf("resumen = %+v, quiero 6 enlaces y 2 sin resolver", res)
	}
}

func TestMarkdownPuroSinFrontMatter(t *testing.T) {
	for _, tc := range []struct{ entrada, want string }{
		{"# Sin propiedades\n", "# Sin propiedades\n"},
		{"---\nsin cierre\n", "---\nsin cierre\n"}, // no es front matter: se deja
		{"---\na: 1\n---", ""},
		{"---\r\na: 1\r\n---\r\n# T\r\n", "# T\n"},
	} {
		got, _ := render.MarkdownPuro("n.md", []byte(tc.entrada), resolverFijo(nil))
		if string(got) != tc.want {
			t.Errorf("MarkdownPuro(%q) = %q, want %q", tc.entrada, got, tc.want)
		}
	}
}

func TestMarkdownPuroEscapaElTexto(t *testing.T) {
	got, _ := render.MarkdownPuro("n.md", []byte("[[a_b*c]] [[x]]"), resolverFijo(map[string]string{"x": "dir/x_y [1].md"}))
	// Sin resolver, como texto escapado; resuelto, con el nombre de la nota
	// destino escapado y la ruta codificada.
	if want := `a\_b\*c [x\_y \[1\]](dir/x_y%20%5B1%5D.md)`; string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRutaRelativa(t *testing.T) {
	for _, tc := range []struct{ desde, hasta, want string }{
		{".", "Inicio.md", "Inicio.md"},
		{"", "a/b.md", "a/b.md"},
		{"a", "a/b.md", "b.md"},
		{"a/b/c", "a/x.md", "../../x.md"},
		{"a/b", "c/d e.md", "../../c/d%20e.md"},
		{"a", "a", "../a"}, // la carpeta como destino: su último segmento siempre
		{"Pólizas", "Pólizas/Ñ (1).md", "%C3%91%20%281%29.md"},
	} {
		if got := render.RutaRelativa(tc.desde, tc.hasta); got != tc.want {
			t.Errorf("RutaRelativa(%q, %q) = %q, want %q", tc.desde, tc.hasta, got, tc.want)
		}
	}
}

func TestInicioMarkdownPuro(t *testing.T) {
	s := string(render.InicioMarkdownPuro(
		[]string{"Clientes/A - Uno/A - Uno.md"},
		[]string{"_EIAC/Informes/2026-12-06 f.xml (ab).md"},
		[]string{"Paneles/DGSFP/Cartera por ramo.md"},
	))
	for _, want := range []string{
		"## Paneles (1)",
		"- [Cartera por ramo](Paneles/DGSFP/Cartera%20por%20ramo.md)",
		"## Clientes (1)",
		"- [A - Uno](Clientes/A%20-%20Uno/A%20-%20Uno.md)",
		"## Informes de ingesta (1)",
		"- [2026-12-06 f.xml (ab)](_EIAC/Informes/2026-12-06%20f.xml%20%28ab%29.md)",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("falta %q en:\n%s", want, s)
		}
	}
	if strings.Contains(s, "[[") || strings.Contains(s, ".base") || strings.Contains(s, "#compania") {
		t.Errorf("no debe tener sintaxis de Obsidian:\n%s", s)
	}
}

func TestMarkdownPuroCasosLimite(t *testing.T) {
	resolver := resolverFijo(map[string]string{"A": "A.md", "foto.png": "img/foto.png", "Foo: bar": "Foo: bar.md"})
	for _, tc := range []struct{ nombre, entrada, want string }{
		{"valla larga con ``` dentro", "````\n```\n[[A]]\n```\n````\n[[A]]",
			"````\n```\n[[A]]\n```\n````\n[A](A.md)"},
		{"valla con texto no cierra", "```\n```go\n[[A]]\n```\n[[A]]",
			"```\n```go\n[[A]]\n```\n[A](A.md)"},
		{"valla de tildes", "~~~\n[[A]]\n~~~\n[[A]]", "~~~\n[[A]]\n~~~\n[A](A.md)"},
		{"callout anidado", ">> [!warning] x", ">> **Aviso.** x"},
		{"imagen con tamaño", "![[foto.png|200]] ![[foto.png|200x100]] ![[foto.png|pie]]",
			"![foto.png](img/foto.png) ![foto.png](img/foto.png) ![pie](img/foto.png)"},
		{"ancla de bloque", "[[A#^b1c2]]", "[A](A.md)"},
		{"comentario en línea", "antes %%oculto [[A]]%% después [[A]]", "antes  después [A](A.md)"},
		{"comentario de varias líneas", "uno\n%%\noculto\n%%\ndos", "uno\ndos"},
		{"dos puntos en el primer segmento", "[[Foo: bar]]", "[Foo: bar](./Foo:%20bar.md)"},
	} {
		got, _ := render.MarkdownPuro("n.md", []byte(tc.entrada), resolver)
		if string(got) != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.nombre, got, tc.want)
		}
	}
}
