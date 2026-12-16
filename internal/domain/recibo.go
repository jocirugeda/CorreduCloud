package domain

import (
	"errors"
	"fmt"
	"time"
)

// ErrReciboInvalido indica que un recibo no cumple las reglas del dominio.
var ErrReciboInvalido = errors.New("recibo inválido")

// EstadoRecibo es la situación de cobro del recibo para el cliente.
type EstadoRecibo string

// Estados de recibo.
const (
	ReciboPendiente EstadoRecibo = "PENDIENTE"
	ReciboCobrado   EstadoRecibo = "COBRADO"
	ReciboDevuelto  EstadoRecibo = "DEVUELTO"
	ReciboAnulado   EstadoRecibo = "ANULADO"
)

// TipoRecibo es la clase de recibo de EIAC (claves_claserecibo), con un valor
// por clase (PENDIENTES 1.8).
type TipoRecibo string

// Tipos de recibo.
const (
	ReciboNuevaProduccion          TipoRecibo = "NUEVA_PRODUCCION"
	ReciboCartera                  TipoRecibo = "CARTERA"
	ReciboPreCartera               TipoRecibo = "PRE_CARTERA"
	ReciboSuplemento               TipoRecibo = "SUPLEMENTO"
	ReciboMovimientos              TipoRecibo = "MOVIMIENTOS"
	ReciboExtorno                  TipoRecibo = "EXTORNO"
	ReciboPagoAnticipado           TipoRecibo = "PAGO_ANTICIPADO"
	ReciboParticipacionBeneficios  TipoRecibo = "PARTICIPACION_BENEFICIOS"
	ReciboAportacionExtraordinaria TipoRecibo = "APORTACION_EXTRAORDINARIA"
	ReciboAportacionPeriodica      TipoRecibo = "APORTACION_PERIODICA"
	ReciboTraspaso                 TipoRecibo = "TRASPASO"
)

// Recibo es un recibo de una póliza, identificado por la póliza (compañía,
// número y certificado) y su número.
//
// Liquidado indica que la compañía y el mediador ya lo han saldado en la
// liquidación periódica (EIAC LI): para el cliente sigue COBRADO. Retenido
// indica que la compañía lo tiene retenido o en incidencia (EIAC RE): por
// ejemplo, una devolución en recobro amistoso o un IBAN erróneo.
type Recibo struct {
	CompaniaDGS      string       `json:"companiaDGS"`
	NumeroPoliza     string       `json:"numeroPoliza"`
	Certificado      string       `json:"certificado,omitempty"`
	NumeroRecibo     string       `json:"numeroRecibo"`
	Tipo             TipoRecibo   `json:"tipo"`
	Estado           EstadoRecibo `json:"estado"`
	FechaEfecto      time.Time    `json:"fechaEfecto"`
	FechaVencimiento *time.Time   `json:"fechaVencimiento,omitempty"`
	PrimaNeta        *Importe     `json:"primaNeta,omitempty"`
	Impuestos        *Importe     `json:"impuestos,omitempty"` // cargos: prima total − prima neta
	PrimaTotal       Importe      `json:"primaTotal"`
	Comision         *Importe     `json:"comision,omitempty"`
	Liquidado        bool         `json:"liquidado,omitempty"`
	FechaLiquidacion *time.Time   `json:"fechaLiquidacion,omitempty"`
	Retenido         bool         `json:"retenido,omitempty"`
	// Objeto es el <Recibo> completo tal como llegó, para volcarlo en la nota.
	Objeto *NodoEIAC `json:"-"`
}

// Validate comprueba las reglas que el repositorio exige a un recibo.
func (r Recibo) Validate() error {
	switch {
	case r.CompaniaDGS == "":
		return fmt.Errorf("%w: falta la compañía", ErrReciboInvalido)
	case r.NumeroPoliza == "":
		return fmt.Errorf("%w: falta el número de póliza", ErrReciboInvalido)
	case r.NumeroRecibo == "":
		return fmt.Errorf("%w: falta el número de recibo", ErrReciboInvalido)
	case r.FechaEfecto.IsZero():
		return fmt.Errorf("%w: falta la fecha de efecto", ErrReciboInvalido)
	case r.FechaVencimiento != nil && r.FechaVencimiento.Before(r.FechaEfecto):
		return fmt.Errorf("%w: vencimiento %s anterior al efecto %s", ErrReciboInvalido,
			r.FechaVencimiento.Format(time.DateOnly), r.FechaEfecto.Format(time.DateOnly))
	case r.PrimaTotal < 0 && r.Tipo != ReciboExtorno:
		return fmt.Errorf("%w: prima total negativa %s en un recibo que no es extorno", ErrReciboInvalido, r.PrimaTotal)
	case r.FechaLiquidacion != nil && !r.Liquidado:
		return fmt.Errorf("%w: fecha de liquidación sin liquidar", ErrReciboInvalido)
	}

	switch r.Estado {
	case ReciboPendiente, ReciboCobrado, ReciboDevuelto, ReciboAnulado:
	default:
		return fmt.Errorf("%w: estado %q desconocido", ErrReciboInvalido, r.Estado)
	}
	switch r.Tipo {
	case ReciboNuevaProduccion, ReciboCartera, ReciboPreCartera, ReciboSuplemento, ReciboMovimientos,
		ReciboExtorno, ReciboPagoAnticipado, ReciboParticipacionBeneficios,
		ReciboAportacionExtraordinaria, ReciboAportacionPeriodica, ReciboTraspaso:
		return nil
	default:
		return fmt.Errorf("%w: tipo %q desconocido", ErrReciboInvalido, r.Tipo)
	}
}

// EstadoAlGuardar es el estado con el que se guarda el recibo, dado el que
// ya tenía (vacío si es nuevo). Un recibo retenido por la compañía llega como
// PENDIENTE, pero si ya estaba DEVUELTO se conserva DEVUELTO: así el impago
// no se oculta al gestor de cartera mientras se resuelve la incidencia.
func (r Recibo) EstadoAlGuardar(anterior EstadoRecibo) EstadoRecibo {
	if r.Retenido && anterior == ReciboDevuelto {
		return ReciboDevuelto
	}
	return r.Estado
}
