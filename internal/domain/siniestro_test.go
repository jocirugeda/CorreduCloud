package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
)

func TestSiniestroValidate(t *testing.T) {
	ocurrencia := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	antes, despues := ocurrencia.AddDate(0, 0, -1), ocurrencia.AddDate(0, 1, 0)
	valido := func() domain.Siniestro {
		return domain.Siniestro{
			CompaniaDGS: "C0058", NumeroPoliza: "AUT-0001", NumeroSiniestro: "S1",
			Estado: domain.SiniestroAbierto, FechaOcurrencia: ocurrencia,
		}
	}
	if err := valido().Validate(); err != nil {
		t.Fatalf("válido: %v", err)
	}
	cerrado := valido()
	cerrado.Estado, cerrado.FechaCierre = domain.SiniestroCerrado, &despues
	if err := cerrado.Validate(); err != nil {
		t.Errorf("cerrado: %v", err)
	}

	casos := map[string]func(*domain.Siniestro){
		"sin número":         func(s *domain.Siniestro) { s.NumeroSiniestro = "" },
		"sin ocurrencia":     func(s *domain.Siniestro) { s.FechaOcurrencia = time.Time{} },
		"cierre previo":      func(s *domain.Siniestro) { s.Estado, s.FechaCierre = domain.SiniestroCerrado, &antes },
		"abierto con cierre": func(s *domain.Siniestro) { s.FechaCierre = &despues },
		"estado desconocido": func(s *domain.Siniestro) { s.Estado = "REABIERTO" },
	}
	for nombre, cambiar := range casos {
		s := valido()
		cambiar(&s)
		if err := s.Validate(); !errors.Is(err, domain.ErrSiniestroInvalido) {
			t.Errorf("%s: %v", nombre, err)
		}
	}
}
