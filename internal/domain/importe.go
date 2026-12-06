package domain

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrImporteInvalido indica un importe con formato incorrecto.
var ErrImporteInvalido = errors.New("importe inválido")

// Importe es una cantidad en euros expresada en céntimos, para operar sin
// errores de redondeo. Corresponde a NUMERIC(12,2) en la base de datos.
type Importe int64

// maxImporte es el mayor valor que cabe en NUMERIC(12,2), en céntimos.
const maxImporte = 999_999_999_999

// ParseImporte convierte un decimal con punto y como mucho dos decimales
// ("1000", "1000.5", "-50.25") en un Importe.
func ParseImporte(s string) (Importe, error) {
	s = strings.TrimSpace(s)

	signo := int64(1)
	switch {
	case strings.HasPrefix(s, "-"):
		signo, s = -1, s[1:]
	case strings.HasPrefix(s, "+"):
		s = s[1:]
	}

	entera, decimales, _ := strings.Cut(s, ".") // sin punto, decimales queda vacío
	if entera == "" || !esDigitos(entera) || (decimales != "" && !esDigitos(decimales)) || len(decimales) > 2 {
		return 0, fmt.Errorf("%w: %q", ErrImporteInvalido, s)
	}

	euros, err := strconv.ParseInt(entera, 10, 64)
	if err != nil || euros > maxImporte/100 {
		return 0, fmt.Errorf("%w: %q fuera de rango", ErrImporteInvalido, s)
	}

	centimos := int64(0)
	if decimales != "" {
		decimales += strings.Repeat("0", 2-len(decimales))
		// Ya validado: dos dígitos.
		centimos = int64(decimales[0]-'0')*10 + int64(decimales[1]-'0')
	}

	return Importe(signo * (euros*100 + centimos)), nil
}

// String devuelve el importe con dos decimales, p. ej. "1000.00".
func (i Importe) String() string {
	signo := ""
	v := int64(i)
	if v < 0 {
		signo, v = "-", -v
	}
	return fmt.Sprintf("%s%d.%02d", signo, v/100, v%100)
}

// MarshalText permite serializar el importe como "1000.00" en JSON.
func (i Importe) MarshalText() ([]byte, error) { return []byte(i.String()), nil }

// UnmarshalText es el inverso de MarshalText.
func (i *Importe) UnmarshalText(b []byte) error {
	v, err := ParseImporte(string(b))
	if err != nil {
		return err
	}
	*i = v
	return nil
}
