package eiac

import (
	"errors"
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" // zona Europe/Madrid aunque la imagen no traiga zoneinfo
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

// zonaEIAC es la zona de las horas EIAC sin zona explícita: la de los
// sistemas de las compañías (hora peninsular española).
var zonaEIAC = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		panic(fmt.Sprintf("zona Europe/Madrid: %v", err)) // imposible con time/tzdata
	}
	return loc
}()

// ParseFechaHora interpreta un xs:dateTime de EIAC conservando la hora (p. ej.
// la fecha de un mensaje de siniestro). Sin zona explícita, la hora es la
// peninsular española.
func ParseFechaHora(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("%w: vacía", ErrFechaInvalida)
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, nil
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04:05.999999999"} {
		if t, err := time.ParseInLocation(layout, s, zonaEIAC); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("%w: %q", ErrFechaInvalida, s)
}
