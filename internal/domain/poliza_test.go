package domain

import (
	"errors"
	"testing"
	"time"
)

func TestPolizaValidate(t *testing.T) {
	efecto := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	antes := efecto.AddDate(0, 0, -1)
	despues := efecto.AddDate(1, 0, 0)

	valida := Poliza{
		CompaniaDGS: "C0058", RamoCodigo: "241", NumeroPoliza: "P1",
		Estado: PolizaVigente, FechaEfecto: efecto, FechaEfectoInicial: efecto, FechaVencimiento: &despues,
	}

	tests := []struct {
		name    string
		mutar   func(*Poliza)
		wantErr bool
	}{
		{name: "válida", mutar: func(*Poliza) {}},
		{name: "sin vencimiento", mutar: func(p *Poliza) { p.FechaVencimiento = nil }},
		{name: "vence el mismo día", mutar: func(p *Poliza) { p.FechaVencimiento = &efecto }},
		{name: "sin compañía", mutar: func(p *Poliza) { p.CompaniaDGS = "" }, wantErr: true},
		{name: "sin ramo", mutar: func(p *Poliza) { p.RamoCodigo = "" }, wantErr: true},
		{name: "sin número", mutar: func(p *Poliza) { p.NumeroPoliza = "" }, wantErr: true},
		{name: "sin efecto", mutar: func(p *Poliza) { p.FechaEfecto = time.Time{} }, wantErr: true},
		{name: "vence antes del efecto", mutar: func(p *Poliza) { p.FechaVencimiento = &antes }, wantErr: true},
		{name: "sin efecto inicial", mutar: func(p *Poliza) { p.FechaEfectoInicial = time.Time{} }, wantErr: true},
		{name: "efecto inicial anterior", mutar: func(p *Poliza) { p.FechaEfectoInicial = antes }},
		{name: "efecto inicial posterior", mutar: func(p *Poliza) { p.FechaEfectoInicial = despues }, wantErr: true},
		{name: "primer vencimiento", mutar: func(p *Poliza) { p.FechaPrimerVencimiento = &despues }},
		{name: "primer vencimiento = efecto inicial", mutar: func(p *Poliza) { p.FechaPrimerVencimiento = &efecto }, wantErr: true},
		{name: "estado vacío", mutar: func(p *Poliza) { p.Estado = "" }, wantErr: true},
		{name: "anulada", mutar: func(p *Poliza) { p.Estado = PolizaAnulada }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := valida
			tt.mutar(&p)

			err := p.Validate()
			if tt.wantErr != errors.Is(err, ErrPolizaInvalida) {
				t.Fatalf("Validate() = %v, se esperaba error: %v", err, tt.wantErr)
			}
		})
	}
}

func TestPolizaNuevaProduccion(t *testing.T) {
	d := func(a int, m time.Month, dia int) time.Time { return time.Date(a, m, dia, 0, 0, 0, 0, time.UTC) }
	ptr := func(t time.Time) *time.Time { return &t }

	tests := []struct {
		name            string
		inicial, efecto time.Time
		primerVto       *time.Time
		want            bool
	}{
		{name: "alta", inicial: d(2026, 3, 1), efecto: d(2026, 3, 1), want: true},
		{name: "suplemento en el primer año", inicial: d(2026, 3, 1), efecto: d(2026, 9, 15), want: true},
		{name: "primera renovación", inicial: d(2026, 3, 1), efecto: d(2027, 3, 1), want: false},
		{name: "tercer año", inicial: d(2024, 3, 1), efecto: d(2026, 3, 1), want: false},
		{name: "29 de febrero", inicial: d(2028, 2, 29), efecto: d(2029, 2, 28), want: false},
		{name: "vencimiento ajustado: renovada", inicial: d(2026, 3, 15), efecto: d(2027, 1, 1), primerVto: ptr(d(2027, 1, 1)), want: false},
		{name: "vencimiento ajustado: primer periodo", inicial: d(2026, 3, 15), efecto: d(2026, 6, 1), primerVto: ptr(d(2027, 1, 1)), want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Poliza{FechaEfectoInicial: tt.inicial, FechaEfecto: tt.efecto, FechaPrimerVencimiento: tt.primerVto}
			if got := p.NuevaProduccion(); got != tt.want {
				t.Errorf("NuevaProduccion() = %v, se esperaba %v (primera renovación %s)",
					got, tt.want, p.PrimeraRenovacion().Format(time.DateOnly))
			}
		})
	}
}

func TestMasUnAnio(t *testing.T) {
	bisiesto := time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC)
	if got, want := MasUnAnio(bisiesto), time.Date(2029, 2, 28, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("MasUnAnio(%s) = %s, se esperaba %s", bisiesto.Format(time.DateOnly), got.Format(time.DateOnly), want.Format(time.DateOnly))
	}
}
