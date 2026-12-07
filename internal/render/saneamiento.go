package render

import (
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxSegmento es la longitud máxima, en caracteres, de cada segmento de una
// ruta del vault (obsidian-vault.md, "Saneamiento").
const MaxSegmento = 120

// SanearSegmento deja un nombre de carpeta o fichero apto para el vault: sin
// separadores ni caracteres que rompen los wikilinks (/ \ : * ? " < > | # ^ [ ]),
// sin caracteres de control, sin puntos ni espacios en los extremos (evita
// "..") y con como mucho MaxSegmento caracteres, conservando la extensión.
func SanearSegmento(s string) string {
	return recortarSegmento(limpiarSegmento(s), MaxSegmento)
}

func limpiarSegmento(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case strings.ContainsRune(`/\:*?"<>|#^[]`, r):
			b.WriteRune('-')
		case unicode.IsControl(r), r == utf8.RuneError:
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	limpio := strings.Join(strings.Fields(b.String()), " ")
	limpio = strings.Trim(limpio, ". ")
	if limpio == "" {
		return "_"
	}
	return limpio
}

// recortarSegmento deja s en como mucho max caracteres, conservando la
// extensión si es corta.
func recortarSegmento(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	ext := path.Ext(s)
	if utf8.RuneCountInString(ext) > max/4 {
		ext = ""
	}
	base := []rune(strings.TrimSuffix(s, ext))
	base = base[:max-utf8.RuneCountInString(ext)]
	return strings.TrimRight(string(base), ". ") + ext
}
