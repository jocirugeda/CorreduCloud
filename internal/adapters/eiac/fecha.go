package eiac

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrFechaInvalida indica un valor xs:dateTime o xs:date incorrecto.
var ErrFechaInvalida = errors.New("fecha inválida")

// FechaIndefinida es el valor que EIAC usa como vencimiento de las pólizas
// vitalicias (31/12/9999).
var FechaIndefinida = time.Date(9999, time.December, 31, 0, 0, 0, 0, time.UTC)

var layoutsFecha = []string{
	"2006-01-02T15:04:05",
	"2006-01-02T15:04:05.999999999",
	time.RFC3339Nano,
	"2006-01-02",
	"2006-01-02Z07:00",
}

// ParseFecha interpreta un xs:dateTime o xs:date de EIAC y devuelve la fecha
// civil (medianoche UTC). Las horas se descartan: EIAC las envía a 00:00:00.
func ParseFecha(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("%w: vacía", ErrFechaInvalida)
	}

	for _, layout := range layoutsFecha {
		if t, err := time.Parse(layout, s); err == nil {
			return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
		}
	}
	return time.Time{}, fmt.Errorf("%w: %q", ErrFechaInvalida, s)
}
