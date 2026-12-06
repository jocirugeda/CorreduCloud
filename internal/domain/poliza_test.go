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
		Estado: PolizaVigente, FechaEfecto: efecto, FechaVencimiento: &despues,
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
