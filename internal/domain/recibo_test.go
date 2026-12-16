package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
)

func reciboValido() domain.Recibo {
	return domain.Recibo{
		CompaniaDGS:  "C0058",
		NumeroPoliza: "AUT-0001",
		NumeroRecibo: "R1",
		Tipo:         domain.ReciboCartera,
		Estado:       domain.ReciboPendiente,
		FechaEfecto:  time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC),
		PrimaTotal:   41250,
	}
}

func TestReciboValidate(t *testing.T) {
	if err := reciboValido().Validate(); err != nil {
		t.Fatalf("recibo válido: %v", err)
	}

	antes := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	casos := map[string]func(*domain.Recibo){
		"sin número":               func(r *domain.Recibo) { r.NumeroRecibo = "" },
		"sin póliza":               func(r *domain.Recibo) { r.NumeroPoliza = "" },
		"sin efecto":               func(r *domain.Recibo) { r.FechaEfecto = time.Time{} },
		"vencimiento previo":       func(r *domain.Recibo) { r.FechaVencimiento = &antes },
		"negativo sin ser extorno": func(r *domain.Recibo) { r.PrimaTotal = -100 },
		"fecha liquidación sin LI": func(r *domain.Recibo) { r.FechaLiquidacion = &antes },
		"estado desconocido":       func(r *domain.Recibo) { r.Estado = "LIQUIDADO" },
		"tipo desconocido":         func(r *domain.Recibo) { r.Tipo = "OTRO" },
	}
	for nombre, cambiar := range casos {
		r := reciboValido()
		cambiar(&r)
		if err := r.Validate(); !errors.Is(err, domain.ErrReciboInvalido) {
			t.Errorf("%s: %v", nombre, err)
		}
	}

	extorno := reciboValido()
	extorno.Tipo, extorno.PrimaTotal = domain.ReciboExtorno, -5000
	if err := extorno.Validate(); err != nil {
		t.Errorf("extorno negativo: %v", err)
	}
}

func TestEstadoAlGuardar(t *testing.T) {
	retenido := reciboValido()
	retenido.Retenido = true // RE llega como PENDIENTE

	casos := []struct {
		r        domain.Recibo
		anterior domain.EstadoRecibo
		want     domain.EstadoRecibo
	}{
		{retenido, "", domain.ReciboPendiente},                          // nuevo
		{retenido, domain.ReciboPendiente, domain.ReciboPendiente},      // seguía pendiente
		{retenido, domain.ReciboDevuelto, domain.ReciboDevuelto},        // no se oculta el impago
		{reciboValido(), domain.ReciboDevuelto, domain.ReciboPendiente}, // sin retención manda la compañía
		{retenido, domain.ReciboCobrado, domain.ReciboPendiente},        // retenido tras cobrarse
	}
	for _, c := range casos {
		if got := c.r.EstadoAlGuardar(c.anterior); got != c.want {
			t.Errorf("retenido=%v anterior=%q: %s, want %s", c.r.Retenido, c.anterior, got, c.want)
		}
	}
}
