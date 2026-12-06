package v06

import "github.com/jocirugeda/CorreduCloud/internal/domain"

// Tablas de traducción de las claves EIAC V06 al dominio.
//
// El XSD solo enumera los valores; los significados de claves_situacionpoliza,
// claves_fraccionpago y claves_tipoidentificacion se han interpretado a partir
// de las siglas y deben confirmarse con el diccionario de datos EIAC (CIMA).

// situacionPoliza traduce claves_situacionpoliza. "PR" (propuesta) no es aún
// un contrato: se omite con un aviso.
var situacionPoliza = map[string]domain.EstadoPoliza{
	"EV": domain.PolizaVigente,    // en vigor
	"AN": domain.PolizaAnulada,    // anulada
	"ES": domain.PolizaSuspendida, // en suspenso
	"EX": domain.PolizaVencida,    // extinguida
}

const situacionPropuesta = "PR"

// clasePoliza traduce claves_clasepoliza al tipo de movimiento.
var clasePoliza = map[string]domain.TipoMovimiento{
	"NP": domain.MovNuevaProduccion,
	"CA": domain.MovCartera,
	"SU": domain.MovSuplemento,
	"AN": domain.MovAnulacion,
	"PC": domain.MovCartera, // pre-cartera de pólizas colectivas
}

// fraccionPago traduce claves_fraccionpago. "EX" no tiene equivalente y deja
// la forma de pago sin informar.
var fraccionPago = map[string]domain.FormaPago{
	"AN": domain.PagoAnual,
	"SE": domain.PagoSemestral,
	"CU": domain.PagoCuatrimestral,
	"TR": domain.PagoTrimestral,
	"BI": domain.PagoBimestral,
	"ME": domain.PagoMensual,
	"UN": domain.PagoUnica,
}

// Claves de claves_tipoidentificacion.
const (
	idCIF          = "CI"
	idNIF          = "NI"
	idExtranjero   = "EX" // NIE
	idPasaporte    = "PS"
	idOtro         = "OT"
	idNoIdentifica = "NO"
)

// claseTelefonoMovil es la clave de móvil en claves_telefono.
const claseTelefonoMovil = "MV"

// Códigos de incidencia.
const (
	codDocumentoInvalido   = "DOCUMENTO_INVALIDO"
	codSinIdentificar      = "PERSONA_SIN_IDENTIFICAR"
	codTipoIdentificacion  = "TIPO_IDENTIFICACION_DESCONOCIDO"
	codFechaInvalida       = "FECHA_INVALIDA"
	codImporteInvalido     = "IMPORTE_INVALIDO"
	codSituacionDesconoc   = "SITUACION_DESCONOCIDA"
	codPolizaPropuesta     = "POLIZA_EN_PROPUESTA"
	codClaseDesconocida    = "CLASE_POLIZA_DESCONOCIDA"
	codFraccionDesconocida = "FRACCION_PAGO_DESCONOCIDA"
	codPolizaInvalida      = "POLIZA_INVALIDA"
	codPersonaVacia        = "PERSONA_VACIA"
	codObjetoNoSoportado   = "OBJETO_NO_SOPORTADO"
)
