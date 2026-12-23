package ports

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
)

// Agregados y eventos de la outbox. Coinciden con outbox.agregado,
// outbox.evento y documento.agregado.
const (
	AgregadoCliente   = "CLIENTE"
	AgregadoPoliza    = "POLIZA"
	AgregadoRecibo    = "RECIBO"
	AgregadoSiniestro = "SINIESTRO"
	AgregadoFichero   = "FICHERO"  // informe de ingesta de un fichero EIAC
	AgregadoCompania  = "COMPANIA" // nota de compañía: desglose de su cartera por ramos

	EventoUpsert = "UPSERT"
	EventoDelete = "DELETE"
)

// Tipos de documento de las notas generadas (documento.tipo).
const (
	DocumentoFicha   = "FICHA"
	DocumentoRecibo  = "RECIBO"
	DocumentoInforme = "INFORME"
)

// ErrNoEncontrado indica que el agregado de un evento ya no existe.
var ErrNoEncontrado = errors.New("no encontrado")

// EventoOutbox es un evento pendiente de publicar.
type EventoOutbox struct {
	ID         int64
	Agregado   string
	AgregadoID uuid.UUID
	Evento     string
	Intentos   int
}

// ClienteVault son los datos de un cliente que se publican.
type ClienteVault struct {
	ID              uuid.UUID
	TipoDocumento   string
	Documento       string
	TipoPersona     string // F o J
	Nombre          string
	Apellido1       string
	Apellido2       string
	FechaNacimiento *time.Time
	Email           string // contactos principales (o el primero de su tipo)
	Telefono        string
	Direccion       string
	VaultCarpeta    string // carpeta publicada, "" si aún no se ha publicado
	Actualizado     time.Time
}

// IntervinienteVault es un cliente con su rol en una póliza.
type IntervinienteVault struct {
	Rol     string
	Cliente ClienteVault
}

// PolizaVault son los datos de una póliza que se publican, con su tomador.
type PolizaVault struct {
	ID               uuid.UUID
	CompaniaID       uuid.UUID
	CompaniaDGS      string
	CompaniaNombre   string
	CompaniaEtiqueta string // compania/MAPFRE
	RamoCodigo       string
	RamoNombre       string
	RamoEtiqueta     string // ramo/auto
	DatosSalud       bool
	Numero           string
	Certificado      string
	Estado           string
	FechaEfecto      time.Time
	// FechaEfectoInicial es el primer efecto del contrato; NuevaProduccion,
	// si sigue en su primer año (columna generada poliza.nueva_produccion).
	FechaEfectoInicial     time.Time
	FechaPrimerVencimiento *time.Time
	NuevaProduccion        bool
	FechaVencimiento       *time.Time
	FormaPago              string
	PrimaTotal             *domain.Importe
	Producto               string
	DescripcionRiesgo      string
	VaultCarpeta           string
	Actualizado            time.Time
	Tomador                ClienteVault
	Intervinientes         []IntervinienteVault // todos, tomador incluido
}

// CompaniaVault es una compañía con nota propia en el vault.
type CompaniaVault struct {
	ID       uuid.UUID
	DGS      string
	Nombre   string
	Etiqueta string // compania/MAPFRE
	// Actualizado es la última modificación de la compañía.
	Actualizado time.Time
}

// NotaCompaniaVault son los datos de la nota de una compañía: sus pólizas,
// ordenadas por ramo y número.
type NotaCompaniaVault struct {
	Compania CompaniaVault
	Polizas  []PolizaVault
}

// ReciboVault son los datos de un recibo que se publican.
type ReciboVault struct {
	ID               uuid.UUID
	Poliza           PolizaVault
	Numero           string
	Tipo             string
	Estado           string
	FechaEfecto      time.Time
	FechaVencimiento *time.Time
	PrimaNeta        *domain.Importe
	Impuestos        *domain.Importe
	PrimaTotal       domain.Importe
	Comision         *domain.Importe
	Liquidado        bool
	FechaLiquidacion *time.Time
	Retenido         bool
	Actualizado      time.Time
	// Objeto es el último <Recibo> recibido, completo. Solo se carga para la
	// nota del propio recibo; nil si no consta.
	Objeto *ObjetoEIACVault
}

// ObjetoEIACVault es un objeto EIAC completo, tal como llegó, que se vuelca
// en la sección "Datos EIAC" de la nota de su agregado.
type ObjetoEIACVault struct {
	Fichero  string    // nombre original del fichero en que llegó por última vez
	Recibido time.Time // cuándo llegó por última vez
	Objeto   domain.NodoEIAC
}

// AdjuntoVault es un fichero adjunto a un mensaje, ya copiado al vault.
type AdjuntoVault struct {
	Path        string // relativo a la raíz del vault
	Descripcion string
}

// MensajeVault es una nota de tramitación de un siniestro.
type MensajeVault struct {
	IDMensaje     string
	Fecha         time.Time
	Titulo        string
	TituloEntidad string
	Texto         string
	Origen        string
	Adjuntos      []AdjuntoVault
}

// SiniestroVault son los datos de un siniestro que se publican.
type SiniestroVault struct {
	ID              uuid.UUID
	Poliza          PolizaVault
	Numero          string
	Estado          string
	Descripcion     string
	FechaOcurrencia time.Time
	FechaApertura   *time.Time
	FechaCierre     *time.Time
	Reserva         *domain.Importe
	Pagado          *domain.Importe
	VaultCarpeta    string
	Actualizado     time.Time
	Mensajes        []MensajeVault // por fecha
	// Objetos son los <Siniestro> y <Mensaje> recibidos, completos y por orden
	// de llegada. Solo se cargan para la nota del propio siniestro.
	Objetos []ObjetoEIACVault
}

// NotaPolizaVault es el contenido de la nota de una póliza.
type NotaPolizaVault struct {
	Poliza     PolizaVault
	Recibos    []ReciboVault    // por fecha de efecto, más recientes primero
	Siniestros []SiniestroVault // por fecha de ocurrencia, más recientes primero
	// Objeto es la última <Poliza> recibida, completa; nil si no consta.
	Objeto *ObjetoEIACVault
}

// PolizaClienteVault es una póliza en la que participa un cliente.
type PolizaClienteVault struct {
	Poliza PolizaVault
	Roles  []string
}

// FichaClienteVault es el contenido de la ficha 360º de un cliente.
type FichaClienteVault struct {
	Cliente            ClienteVault
	Polizas            []PolizaClienteVault
	RecibosPendientes  []ReciboVault    // de las pólizas de las que es tomador
	SiniestrosAbiertos []SiniestroVault // ídem
	// Contactos son todos los datos de contacto del documento (de todas las
	// pólizas y ficheros en que aparece), por tipo y con el principal primero.
	Contactos []ContactoVault
	// Relacionados son las personas que comparten alguna póliza con el
	// cliente (F6): primero las que son tomadoras (el contacto principal del
	// grupo), luego por nombre.
	Relacionados []RelacionadoVault
}

// ContactoVault es un dato de contacto de un cliente.
type ContactoVault struct {
	Tipo      string // EMAIL, TEL, MOVIL o DIRECCION
	Valor     string
	Principal bool // el que consta cuando el cliente es tomador
}

// RelacionadoVault es una persona que comparte pólizas con un cliente.
type RelacionadoVault struct {
	Cliente  ClienteVault // con sus contactos principales
	Vinculos []VinculoVault
}

// EsTomador indica si el relacionado es tomador de alguna póliza compartida:
// es el contacto principal del grupo.
func (r RelacionadoVault) EsTomador() bool {
	for _, v := range r.Vinculos {
		for _, rol := range v.Roles {
			if rol == string(domain.RolTomador) {
				return true
			}
		}
	}
	return false
}

// VinculoVault es una póliza compartida y los roles del relacionado en ella.
type VinculoVault struct {
	Poliza PolizaVault
	Roles  []string
}

// InformeVault es el informe de ingesta de un fichero EIAC.
type InformeVault struct {
	ID             uuid.UUID
	NombreOriginal string
	SHA256         string
	VersionEIAC    string
	TipoMensaje    string
	CompaniaDGS    string
	Estado         string
	RegistrosTotal *int
	RegistrosOK    *int
	Recibido       time.Time
	Procesado      *time.Time
	Incidencias    []EIACRecordError
}

// NotaPublicada es la última versión publicada de la nota de un agregado.
type NotaPublicada struct {
	Path   string
	SHA256 string
}

// Partes de las notas partidas (ADR 0009): un agregado publica, además de su
// nota principal (parte ""), notas parciales con su propia ruta. La parte
// identifica la nota dentro del agregado: "recibos/2026", "ramo/2101"…
const (
	ParteRecibosAnio  = "recibos/"    // POLIZA: recibos de un ejercicio
	ParteMovimiento   = "movimiento/" // SINIESTRO: un objeto EIAC recibido
	ParteMensaje      = "mensaje/"    // SINIESTRO: un mensaje de tramitación
	ParteRamoCompania = "ramo/"       // COMPANIA: pólizas de un ramo
)

// NotaAGuardar registra en la BD la nota publicada de un agregado.
type NotaAGuardar struct {
	Agregado    string
	AgregadoID  uuid.UUID
	Parte       string // "" la nota principal; si no, una nota parcial (ADR 0009)
	Tipo        string // DocumentoFicha, DocumentoRecibo o DocumentoInforme
	ClienteID   *uuid.UUID
	PolizaID    *uuid.UUID
	SiniestroID *uuid.UUID
	Path        string
	SHA256      string
	Etiquetas   []string
}

// PublicacionRepo es lo que el publicador necesita de la BD.
type PublicacionRepo interface {
	// ReservarEventos reserva hasta max eventos pendientes durante plazo: si
	// no se marcan antes, vuelven a estar disponibles. Ordenados por id.
	ReservarEventos(ctx context.Context, max int, plazo time.Duration) ([]EventoOutbox, error)
	MarcarPublicado(ctx context.Context, id int64) error
	// MarcarFallido aplaza el evento con backoff exponencial.
	MarcarFallido(ctx context.Context, id int64, causa string) error

	// Lecturas. Devuelven ErrNoEncontrado si el agregado no existe.
	FichaCliente(ctx context.Context, id uuid.UUID) (FichaClienteVault, error)
	Poliza(ctx context.Context, id uuid.UUID) (NotaPolizaVault, error)
	Recibo(ctx context.Context, id uuid.UUID) (ReciboVault, error)
	Siniestro(ctx context.Context, id uuid.UUID) (SiniestroVault, error)
	Informe(ctx context.Context, id uuid.UUID) (InformeVault, error)
	Compania(ctx context.Context, id uuid.UUID) (NotaCompaniaVault, error)

	// NotaPublicada devuelve la nota publicada de un agregado (parte "" la
	// principal, o una nota parcial), si la hay.
	NotaPublicada(ctx context.Context, agregado string, id uuid.UUID, parte string) (NotaPublicada, bool, error)
	// PartesPublicadas devuelve las notas parciales publicadas de un
	// agregado, por parte (sin la principal).
	PartesPublicadas(ctx context.Context, agregado string, id uuid.UUID) (map[string]NotaPublicada, error)
	// GuardarNota registra la nota publicada de un agregado y sus etiquetas.
	GuardarNota(ctx context.Context, n NotaAGuardar) error
	// BorrarNota olvida una nota publicada de un agregado (parte "" la
	// principal).
	BorrarNota(ctx context.Context, agregado string, id uuid.UUID, parte string) error

	// FijarCarpeta registra la carpeta de un cliente, póliza o siniestro. Si
	// antes tenía otra (anterior != ""), actualiza las rutas guardadas por
	// debajo de ella (documentos, pólizas, siniestros) y encola la
	// regeneración de las notas que enlazan a la nota renombrada.
	FijarCarpeta(ctx context.Context, agregado string, id uuid.UUID, anterior, nueva string) error
}

// NotaEscrita es el resultado de escribir una nota en el vault.
type NotaEscrita struct {
	Path   string // relativo a la raíz del vault, con "/"
	SHA256 string
	// Escrita es false si el fichero ya tenía ese contenido.
	Escrita bool
	// CopiaEditada es la ruta en que se ha conservado la versión que un
	// usuario editó, si la había.
	CopiaEditada string
}

// VaultNotas escribe las notas generadas en el vault de Obsidian (ADR 0002).
// Las rutas son relativas a la raíz del vault, con "/" y ya saneadas; los
// fallos se envuelven en ErrInfraestructura.
type VaultNotas interface {
	// EscribirNota escribe contenido de forma atómica. Si el fichero ya tiene
	// ese contenido no lo toca. Si existe y no coincide con shaPublicado (la
	// última versión publicada, "" si no hay), alguien lo editó: lo conserva
	// como "… (editado AAAA-MM-DD).md" antes de escribir.
	EscribirNota(ctx context.Context, rel string, contenido []byte, shaPublicado string) (NotaEscrita, error)
	// RetirarNota borra una nota que ya no se genera. Si un usuario la editó
	// (no coincide con shaPublicado), la conserva como copia editada.
	RetirarNota(ctx context.Context, rel, shaPublicado string) (copiaEditada string, err error)
	// MoverCarpeta renombra o mueve una carpeta. Si no existe, no hace nada
	// y devuelve false; si el destino ya existe, es un error.
	MoverCarpeta(ctx context.Context, anterior, nueva string) (bool, error)
	// AsegurarCarpeta crea una carpeta (y sus padres) si no existe.
	AsegurarCarpeta(ctx context.Context, rel string) error
	// Existe indica si hay un fichero o carpeta en la ruta.
	Existe(ctx context.Context, rel string) (bool, error)
	// EscribirSiNoExiste escribe un fichero solo si no existe (bootstrap).
	EscribirSiNoExiste(ctx context.Context, rel string, contenido []byte) (bool, error)
	// SustituirSiCoincide sustituye un fichero por contenido solo si existe y
	// su SHA-256 es uno de anteriores (una versión generada que nadie ha
	// editado). Devuelve si lo ha sustituido.
	SustituirSiCoincide(ctx context.Context, rel string, contenido []byte, anteriores []string) (bool, error)
	// ComprobarEscritura verifica que se puede escribir y renombrar en el vault.
	ComprobarEscritura(ctx context.Context) error
}
