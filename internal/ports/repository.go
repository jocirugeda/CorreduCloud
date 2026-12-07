package ports

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
)

// Estados de un fichero EIAC. Coinciden con fichero_eiac.estado.
const (
	FicheroRecibido  = "RECIBIDO"
	FicheroValidado  = "VALIDADO"
	FicheroProcesado = "PROCESADO"
	FicheroConAvisos = "CON_AVISOS"
	FicheroRechazado = "RECHAZADO"
)

// Códigos de incidencia de la ingesta (además de los de cada lector).
const (
	CodFicheroDemasiadoGrande = "FICHERO_DEMASIADO_GRANDE"
	CodXSDInvalido            = "XSD_INVALIDO"
	CodXSDNoDisponible        = "XSD_NO_DISPONIBLE"
	CodSinLector              = "SIN_LECTOR"
	CodXMLInvalido            = "XML_INVALIDO"
	CodCompaniaDesconocida    = "COMPANIA_DESCONOCIDA"
	CodRamoDesconocido        = "RAMO_DESCONOCIDO"
	CodDatosRechazadosBD      = "DATOS_RECHAZADOS_BD"
	CodPolizaDesconocida      = "POLIZA_DESCONOCIDA"
	CodSiniestroDesconocido   = "SINIESTRO_DESCONOCIDO"
	CodSiniestroAmbiguo       = "SINIESTRO_AMBIGUO"
	CodAdjuntoNoEncontrado    = "ADJUNTO_NO_ENCONTRADO"
)

// FicheroEIAC son los datos con los que se registra un fichero recibido.
type FicheroEIAC struct {
	NombreOriginal string
	SHA256         string // hexadecimal en minúsculas
	Header         EIACHeader
}

// FicheroRegistrado es el resultado de registrar un fichero.
type FicheroRegistrado struct {
	ID uuid.UUID
	// Duplicado indica que ya se había recibido un fichero con el mismo
	// SHA-256: ID y Estado son los del fichero original y no debe procesarse.
	Duplicado bool
	Estado    string
}

// ResultadoFichero es el estado final de un fichero y sus incidencias.
type ResultadoFichero struct {
	Estado         string
	RegistrosTotal int
	RegistrosOK    int
	Incidencias    []EIACRecordError
}

// Repository es el repositorio unificado (PostgreSQL).
type Repository interface {
	// RegistrarFichero da de alta un fichero en estado RECIBIDO, con la
	// compañía emisora de su cabecera si está en el catálogo.
	RegistrarFichero(ctx context.Context, f FicheroEIAC) (FicheroRegistrado, error)

	// ActualizarFichero fija el estado y los contadores de un fichero y
	// añade sus incidencias. Con un estado final (PROCESADO, CON_AVISOS,
	// RECHAZADO) encola además la publicación de su informe de ingesta.
	ActualizarFichero(ctx context.Context, id uuid.UUID, r ResultadoFichero) error

	// GuardarRegistros ejecuta fn en una única transacción, con el autor de
	// auditoría fijado. Si fn devuelve un error, no se guarda nada.
	GuardarRegistros(ctx context.Context, ficheroID uuid.UUID, autor string, fn func(Lote) error) error
}

// Lote guarda los registros de un fichero dentro de la transacción de
// GuardarRegistros.
type Lote interface {
	// GuardarPoliza guarda una póliza con sus intervinientes (clientes y
	// contactos), su movimiento y los eventos de outbox de lo que haya
	// cambiado. Cada póliza va en su propio punto de guardado.
	//
	// Devuelve las incidencias del registro: avisos (p. ej.
	// NOMBRE_DISCREPANTE) o un ERROR si los datos no se pueden guardar
	// (compañía o ramo desconocidos, restricción violada); con un ERROR la
	// póliza no deja rastro. El error de retorno queda para los fallos de
	// infraestructura, que abortan el lote: se envuelven en ErrInfraestructura.
	GuardarPoliza(ctx context.Context, p EIACPoliza) ([]EIACRecordError, error)

	// GuardarRecibo guarda un recibo de una póliza ya cargada (buscada por
	// compañía, número y certificado) y encola su evento si cambia. Una
	// póliza o compañía desconocida es un ERROR del registro. Va en su propio
	// punto de guardado.
	GuardarRecibo(ctx context.Context, r domain.Recibo) ([]EIACRecordError, error)

	// GuardarSiniestro guarda un siniestro de una póliza ya cargada, como
	// GuardarRecibo, y encola su evento si cambia.
	GuardarSiniestro(ctx context.Context, s domain.Siniestro) ([]EIACRecordError, error)

	// GuardarMensaje guarda un mensaje como nota de su siniestro (buscado por
	// compañía y número) y, por cada adjunto, llama a copiar y registra el
	// fichero copiado como documento del siniestro. Encola la regeneración
	// del siniestro si algo cambia. Va en su propio punto de guardado.
	//
	// Un siniestro desconocido o ambiguo es un ERROR del registro. Si copiar
	// devuelve ErrAdjuntoNoEncontrado, el adjunto se omite con un AVISO; otro
	// error de copiar aborta el lote, como los fallos de infraestructura.
	GuardarMensaje(ctx context.Context, m EIACMensaje, copiar CopiarAdjunto) ([]EIACRecordError, error)
}

// SiniestroDestino es el siniestro al que va un adjunto.
type SiniestroDestino struct {
	ID          uuid.UUID
	CompaniaDGS string
	Numero      string
}

// CopiarAdjunto copia al vault el fichero de un adjunto de un mensaje.
type CopiarAdjunto func(ctx context.Context, s SiniestroDestino, m EIACMensaje, a EIACAdjunto) (FicheroVault, error)

// ErrAdjuntoNoEncontrado indica que el fichero de un adjunto no ha llegado.
var ErrAdjuntoNoEncontrado = errors.New("fichero adjunto no encontrado")

// RutaVault es el destino de un fichero en el vault. Los segmentos se sanean
// al escribir (caracteres que rompen los wikilinks, longitud). Hay un solo
// vault, también para los datos de salud (obsidian-vault.md 6.2).
type RutaVault struct {
	Segmentos []string
}

// FicheroVault es un fichero escrito en el vault.
type FicheroVault struct {
	Path   string // relativo a la raíz del vault, con "/"
	SHA256 string
}

// VaultStore escribe ficheros en el vault de Obsidian (ADR 0002).
type VaultStore interface {
	// CopiarFichero copia origen a destino de forma atómica (fichero
	// temporal y renombrado). Si el destino ya tiene el mismo contenido no
	// lo reescribe. Los fallos se envuelven en ErrInfraestructura.
	CopiarFichero(ctx context.Context, origen string, destino RutaVault) (FicheroVault, error)
}

// ErrInfraestructura marca los fallos que no dependen del contenido del
// fichero (base de datos caída, disco, herramienta externa): el fichero no se
// rechaza y puede reintentarse.
var ErrInfraestructura = errors.New("fallo de infraestructura")

// ErrXSDNoDisponible indica que no hay XSD para la versión EIAC del fichero.
var ErrXSDNoDisponible = errors.New("XSD no disponible para la versión EIAC")

// XSDValidator valida un fichero EIAC contra los XSD oficiales de su versión.
type XSDValidator interface {
	// Validate devuelve un ERROR por cada problema encontrado (vacío si el
	// fichero es válido). El error de retorno es ErrXSDNoDisponible o un
	// fallo de infraestructura.
	Validate(ctx context.Context, version, path string) ([]EIACRecordError, error)
}
