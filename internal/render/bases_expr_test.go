package render

import (
	"testing"
	"time"
)

func TestExpresionesBases(t *testing.T) {
	loc := time.FixedZone("CET", 3600)
	hoy := time.Date(2026, 12, 16, 22, 0, 0, 0, loc)
	nota := LeerNotaPanel("Clientes/A/Pólizas/P1 (editado 2026-01-01).md", []byte("---\n"+
		"tipo: poliza\n"+
		"estado: VIGENTE\n"+
		"cliente: \"[[A - Uno]]\"\n"+
		"colectiva: true\n"+
		"prima_total: 640.50\n"+
		"fecha_efecto: 2025-06-01\n"+
		"fecha_vencimiento: 2027-01-31\n"+
		"certificado:\n"+
		"actualizado: 2026-12-09T23:47:29+01:00\n"+
		"etiquetas:\n  - \"[[X]]\"\n  - b\n"+
		"---\n# P1\n"), loc)
	c := &ctxEval{nota: &nota, enCurso: map[string]bool{}, hoy: hoy,
		formulas: map[string]nodo{"doble": mustCompilar(t, "prima_total * 2")}}

	for _, tc := range []struct {
		expr string
		want any
	}{
		{`tipo == "poliza"`, true},
		{`note.tipo == "poliza" && estado != "ANULADA"`, true},
		{`estado == "VIGENTE" || x == 1`, true},
		{`colectiva == true`, true},
		{`!file.name.contains("(editado ")`, false},
		{`file.basename`, "P1 (editado 2026-01-01)"},
		{`file.folder`, "Clientes/A/Pólizas"},
		{`file.ext`, "md"},
		{`fecha_vencimiento <= today() + "60d"`, true},
		{`fecha_vencimiento <= today() + "30d"`, false},
		{`fecha_vencimiento > today() - "1 year"`, true},
		{`fecha_efecto.year == today().year - 1`, true},
		{`fecha_efecto.month`, 6.0},
		{`actualizado < now()`, true},
		{`date("2027-01-31") == fecha_vencimiento`, true},
		{`prima_total > 600 && prima_total <= 640.5`, true},
		{`(1 + 2) * 3 - 4 / 2`, 7.0},
		{`10 % 4`, 2.0},
		{`-prima_total < 0`, true},
		{`formula.doble`, 1281.0},
		{`certificado == null`, true},
		{`certificado.isEmpty()`, true},
		{`certificado > 3`, false},
		{`inexistente.contains("x")`, nil},
		{`etiquetas.contains("X")`, true},
		{`etiquetas.contains("c")`, false},
		{`etiquetas.length`, 2.0},
		{`cliente.startsWith("[[A")`, true},
		{`"a" + "b"`, "ab"},
		{`if(colectiva, "sí", "no")`, "sí"},
		{`max(1, 3, 2)`, 3.0},
		{`number("4.5") + 1`, 5.5},
		{`note["estado"].lower()`, "vigente"},
		{`'comillas simples' == "comillas simples"`, true},
	} {
		n, err := compilarExpr(tc.expr)
		if err != nil {
			t.Errorf("%s: %v", tc.expr, err)
			continue
		}
		got, err := n.eval(c)
		if err != nil {
			t.Errorf("%s: %v", tc.expr, err)
			continue
		}
		if !igual(got, tc.want) {
			t.Errorf("%s = %#v, want %#v", tc.expr, got, tc.want)
		}
	}

	for _, mala := range []string{`tipo ==`, `(1 + 2`, `"sin cerrar`, `a $ b`, `f(1,`} {
		if _, err := compilarExpr(mala); err == nil {
			t.Errorf("%s: debía fallar", mala)
		}
	}
	for _, mala := range []string{`desconocida()`, `file.inventado`, `formula.nada`, `tipo.metodo()`,
		`fecha_efecto + "3 lunas"`, `prima_total + true`} {
		n, err := compilarExpr(mala)
		if err != nil {
			t.Fatalf("%s: %v", mala, err)
		}
		if _, err := n.eval(c); err == nil {
			t.Errorf("%s: debía dar error al evaluar", mala)
		}
	}
}

func mustCompilar(t *testing.T, s string) nodo {
	t.Helper()
	n, err := compilarExpr(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestFrontMatter(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{"---\na: 1\n---\n# T", "a: 1\n", true},
		{"---\na: 1\nb: 2\n---", "a: 1\nb: 2\n", true},
		{"---\n---\n# T", "", true},
		{"# T\n---\n", "", false},
		{"---\na: 1\n", "", false},
	} {
		got, ok := frontMatter(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("frontMatter(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}
