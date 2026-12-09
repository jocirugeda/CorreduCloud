package render

import (
	"strings"
	"testing"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

func hoja(n, v string) domain.NodoEIAC { return domain.NodoEIAC{Nombre: n, Valor: v} }

func bloqueEIAC(n string, hijos ...domain.NodoEIAC) domain.NodoEIAC {
	return domain.NodoEIAC{Nombre: n, Hijos: hijos}
}

func TestDatosEIAC(t *testing.T) {
	o := &ports.ObjetoEIACVault{
		Fichero:  "polizas_autos.xml",
		Recibido: time.Date(2026, 12, 9, 18, 30, 0, 0, time.UTC),
		Objeto: bloqueEIAC("Poliza",
			bloqueEIAC("DatosPoliza", hoja("IdPoliza", "AUT-0001")),
			hoja("SituacionPoliza", "EV"),
			bloqueEIAC("DatosRiesgos",
				bloqueEIAC("Riesgo", hoja("DescripcionRiesgo", "Turismo")),
				bloqueEIAC("Riesgo", hoja("DescripcionRiesgo", "Remolque [[x]] | #tag\nsegunda")),
			),
			hoja("Nota", "a"),
			hoja("Nota", "b"),
		),
	}
	got := DatosEIAC(o, 3)
	want := "Objeto \\<Poliza\\> recibido en polizas\\_autos.xml el 2026-12-09 19:30.\n" +
		"\n" +
		"| Campo | Valor |\n|---|---|\n" +
		"| SituacionPoliza | EV |\n" +
		"| Nota 1 | a |\n" +
		"| Nota 2 | b |\n" +
		"\n" +
		"### DatosPoliza\n\n" +
		"| Campo | Valor |\n|---|---|\n" +
		"| IdPoliza | AUT-0001 |\n" +
		"\n" +
		"### DatosRiesgos\n\n" +
		"#### Riesgo 1\n\n" +
		"| Campo | Valor |\n|---|---|\n" +
		"| DescripcionRiesgo | Turismo |\n" +
		"\n" +
		"#### Riesgo 2\n\n" +
		"| Campo | Valor |\n|---|---|\n" +
		"| DescripcionRiesgo | Remolque \\[\\[x\\]\\] \\| \\#tag<br>segunda |"
	if got != want {
		t.Errorf("DatosEIAC =\n%s\n\nse esperaba\n%s", got, want)
	}
}

func TestDatosEIACAplanaPorDebajoDelNivel6(t *testing.T) {
	// Poliza (nivel 3) › A (4) › B (5) › C (6) › D: D ya no tiene encabezado.
	o := &ports.ObjetoEIACVault{Objeto: bloqueEIAC("Poliza",
		bloqueEIAC("A", bloqueEIAC("B", bloqueEIAC("C",
			hoja("Campo", "1"),
			bloqueEIAC("D", bloqueEIAC("E", hoja("X", "2")), bloqueEIAC("E", hoja("X", "3"))),
		))),
	)}
	got := DatosEIAC(o, 4)
	for _, s := range []string{
		"#### A\n", "##### B\n", "###### C\n",
		"| Campo | 1 |\n| D › E 1 › X | 2 |\n| D › E 2 › X | 3 |",
	} {
		if !strings.Contains(got, s) {
			t.Errorf("falta %q en\n%s", s, got)
		}
	}
	if strings.Contains(got, "####### ") {
		t.Errorf("encabezado de nivel 7:\n%s", got)
	}
}

func TestObjetosEIAC(t *testing.T) {
	objs := []ports.ObjetoEIACVault{
		{Fichero: "siniestros.xml", Objeto: bloqueEIAC("Siniestro", hoja("IdSiniestro", "S-1"))},
		{Fichero: "mensajes.xml", Objeto: bloqueEIAC("Mensaje", bloqueEIAC("DatosMensaje", hoja("IdMensaje", "M-1")))},
	}
	got := ObjetosEIAC(objs, 3)
	for _, s := range []string{
		"### 1. Siniestro\n", "| IdSiniestro | S-1 |",
		"### 2. Mensaje\n", "#### DatosMensaje\n", "| IdMensaje | M-1 |",
	} {
		if !strings.Contains(got, s) {
			t.Errorf("falta %q en\n%s", s, got)
		}
	}
}

func TestLiteral(t *testing.T) {
	for in, want := range map[string]string{
		"a\u2028b\u0085c\vd":      "a b c d",
		"ver https://x.example y": "ver https\\://x.example y",
		"www.example.com":         "www\\.example.com",
		"<Poliza>":                "\\<Poliza\\>",
		"línea 1\r\nlínea 2":      "línea 1<br>línea 2",
	} {
		if got := literal(in); got != want {
			t.Errorf("literal(%q) = %q, want %q", in, got, want)
		}
	}
}
