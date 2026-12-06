package ports

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
)

// Versiones EIAC soportadas. Coinciden con fichero_eiac.version_eiac.
const (
	EIACVersionV06  = "V06"
	EIACVersionV071 = "V07.1"
)

// Tipos de mensaje EIAC. Coinciden con fichero_eiac.tipo_mensaje.
const (
	EIACMensajePoliza      = "POLIZA"
	EIACMensajeRecibo      = "RECIBO"
	EIACMensajeSiniestro   = "SINIESTRO"
	EIACMensajeLiquidacion = "LIQUIDACION"
	// EIACMensajeMixto marca un fichero cuyos detalles de proceso declaran
	// varios tipos. Ningún lector lo procesa directamente: se divide en un
	// fichero por tipo con eiac.SplitPorTipo.
	EIACMensajeMixto = "MIXTO"
)

// EIACHeader resume la cabecera de un fichero EIAC: basta para elegir el
// lector adecuado y registrar el fichero antes de procesar su contenido.
type EIACHeader struct {
	Version       string // EIACVersionV06 o EIACVersionV071
	TipoMensaje   string // EIACMensaje*; vacío si no se puede deducir
	CodigoProceso string // código de proceso EIAC (131, 211…), si viene informado
	EmisorDGS     string // código DGS de la compañía emisora
	ReceptorDGS   string // código DGS del mediador receptor
	FechaCreacion time.Time
}

// Severidades de incidencia. Coinciden con incidencia_ingesta.severidad.
const (
	SeveridadError = "ERROR"
	SeveridadAviso = "AVISO"
)

// EIACRecordError es una incidencia localizada en un registro del fichero.
// Un ERROR descarta el registro; un AVISO no.
type EIACRecordError struct {
	Severidad string `json:"severidad"`
	Codigo    string `json:"codigo"`
	Mensaje   string `json:"mensaje"`
	XPath     string `json:"xpath"`
}

func (e EIACRecordError) Error() string {
	return fmt.Sprintf("%s %s en %s: %s", e.Severidad, e.Codigo, e.XPath, e.Mensaje)
}

// EIACPoliza es el resultado de mapear un objeto Poliza de EIAC al dominio.
type EIACPoliza struct {
	Poliza         domain.Poliza           `json:"poliza"`
	Intervinientes []domain.Interviniente  `json:"intervinientes"`
	Movimiento     domain.MovimientoPoliza `json:"movimiento"`
}

// EIACRecord es un objeto del fichero EIAC ya mapeado. Si alguna incidencia
// es un ERROR, Poliza es nil y el registro no debe persistirse.
type EIACRecord struct {
	Indice      int               `json:"indice"` // posición del objeto en <Objetos>, desde 1
	XPath       string            `json:"xpath"`
	Poliza      *EIACPoliza       `json:"poliza,omitempty"`
	Incidencias []EIACRecordError `json:"incidencias,omitempty"`
}

// HasErrors indica si alguna incidencia del registro es un ERROR.
func (r EIACRecord) HasErrors() bool {
	for _, inc := range r.Incidencias {
		if inc.Severidad == SeveridadError {
			return true
		}
	}
	return false
}

// EIACReader lee un fichero EIAC de una versión concreta en streaming.
type EIACReader interface {
	// Version devuelve la versión EIAC que implementa (EIACVersion*).
	Version() string
	// Supports indica si el lector sabe procesar un fichero con esta cabecera.
	Supports(header EIACHeader) bool
	// Read recorre el fichero y llama a emit por cada objeto. Las incidencias
	// de un registro no abortan la lectura; sí lo hacen un XML mal formado,
	// una cabecera no soportada, la cancelación de ctx o un error de emit.
	Read(ctx context.Context, r io.Reader, emit func(EIACRecord) error) error
}
