package domain

import (
	"errors"
	"fmt"
	"time"
)

// ErrPolizaInvalida indica que una póliza no cumple las reglas del dominio.
var ErrPolizaInvalida = errors.New("póliza inválida")

// EstadoPoliza es la situación de la póliza en el repositorio unificado.
type EstadoPoliza string

// Estados de póliza.
const (
	PolizaVigente    EstadoPoliza = "VIGENTE"
	PolizaAnulada    EstadoPoliza = "ANULADA"
	PolizaSuspendida EstadoPoliza = "SUSPENDIDA"
	PolizaVencida    EstadoPoliza = "VENCIDA"
)

// FormaPago es la periodicidad del pago de la prima.
type FormaPago string

// Formas de pago. La cadena vacía significa "no informada".
const (
	PagoAnual         FormaPago = "ANUAL"
	PagoSemestral     FormaPago = "SEMESTRAL"
	PagoCuatrimestral FormaPago = "CUATRIMESTRAL"
	PagoTrimestral    FormaPago = "TRIMESTRAL"
	PagoBimestral     FormaPago = "BIMESTRAL"
	PagoMensual       FormaPago = "MENSUAL"
	PagoUnica         FormaPago = "UNICA"
	PagoIrregular     FormaPago = "IRREGULAR" // recibos fuera del calendario periódico
)

// Poliza es un contrato con una compañía. Se identifica por la clave natural
// (CompaniaDGS, NumeroPoliza, Certificado); los identificadores internos los
// asigna el repositorio. Certificado distingue los certificados (aplicaciones)
// de una misma póliza colectiva, que comparten número; vacío en las individuales.
//
// FechaEfecto es el efecto del periodo en curso; FechaEfectoInicial, el primer
// efecto del contrato. FechaPrimerVencimiento solo se informa cuando el primer
// periodo no dura un año (ajuste de vencimiento).
type Poliza struct {
	CompaniaDGS            string       `json:"companiaDGS"`
	RamoCodigo             string       `json:"ramoCodigo"`
	NumeroPoliza           string       `json:"numeroPoliza"`
	Certificado            string       `json:"certificado,omitempty"`
	Estado                 EstadoPoliza `json:"estado"`
	FechaEfecto            time.Time    `json:"fechaEfecto"`
	FechaEfectoInicial     time.Time    `json:"fechaEfectoInicial"`
	FechaPrimerVencimiento *time.Time   `json:"fechaPrimerVencimiento,omitempty"`
	FechaVencimiento       *time.Time   `json:"fechaVencimiento,omitempty"`
	FormaPago              FormaPago    `json:"formaPago,omitempty"`
	PrimaTotal             *Importe     `json:"primaTotal,omitempty"`
	Producto               string       `json:"producto,omitempty"`
	DescripcionRiesgo      string       `json:"descripcionRiesgo,omitempty"`
}

// PrimeraRenovacion es la fecha en que acaba el primer periodo de la póliza:
// FechaPrimerVencimiento si se informó y, si no, un año después del efecto
// inicial (el 29 de febrero pasa al 28, como en PostgreSQL).
func (p Poliza) PrimeraRenovacion() time.Time {
	return PrimeraRenovacion(p.FechaEfectoInicial, p.FechaPrimerVencimiento)
}

// PrimeraRenovacion calcula el fin del primer periodo a partir del efecto
// inicial y del primer vencimiento, si se informó (ver Poliza.PrimeraRenovacion).
func PrimeraRenovacion(efectoInicial time.Time, primerVencimiento *time.Time) time.Time {
	if primerVencimiento != nil {
		return *primerVencimiento
	}
	return MasUnAnio(efectoInicial)
}

// NuevaProduccion indica si la póliza está en su primer año de vida, hasta la
// primera renovación (definición de EIAC para la clase NP): el periodo en
// curso empieza antes de la primera renovación. Es la misma regla que la
// columna generada poliza.nueva_produccion.
func (p Poliza) NuevaProduccion() bool {
	return p.FechaEfecto.Before(p.PrimeraRenovacion())
}

// MasUnAnio suma un año a una fecha; si el día no existe en el año siguiente
// (29 de febrero) devuelve el último día del mes, igual que date + interval
// '1 year' en PostgreSQL.
func MasUnAnio(t time.Time) time.Time {
	r := t.AddDate(1, 0, 0)
	if r.Day() != t.Day() {
		r = r.AddDate(0, 0, -r.Day())
	}
	return r
}

// Validate comprueba las reglas que el repositorio exige a una póliza.
func (p Poliza) Validate() error {
	switch {
	case p.CompaniaDGS == "":
		return fmt.Errorf("%w: falta la compañía", ErrPolizaInvalida)
	case p.RamoCodigo == "":
		return fmt.Errorf("%w: falta el ramo", ErrPolizaInvalida)
	case p.NumeroPoliza == "":
		return fmt.Errorf("%w: falta el número de póliza", ErrPolizaInvalida)
	case p.FechaEfecto.IsZero():
		return fmt.Errorf("%w: falta la fecha de efecto", ErrPolizaInvalida)
	case p.FechaEfectoInicial.IsZero():
		return fmt.Errorf("%w: falta la fecha de efecto inicial", ErrPolizaInvalida)
	case p.FechaEfectoInicial.After(p.FechaEfecto):
		return fmt.Errorf("%w: efecto inicial %s posterior al efecto actual %s", ErrPolizaInvalida,
			p.FechaEfectoInicial.Format(time.DateOnly), p.FechaEfecto.Format(time.DateOnly))
	case p.FechaPrimerVencimiento != nil && !p.FechaPrimerVencimiento.After(p.FechaEfectoInicial):
		return fmt.Errorf("%w: primer vencimiento %s no posterior al efecto inicial %s", ErrPolizaInvalida,
			p.FechaPrimerVencimiento.Format(time.DateOnly), p.FechaEfectoInicial.Format(time.DateOnly))
	case p.FechaVencimiento != nil && p.FechaVencimiento.Before(p.FechaEfecto):
		return fmt.Errorf("%w: vencimiento %s anterior al efecto %s", ErrPolizaInvalida,
			p.FechaVencimiento.Format(time.DateOnly), p.FechaEfecto.Format(time.DateOnly))
	}

	switch p.Estado {
	case PolizaVigente, PolizaAnulada, PolizaSuspendida, PolizaVencida:
		return nil
	default:
		return fmt.Errorf("%w: estado %q desconocido", ErrPolizaInvalida, p.Estado)
	}
}

// Rol es el papel de un cliente en una póliza.
type Rol string

// Roles de interviniente.
const (
	RolTomador      Rol = "TOMADOR"
	RolAsegurado    Rol = "ASEGURADO"
	RolBeneficiario Rol = "BENEFICIARIO"
	RolConductor    Rol = "CONDUCTOR"
)

// Interviniente relaciona un cliente con una póliza a través de un rol.
type Interviniente struct {
	Rol     Rol     `json:"rol"`
	Cliente Cliente `json:"cliente"`
}

// TipoMovimiento es la operación que un fichero EIAC aplica a una póliza.
type TipoMovimiento string

// Tipos de movimiento de póliza.
const (
	MovNuevaProduccion TipoMovimiento = "NUEVA_PRODUCCION"
	MovSuplemento      TipoMovimiento = "SUPLEMENTO"
	MovAnulacion       TipoMovimiento = "ANULACION"
	MovCartera         TipoMovimiento = "CARTERA"
	MovRehabilitacion  TipoMovimiento = "REHABILITACION"
)

// MovimientoPoliza es una entrada inmutable del histórico de la póliza.
// DatosOrigen guarda el fragmento EIAC normalizado (JSON) para auditoría.
type MovimientoPoliza struct {
	Tipo        TipoMovimiento `json:"tipo"`
	Fecha       time.Time      `json:"fecha"`
	DatosOrigen []byte         `json:"-"`
}
