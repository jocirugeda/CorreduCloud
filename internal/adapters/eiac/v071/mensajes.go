package v071

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// ErrMensajesNoSoportado indica un fichero que el lector de mensajes no
// procesa (otra versión u otro tipo de mensaje).
var ErrMensajesNoSoportado = errors.New("fichero no soportado por el lector EIAC V07.1 de mensajes")

// Códigos de incidencia del lector de mensajes.
const (
	CodMensajeSinID          = "MENSAJE_SIN_ID"
	CodMensajeSinSiniestro   = "MENSAJE_SIN_SINIESTRO"
	CodMensajeFechaInvalida  = "MENSAJE_FECHA_INVALIDA"
	CodAdjuntoSinNombre      = "ADJUNTO_SIN_NOMBRE"
	CodAdjuntoNombreInvalido = "ADJUNTO_NOMBRE_INVALIDO"
	CodAdjuntosAusentes      = "ADJUNTOS_AUSENTES"
	codObjetoNoSoportado     = "OBJETO_NO_SOPORTADO"
)

const elementoMensaje = "Mensaje"

// LectorMensajes lee los ficheros EIAC V07.1 de mensajes de siniestro
// (objeto <Mensaje>, ClaseMensaje MS, proceso 601). Cada mensaje es una nota
// de tramitación del siniestro; sus adjuntos son referencias a ficheros que
// llegan aparte, junto al XML.
type LectorMensajes struct{}

var _ ports.EIACReader = LectorMensajes{}

// NewLectorMensajes crea el lector de mensajes V07.1.
func NewLectorMensajes() LectorMensajes { return LectorMensajes{} }

// Version implementa ports.EIACReader.
func (LectorMensajes) Version() string { return ports.EIACVersionV071 }

// Supports implementa ports.EIACReader.
func (LectorMensajes) Supports(h ports.EIACHeader) bool {
	return h.Version == ports.EIACVersionV071 && h.TipoMensaje == ports.EIACMensajeMensaje
}

// Read implementa ports.EIACReader.
func (lm LectorMensajes) Read(ctx context.Context, r io.Reader, emit func(ports.EIACRecord) error) error {
	dec := eiac.NewDecoder(r)
	h, err := eiac.ReadHeader(dec)
	if err != nil {
		return fmt.Errorf("leer cabecera EIAC: %w", err)
	}
	if !lm.Supports(h) {
		return fmt.Errorf("%w: versión %s, mensaje %q", ErrMensajesNoSoportado, h.Version, h.TipoMensaje)
	}

	return eiac.LeerObjetos(ctx, dec, func(start *xml.StartElement, rec *ports.EIACRecord) error {
		if start.Name.Local != elementoMensaje {
			if err := dec.Skip(); err != nil {
				return fmt.Errorf("saltar %s: %w", rec.XPath, err)
			}
			rec.Incidencias = []ports.EIACRecordError{{
				Severidad: ports.SeveridadAviso,
				Codigo:    codObjetoNoSoportado,
				Mensaje:   fmt.Sprintf("objeto <%s> no soportado por el lector de mensajes V07.1: se ignora", start.Name.Local),
				XPath:     rec.XPath,
			}}
			return nil
		}

		var x xmlMensaje
		objeto, err := eiac.DecodificarObjeto(dec, start, &x)
		if err != nil {
			return fmt.Errorf("decodificar %s: %w", rec.XPath, err)
		}
		rec.Mensaje, rec.Incidencias = mapMensaje(&x, h.EmisorDGS, eiac.XPath(rec.XPath))
		if rec.Mensaje != nil {
			rec.Mensaje.Objeto = objeto
		}
		return nil
	}, emit)
}

type xmlMensaje struct {
	Datos struct {
		Fecha         string       `xml:"Fecha"`
		IDMensaje     string       `xml:"IdMensaje"`
		Sistema       string       `xml:"Sistema"`
		Contenido     string       `xml:"Contenido"`
		ExisteAdjunto string       `xml:"ExisteAdjunto"`
		Adjuntos      []xmlAdjunto `xml:"Adjuntos>Adjunto"`
	} `xml:"DatosMensaje"`
	Siniestro struct {
		IDSiniestroEntidad string `xml:"IdSiniestroEntidad"`
		Ambito             string `xml:"Ambito"`
		Titulo             string `xml:"Titulo"`
		TituloEntidad      string `xml:"TituloEntidad"`
	} `xml:"MensajeSiniestro"`
}

type xmlAdjunto struct {
	ClaseDocumento string `xml:"ClaseDocumento"`
	Descripcion    string `xml:"Descripcion"`
	Nombre         string `xml:"Nombre"`
}

// mapMensaje traduce un <Mensaje>. Sin identificador, siniestro o fecha
// válida el registro es un ERROR (Mensaje nil); los adjuntos sin nombre
// utilizable se omiten con un AVISO.
func mapMensaje(x *xmlMensaje, companiaDGS string, ruta eiac.XPath) (*ports.EIACMensaje, []ports.EIACRecordError) {
	var incs []ports.EIACRecordError
	incidencia := func(sev, cod string, xp eiac.XPath, format string, args ...any) {
		incs = append(incs, ports.EIACRecordError{
			Severidad: sev, Codigo: cod, Mensaje: fmt.Sprintf(format, args...), XPath: xp.String(),
		})
	}
	datos := ruta.Hijo("DatosMensaje")

	m := ports.EIACMensaje{
		CompaniaDGS:     strings.TrimSpace(companiaDGS),
		NumeroSiniestro: strings.TrimSpace(x.Siniestro.IDSiniestroEntidad),
		IDMensaje:       strings.TrimSpace(x.Datos.IDMensaje),
		Contenido:       strings.TrimSpace(x.Datos.Contenido),
		Ambito:          strings.TrimSpace(x.Siniestro.Ambito),
		Titulo:          strings.TrimSpace(x.Siniestro.Titulo),
		TituloEntidad:   strings.TrimSpace(x.Siniestro.TituloEntidad),
	}
	if m.IDMensaje == "" {
		incidencia(ports.SeveridadError, CodMensajeSinID, datos.Hijo("IdMensaje"), "el mensaje no tiene identificador")
	}
	if m.NumeroSiniestro == "" {
		incidencia(ports.SeveridadError, CodMensajeSinSiniestro, ruta.Hijo("MensajeSiniestro", "IdSiniestroEntidad"),
			"el mensaje no indica el siniestro")
	}
	fecha, err := eiac.ParseFechaHora(x.Datos.Fecha)
	if err != nil {
		incidencia(ports.SeveridadError, CodMensajeFechaInvalida, datos.Hijo("Fecha"), "fecha del mensaje: %v", err)
	}
	m.Fecha = fecha
	// xs:boolean: true, false, 1 o 0. Un valor ilegible deja false, que es
	// lo prudente (se trata como nota escrita por una persona).
	m.Sistema, _ = strconv.ParseBool(strings.TrimSpace(x.Datos.Sistema)) //nolint:errcheck // ver comentario

	for i, a := range x.Datos.Adjuntos {
		xp := datos.Hijo("Adjuntos").Indice("Adjunto", i+1)
		adj := ports.EIACAdjunto{
			Nombre:         strings.TrimSpace(a.Nombre),
			Descripcion:    strings.TrimSpace(a.Descripcion),
			ClaseDocumento: strings.TrimSpace(a.ClaseDocumento),
			XPath:          xp.String(),
		}
		switch {
		case adj.Nombre == "":
			incidencia(ports.SeveridadAviso, CodAdjuntoSinNombre, xp,
				"el adjunto %q no indica el nombre del fichero: se omite", adj.Descripcion)
		case !nombreSeguro(adj.Nombre):
			incidencia(ports.SeveridadAviso, CodAdjuntoNombreInvalido, xp.Hijo("Nombre"),
				"nombre de fichero adjunto no admitido %q: se omite", adj.Nombre)
		default:
			m.Adjuntos = append(m.Adjuntos, adj)
		}
	}
	if existe, _ := strconv.ParseBool(strings.TrimSpace(x.Datos.ExisteAdjunto)); existe && len(x.Datos.Adjuntos) == 0 { //nolint:errcheck // ilegible = sin adjuntos
		incidencia(ports.SeveridadAviso, CodAdjuntosAusentes, datos.Hijo("ExisteAdjunto"),
			"el mensaje indica que tiene adjuntos pero no los referencia")
	}

	for _, inc := range incs {
		if inc.Severidad == ports.SeveridadError {
			return nil, incs
		}
	}
	return &m, incs
}

// nombreSeguro admite solo un nombre de fichero simple: el adjunto se busca
// en el directorio del XML, así que no puede llevar rutas.
func nombreSeguro(nombre string) bool {
	if nombre == "." || nombre == ".." || strings.HasPrefix(nombre, ".") {
		return false
	}
	return !strings.ContainsAny(nombre, "/\\\x00")
}
