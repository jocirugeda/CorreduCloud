package domain

import (
	"errors"
	"fmt"
	"time"
)

// ErrSiniestroInvalido indica que un siniestro no cumple las reglas del dominio.
var ErrSiniestroInvalido = errors.New("siniestro inválido")

// EstadoSiniestro es la situación de tramitación del siniestro.
type EstadoSiniestro string

// Estados de siniestro. EIAC no distingue un siniestro en trámite de uno
// abierto (PENDIENTES 1.9): la ingesta solo produce ABIERTO, CERRADO y
// RECHAZADO; EN_TRAMITE queda para la gestión manual.
const (
	SiniestroAbierto   EstadoSiniestro = "ABIERTO"
	SiniestroEnTramite EstadoSiniestro = "EN_TRAMITE"
	SiniestroCerrado   EstadoSiniestro = "CERRADO"
	SiniestroRechazado EstadoSiniestro = "RECHAZADO"
)

// Siniestro es un siniestro de una póliza, identificado por la póliza
// (compañía, número y certificado) y su número.
type Siniestro struct {
	CompaniaDGS     string          `json:"companiaDGS"`
	NumeroPoliza    string          `json:"numeroPoliza"`
	Certificado     string          `json:"certificado,omitempty"`
	NumeroSiniestro string          `json:"numeroSiniestro"`
	Estado          EstadoSiniestro `json:"estado"`
	FechaOcurrencia time.Time       `json:"fechaOcurrencia"`
	FechaApertura   *time.Time      `json:"fechaApertura,omitempty"`
	FechaCierre     *time.Time      `json:"fechaCierre,omitempty"`
	Descripcion     string          `json:"descripcion,omitempty"`
	ImporteReserva  *Importe        `json:"importeReserva,omitempty"`
	ImportePagado   *Importe        `json:"importePagado,omitempty"`
	// Objeto es el <Siniestro> completo tal como llegó, para volcarlo en la nota.
	Objeto *NodoEIAC `json:"-"`
}

// Validate comprueba las reglas que el repositorio exige a un siniestro.
func (s Siniestro) Validate() error {
	switch {
	case s.CompaniaDGS == "":
		return fmt.Errorf("%w: falta la compañía", ErrSiniestroInvalido)
	case s.NumeroPoliza == "":
		return fmt.Errorf("%w: falta el número de póliza", ErrSiniestroInvalido)
	case s.NumeroSiniestro == "":
		return fmt.Errorf("%w: falta el número de siniestro", ErrSiniestroInvalido)
	case s.FechaOcurrencia.IsZero():
		return fmt.Errorf("%w: falta la fecha de ocurrencia", ErrSiniestroInvalido)
	case s.FechaCierre != nil && s.FechaCierre.Before(s.FechaOcurrencia):
		return fmt.Errorf("%w: cierre %s anterior a la ocurrencia %s", ErrSiniestroInvalido,
			s.FechaCierre.Format(time.DateOnly), s.FechaOcurrencia.Format(time.DateOnly))
	}

	switch s.Estado {
	case SiniestroAbierto, SiniestroEnTramite:
		if s.FechaCierre != nil {
			return fmt.Errorf("%w: siniestro %s con fecha de cierre", ErrSiniestroInvalido, s.Estado)
		}
		return nil
	case SiniestroCerrado, SiniestroRechazado:
		return nil
	default:
		return fmt.Errorf("%w: estado %q desconocido", ErrSiniestroInvalido, s.Estado)
	}
}
