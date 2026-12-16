package v06

import "github.com/jocirugeda/CorreduCloud/internal/domain"

// Tablas de traducción de las claves EIAC V06 al dominio.
//
// El XSD solo enumera los valores. Los significados de claves_situacionpoliza,
// claves_fraccionpago y claves_tipoidentificacion siguen las tablas maestras del
// diccionario de datos EIAC (TIREA / CIMA); ver docs/eiac-v06.md.

// situacionPoliza traduce claves_situacionpoliza. "PR" no está en la tabla: su
// significado depende de cuándo lo envía la entidad (ver situacionPR).
var situacionPoliza = map[string]domain.EstadoPoliza{
	"EV": domain.PolizaVigente,    // en vigor
	"AN": domain.PolizaAnulada,    // anulada
	"ES": domain.PolizaSuspendida, // en suspenso (sin cobertura temporalmente)
	"EX": domain.PolizaVencida,    // expirada: llegó a su fin sin renovación
}

// situacionPR es "PR": en EIAC, propuesta (pendiente de aceptación, firma o
// cobro del primer recibo), pero algunas entidades lo usan para "prorrogada".
// Si la situación es anterior a la fecha de efecto se trata como propuesta y la
// póliza se omite; si es igual o posterior, como prórroga de un contrato en
// vigor (VIGENTE, con aviso para revisarla).
const situacionPR = "PR"

// clasePoliza traduce claves_clasepoliza al tipo de movimiento.
var clasePoliza = map[string]domain.TipoMovimiento{
	"NP": domain.MovNuevaProduccion,
	"CA": domain.MovCartera,
	"SU": domain.MovSuplemento,
	"AN": domain.MovAnulacion,
	"PC": domain.MovCartera, // pre-cartera de pólizas colectivas
}

// fraccionPago traduce claves_fraccionpago.
var fraccionPago = map[string]domain.FormaPago{
	"AN": domain.PagoAnual,
	"SE": domain.PagoSemestral,
	"CU": domain.PagoCuatrimestral,
	"TR": domain.PagoTrimestral,
	"BI": domain.PagoBimestral,
	"ME": domain.PagoMensual,
	"UN": domain.PagoUnica,
	"EX": domain.PagoIrregular, // extraordinaria: suplementos, regularizaciones, extornos
}

// Claves de claves_tipoidentificacion. NI, CI y EX se validan igual: muchas
// entidades envían CIF con NI, así que el tipo real se deduce del documento.
const (
	idCIF          = "CI" // personas jurídicas
	idNIF          = "NI" // NIF / DNI
	idExtranjero   = "EX" // NIE
	idPasaporte    = "PS"
	idOtro         = "OT"
	idNoIdentifica = "NO" // no consta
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
	codPolizaProrrogada    = "POLIZA_PR_PRORROGADA"
	codClaseDesconocida    = "CLASE_POLIZA_DESCONOCIDA"
	codFraccionDesconocida = "FRACCION_PAGO_DESCONOCIDA"
	codPolizaInvalida      = "POLIZA_INVALIDA"
	codEfectoInicial       = "EFECTO_INICIAL_INCOHERENTE"
	codPrimerVencimiento   = "PRIMER_VENCIMIENTO_INCOHERENTE"
	codPersonaVacia        = "PERSONA_VACIA"
	codObjetoNoSoportado   = "OBJETO_NO_SOPORTADO"
)

// situacionRecibo traduce claves_situacionrecibo (PENDIENTES 1.8). LI
// (liquidado con la compañía) es COBRADO para el cliente y marca el recibo
// como liquidado; RE (retenido o en incidencia en la compañía) es PENDIENTE y
// marca el recibo como retenido (el repositorio conserva DEVUELTO si ya lo
// estaba, ver domain.Recibo.EstadoAlGuardar).
var situacionRecibo = map[string]domain.EstadoRecibo{
	"PE": domain.ReciboPendiente,
	"CO": domain.ReciboCobrado,
	"DE": domain.ReciboDevuelto,
	"AN": domain.ReciboAnulado,
	"LI": domain.ReciboCobrado,
	"RE": domain.ReciboPendiente,
}

// Claves de situación de recibo con tratamiento propio.
const (
	situacionLiquidado = "LI"
	situacionRetenido  = "RE"
)

// claseRecibo traduce claves_claserecibo: un tipo por clase.
var claseRecibo = map[string]domain.TipoRecibo{
	"NP": domain.ReciboNuevaProduccion,
	"CA": domain.ReciboCartera,
	"PC": domain.ReciboPreCartera,
	"SU": domain.ReciboSuplemento,
	"MO": domain.ReciboMovimientos,
	"EX": domain.ReciboExtorno,
	"PA": domain.ReciboPagoAnticipado,
	"PB": domain.ReciboParticipacionBeneficios,
	"AE": domain.ReciboAportacionExtraordinaria,
	"AP": domain.ReciboAportacionPeriodica,
	"TR": domain.ReciboTraspaso,
}

// Códigos de incidencia de los recibos.
const (
	codSituacionReciboDesconoc = "SITUACION_RECIBO_DESCONOCIDA"
	codClaseReciboDesconocida  = "CLASE_RECIBO_DESCONOCIDA"
	codReciboInvalido          = "RECIBO_INVALIDO"
)

// situacionSiniestro traduce claves_situacionsiniestro (PENDIENTES 1.9): AP
// (abierto) y RA (reabierto) son ABIERTO; EIAC no informa EN_TRAMITE.
var situacionSiniestro = map[string]domain.EstadoSiniestro{
	"AP": domain.SiniestroAbierto,
	"RA": domain.SiniestroAbierto,
	"CE": domain.SiniestroCerrado,
	"RC": domain.SiniestroRechazado,
}

// Códigos de incidencia de los siniestros.
const (
	codSituacionSiniestroDesc = "SITUACION_SINIESTRO_DESCONOCIDA"
	codSiniestroInvalido      = "SINIESTRO_INVALIDO"
)
