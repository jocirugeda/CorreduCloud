package ports

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
)

// CorpusIA es toda la cartera de CorreduCloud, leída de una vez para el canal
// IA_LOCAL (ADR 0006). Lleva los datos completos: la minimización de datos
// personales la hace render.WikiIA al escribir.
type CorpusIA struct {
	Clientes []PersonaAgenda // los que intervienen en alguna póliza, sin fusionados
	Polizas  []PolizaIA      // por compañía (DGS), número y certificado
}

// PolizaIA es una póliza con todo lo que cuelga de ella.
type PolizaIA struct {
	ID                 uuid.UUID
	CompaniaDGS        string
	CompaniaNombre     string
	RamoCodigo         string
	RamoNombre         string
	DatosSalud         bool // el ramo trata datos de salud (art. 9 RGPD)
	Numero             string
	Certificado        string
	Estado             string
	Producto           string
	DescripcionRiesgo  string
	FormaPago          string
	FechaEfecto        *time.Time
	FechaVencimiento   *time.Time
	FechaEfectoInicial *time.Time
	PrimaTotal         *domain.Importe
	NuevaProduccion    bool
	Actualizado        time.Time
	Intervinientes     []IntervinienteIA // por rol y cliente
	Recibos            []ReciboIA        // por fecha de efecto
	Siniestros         []SiniestroIA     // por fecha de ocurrencia
}

// IntervinienteIA es el papel de un cliente en una póliza.
type IntervinienteIA struct {
	ClienteID uuid.UUID
	Rol       string
}

// ReciboIA es un recibo de una póliza.
type ReciboIA struct {
	Numero           string
	Tipo             string
	Estado           string
	FechaEfecto      *time.Time
	FechaVencimiento *time.Time
	PrimaNeta        *domain.Importe
	Impuestos        *domain.Importe
	PrimaTotal       *domain.Importe
	Comision         *domain.Importe
	LiquidadoCia     bool
	Actualizado      time.Time
}

// SiniestroIA es un siniestro de una póliza.
type SiniestroIA struct {
	Numero          string
	Estado          string
	FechaOcurrencia *time.Time
	FechaApertura   *time.Time
	FechaCierre     *time.Time
	Descripcion     string
	ImporteReserva  *domain.Importe
	ImportePagado   *domain.Importe
	Actualizado     time.Time
}

// CorpusIARepo lee la cartera completa para el canal IA_LOCAL.
type CorpusIARepo interface {
	// CorpusIA lee clientes, contactos, pólizas, intervinientes, recibos y
	// siniestros en una misma instantánea.
	CorpusIA(ctx context.Context) (CorpusIA, error)
}
