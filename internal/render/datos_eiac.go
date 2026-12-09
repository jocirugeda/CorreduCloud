package render

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// Sección "Datos EIAC" de las notas de póliza, recibo y siniestro: vuelca el
// objeto EIAC completo, con todos sus bloques y campos, siguiendo la
// estructura del esquema (docs/obsidian-vault.md, "Datos EIAC").
//
//   - Los campos (elementos hoja) de cada bloque van en una tabla Campo | Valor,
//     con el nombre del elemento en el esquema.
//   - Cada bloque hijo es un encabezado, un nivel por debajo de su padre; los
//     que se repiten llevan su posición (Riesgo 1, Riesgo 2…).
//   - Por debajo del nivel 6 de Markdown no hay más encabezados: el bloque se
//     vuelca en una sola tabla con la ruta de cada campo (Conductor 1 › Nombre).

// nivelMaxEncabezado es el último nivel de encabezado de Markdown.
const nivelMaxEncabezado = 6

// separadorRuta une los pasos de la ruta de un campo aplanado.
const separadorRuta = " › "

// DatosEIAC escribe un objeto EIAC (el último recibido de una póliza o un
// recibo) con sus bloques a partir del nivel de encabezado nivel.
func DatosEIAC(o *ports.ObjetoEIACVault, nivel int) string {
	if o == nil {
		return ""
	}
	var b strings.Builder
	origen(&b, o)
	bloque(&b, o.Objeto, nivel)
	return strings.TrimRight(b.String(), "\n")
}

// ObjetosEIAC escribe varios objetos (los de un siniestro), cada uno con un
// encabezado de nivel nivel que lo numera y sus bloques por debajo.
func ObjetosEIAC(objetos []ports.ObjetoEIACVault, nivel int) string {
	var b strings.Builder
	for i := range objetos {
		o := &objetos[i]
		fmt.Fprintf(&b, "%s %d. %s\n\n", strings.Repeat("#", nivel), i+1, literal(o.Objeto.Nombre))
		origen(&b, o)
		bloque(&b, o.Objeto, nivel+1)
	}
	return strings.TrimRight(b.String(), "\n")
}

func origen(b *strings.Builder, o *ports.ObjetoEIACVault) {
	fmt.Fprintf(b, "Objeto %s recibido en %s el %s.\n\n",
		literal("<"+o.Objeto.Nombre+">"), literal(o.Fichero), o.Recibido.In(Madrid).Format("2006-01-02 15:04"))
}

// bloque escribe los campos de n y, después, sus bloques hijos con
// encabezados de nivel nivel.
func bloque(b *strings.Builder, n domain.NodoEIAC, nivel int) {
	if nivel > nivelMaxEncabezado {
		var filas [][2]string
		aplanar(&filas, n, "")
		tabla(b, filas)
		return
	}

	etiquetas := etiquetasHijos(n)
	var filas [][2]string
	for i, h := range n.Hijos {
		if h.EsHoja() {
			filas = append(filas, [2]string{etiquetas[i], h.Valor})
		}
	}
	tabla(b, filas)
	for i, h := range n.Hijos {
		if h.EsHoja() {
			continue
		}
		fmt.Fprintf(b, "%s %s\n\n", strings.Repeat("#", nivel), literal(etiquetas[i]))
		bloque(b, h, nivel+1)
	}
}

// aplanar añade las filas de todos los campos de n, con su ruta desde n.
func aplanar(filas *[][2]string, n domain.NodoEIAC, prefijo string) {
	etiquetas := etiquetasHijos(n)
	for i, h := range n.Hijos {
		ruta := prefijo + etiquetas[i]
		if h.EsHoja() {
			*filas = append(*filas, [2]string{ruta, h.Valor})
			continue
		}
		aplanar(filas, h, ruta+separadorRuta)
	}
}

// etiquetasHijos devuelve el nombre de cada hijo, numerado si hay varios
// hermanos con el mismo nombre (Riesgo 1, Riesgo 2…).
func etiquetasHijos(n domain.NodoEIAC) []string {
	total := map[string]int{}
	for _, h := range n.Hijos {
		total[h.Nombre]++
	}
	visto := map[string]int{}
	etiquetas := make([]string, len(n.Hijos))
	for i, h := range n.Hijos {
		etiquetas[i] = h.Nombre
		if total[h.Nombre] > 1 {
			visto[h.Nombre]++
			etiquetas[i] = fmt.Sprintf("%s %d", h.Nombre, visto[h.Nombre])
		}
	}
	return etiquetas
}

func tabla(b *strings.Builder, filas [][2]string) {
	if len(filas) == 0 {
		return
	}
	b.WriteString("| Campo | Valor |\n|---|---|\n")
	for _, f := range filas {
		fmt.Fprintf(b, "| %s | %s |\n", literal(f[0]), literal(f[1]))
	}
	b.WriteString("\n")
}

// literal deja un texto de la compañía apto para una celda de tabla o un
// encabezado, mostrado tal cual: escapa los caracteres con significado en
// Markdown u Obsidian (enlaces, etiquetas, HTML, énfasis, tablas, fórmulas,
// comentarios, autoenlaces) y convierte los saltos de línea en <br>; el resto
// de caracteres de control y separadores de línea Unicode, en espacios.
func literal(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\n':
			b.WriteString("<br>")
		case unicode.IsControl(r), r == '\u2028', r == '\u2029':
			b.WriteRune(' ')
		case r == ':' && strings.HasSuffix(b.String(), "http"), r == ':' && strings.HasSuffix(b.String(), "https"):
			b.WriteString(`\:`) // sin autoenlace http://…
		case strings.ContainsRune("\\`*_[]<>#|~=$%^!{}&", r):
			b.WriteRune('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	return strings.ReplaceAll(out, "www.", `www\.`) // sin autoenlace www.…
}
