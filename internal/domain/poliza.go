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
type Poliza struct {
	CompaniaDGS       string       `json:"companiaDGS"`
	RamoCodigo        string       `json:"ramoCodigo"`
	NumeroPoliza      string       `json:"numeroPoliza"`
	Certificado       string       `json:"certificado,omitempty"`
	Estado            EstadoPoliza `json:"estado"`
	FechaEfecto       time.Time    `json:"fechaEfecto"`
	FechaVencimiento  *time.Time   `json:"fechaVencimiento,omitempty"`
	FormaPago         FormaPago    `json:"formaPago,omitempty"`
	PrimaTotal        *Importe     `json:"primaTotal,omitempty"`
	Producto          string       `json:"producto,omitempty"`
	DescripcionRiesgo string       `json:"descripcionRiesgo,omitempty"`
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
