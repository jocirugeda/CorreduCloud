package domain

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestParseImporte(t *testing.T) {
	tests := []struct {
		raw     string
		want    Importe
		wantStr string
		wantErr bool
	}{
		{raw: "1000", want: 100000, wantStr: "1000.00"},
		{raw: "1000.0", want: 100000, wantStr: "1000.00"},
		{raw: "1000.5", want: 100050, wantStr: "1000.50"},
		{raw: " 450.30 ", want: 45030, wantStr: "450.30"},
		{raw: "0.07", want: 7, wantStr: "0.07"},
		{raw: "-50.25", want: -5025, wantStr: "-50.25"},
		{raw: "+3", want: 300, wantStr: "3.00"},
		{raw: "9999999999.99", want: 999999999999, wantStr: "9999999999.99"},
		{raw: "10000000000", wantErr: true},
		{raw: "1.234", wantErr: true},
		{raw: "1,5", wantErr: true},
		{raw: "1e3", wantErr: true},
		{raw: ".5", wantErr: true},
		{raw: "5.", want: 500, wantStr: "5.00"},
		{raw: "", wantErr: true},
		{raw: "-", wantErr: true},
		{raw: "99999999999999999999", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			got, err := ParseImporte(tt.raw)
			if tt.wantErr {
				if !errors.Is(err, ErrImporteInvalido) {
					t.Fatalf("ParseImporte(%q) error = %v, se esperaba ErrImporteInvalido", tt.raw, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseImporte(%q) error inesperado: %v", tt.raw, err)
			}
			if got != tt.want || got.String() != tt.wantStr {
				t.Errorf("ParseImporte(%q) = %d (%s), se esperaba %d (%s)", tt.raw, got, got, tt.want, tt.wantStr)
			}
		})
	}
}

func TestImporteJSON(t *testing.T) {
	in := struct {
		Prima Importe `json:"prima"`
	}{Prima: 45030}

	b, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(b) != `{"prima":"450.30"}` {
		t.Fatalf("marshal = %s", b)
	}

	var out struct {
		Prima Importe `json:"prima"`
	}
	if err := json.Unmarshal(b, &out); err != nil || out.Prima != in.Prima {
		t.Fatalf("unmarshal = %v, %v", out.Prima, err)
	}
	if err := json.Unmarshal([]byte(`{"prima":"x"}`), &out); err == nil {
		t.Fatal("unmarshal de importe inválido: se esperaba error")
	}
}
