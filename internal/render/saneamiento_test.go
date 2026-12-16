package render_test

import (
	"strings"
	"testing"

	"github.com/jocirugeda/CorreduCloud/internal/render"
)

func TestSanearSegmento(t *testing.T) {
	for in, want := range map[string]string{
		"parte amistoso.pdf":        "parte amistoso.pdf",
		"a/b\\c:d*e?f\"g<h>i|j#k^l": "a-b-c-d-e-f-g-h-i-j-k-l",
		"[[enlace]]":                "--enlace--",
		"..":                        "_",
		"  .oculto.  ":              "oculto",
		"tab\tsalto\nfin":           "tab salto fin",
		"":                          "_",
	} {
		if got := render.SanearSegmento(in); got != want {
			t.Errorf("SanearSegmento(%q) = %q, want %q", in, got, want)
		}
	}

	largo := render.SanearSegmento(strings.Repeat("ñ", 200) + ".pdf")
	if n := len([]rune(largo)); n != render.MaxSegmento || !strings.HasSuffix(largo, ".pdf") {
		t.Errorf("segmento largo: %d caracteres, %q", n, largo[len(largo)-8:])
	}
}
