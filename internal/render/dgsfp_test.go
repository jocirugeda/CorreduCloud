package render_test

import (
	"testing"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
	"github.com/jocirugeda/CorreduCloud/internal/render"
)

func TestCCAA(t *testing.T) {
	tests := []struct{ direccion, want string }{
		{"Calle Mayor Número 1, 2º B, 28001 Madrid (28) ESP", "13 Comunidad de Madrid"},
		{"Calle Principal Número 1, 05001 Ávila (5) ESP", "07 Castilla y León"},
		{"Calle del Mar Número 7, 46001 Valencia (46)", "10 Comunitat Valenciana"},
		{"Calle Polígono Sur Nave 3, 41001 Sevilla (41) ESP", "01 Andalucía"},
		{"Avenida Central 2, 51001 Ceuta (51) ESP", "18 Ceuta"},
		{"Calle Mayor 1 | 2º B, 28001 Madrid", "13 Comunidad de Madrid"}, // sin provincia: código postal
		{"Calle Mayor 1, 08001 Barcelona ESP", "09 Cataluña"},
		{"Rue de Rivoli 1, 75001 Paris FRA", render.CCAAExtranjero},
		{"Rue de Rivoli 1, 75001 Paris (75) FRA", render.CCAAExtranjero},
		{"Calle sin datos postales", ""},
		{"Calle X, 99001 Nowhere (99) ESP", ""},
		{"", ""},
	}
	for _, tt := range tests {
		if got := render.CCAA(tt.direccion); got != tt.want {
			t.Errorf("CCAA(%q) = %q, se esperaba %q", tt.direccion, got, tt.want)
		}
	}
}

func TestGrupoRamoYTipoPersona(t *testing.T) {
	for codigo, want := range map[string]string{"111": "Vida", "2101": "No Vida", "221": "No Vida", "": "", "X": ""} {
		if got := render.GrupoRamo(codigo); got != want {
			t.Errorf("GrupoRamo(%q) = %q, se esperaba %q", codigo, got, want)
		}
	}
	for tipo, want := range map[string]string{"F": "fisica", "J": "juridica", "": ""} {
		if got := render.TipoPersona(ports.ClienteVault{TipoPersona: tipo}); got != want {
			t.Errorf("TipoPersona(%q) = %q, se esperaba %q", tipo, got, want)
		}
	}
}

func TestReciboNuevaProduccion(t *testing.T) {
	d := func(s string) time.Time {
		v, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	ajustado := d("2027-01-01")
	tests := []struct {
		name            string
		inicial, efecto string
		primerVto       *time.Time
		want            bool
	}{
		{name: "primer recibo", inicial: "2026-03-01", efecto: "2026-03-01", want: true},
		{name: "fraccionado del primer año", inicial: "2026-03-01", efecto: "2027-02-01", want: true},
		{name: "recibo de la renovación", inicial: "2026-03-01", efecto: "2027-03-01", want: false},
		{name: "primer periodo ajustado", inicial: "2026-03-15", efecto: "2027-01-01", primerVto: &ajustado, want: false},
		{name: "sin efecto inicial", efecto: "2026-03-01", want: false},
	}
	for _, tt := range tests {
		r := ports.ReciboVault{FechaEfecto: d(tt.efecto)}
		if tt.inicial != "" {
			r.Poliza.FechaEfectoInicial = d(tt.inicial)
		}
		r.Poliza.FechaPrimerVencimiento = tt.primerVto
		if got := render.ReciboNuevaProduccion(r); got != tt.want {
			t.Errorf("%s: ReciboNuevaProduccion = %v, se esperaba %v", tt.name, got, tt.want)
		}
	}
}
