package eiac

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/text/encoding/charmap"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// Namespace es el espacio de nombres de los ficheros EIAC (V06 y V07.1).
const Namespace = "http://www.tirea.es/EIAC/ProcesosEIAC"

// Nombres de los elementos raíz.
const (
	ElementoRaiz     = "ProcesosEIAC"
	ElementoCabecera = "Cabecera"
	ElementoObjetos  = "Objetos"
)

var (
	// ErrNoEIAC indica que el documento no es un fichero EIAC.
	ErrNoEIAC = errors.New("el documento no es un fichero EIAC")
	// ErrVersionNoSoportada indica una versión EIAC desconocida.
	ErrVersionNoSoportada = errors.New("versión EIAC no soportada")
)

// NewDecoder crea un decodificador XML para ficheros EIAC. encoding/xml no
// resuelve entidades externas (no hay XXE); además se admiten ficheros en
// ISO-8859-1/Windows-1252, habituales en sistemas de compañías.
func NewDecoder(r io.Reader) *xml.Decoder {
	dec := xml.NewDecoder(r)
	dec.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		switch strings.ToLower(label) {
		case "iso-8859-1", "iso8859-1", "latin1":
			return charmap.ISO8859_1.NewDecoder().Reader(input), nil
		case "windows-1252", "cp1252":
			return charmap.Windows1252.NewDecoder().Reader(input), nil
		default:
			return nil, fmt.Errorf("codificación %q no soportada", label)
		}
	}
	return dec
}

// DetectHeader lee solo la cabecera de un fichero EIAC. Consume el lector:
// para procesar el fichero después hay que volver a abrirlo o rebobinarlo.
func DetectHeader(r io.Reader) (ports.EIACHeader, error) {
	return ReadHeader(NewDecoder(r))
}

// ReadHeader avanza el decodificador hasta el final de <Cabecera> y la
// devuelve. Tras la llamada, el siguiente elemento es <Objetos>.
func ReadHeader(dec *xml.Decoder) (ports.EIACHeader, error) {
	root, err := nextStart(dec)
	if err != nil {
		return ports.EIACHeader{}, fmt.Errorf("leer elemento raíz: %w", err)
	}
	if root.Name.Local != ElementoRaiz || root.Name.Space != Namespace {
		return ports.EIACHeader{}, fmt.Errorf("%w: raíz {%s}%s", ErrNoEIAC, root.Name.Space, root.Name.Local)
	}

	start, err := nextStart(dec)
	if err != nil {
		return ports.EIACHeader{}, fmt.Errorf("leer cabecera: %w", err)
	}
	if start.Name.Local != ElementoCabecera {
		return ports.EIACHeader{}, fmt.Errorf("%w: se esperaba <Cabecera>, se encontró <%s>", ErrNoEIAC, start.Name.Local)
	}

	var cab xmlCabecera
	if err := dec.DecodeElement(&cab, &start); err != nil {
		return ports.EIACHeader{}, fmt.Errorf("decodificar cabecera: %w", err)
	}

	return cab.toHeader()
}

// NextStart devuelve el siguiente elemento de apertura, o nil si antes se
// cierra el elemento actual. Ignora texto, comentarios e instrucciones.
func NextStart(dec *xml.Decoder) (*xml.StartElement, error) {
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			return &t, nil
		case xml.EndElement:
			return nil, nil
		}
	}
}

func nextStart(dec *xml.Decoder) (xml.StartElement, error) {
	start, err := NextStart(dec)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return xml.StartElement{}, fmt.Errorf("%w: documento vacío o truncado", ErrNoEIAC)
		}
		return xml.StartElement{}, err
	}
	if start == nil {
		return xml.StartElement{}, fmt.Errorf("%w: elemento vacío", ErrNoEIAC)
	}
	return *start, nil
}

type xmlCodigos struct {
	CodigoInterno string `xml:"CodigoInterno"`
	CodigoDGS     string `xml:"CodigoDGS"`
}

type xmlDetalleProceso struct {
	ClasePoliza      string `xml:"ClasePoliza"`
	ClaseRecibo      string `xml:"ClaseRecibo"`
	ClaseSiniestro   string `xml:"ClaseSiniestro"`
	ClaseLiquidacion string `xml:"ClaseLiquidacion"`
	ClaseMensaje     string `xml:"ClaseMensaje"` // V07.1
}

// tipo devuelve el tipo de mensaje que declara el detalle, o "".
func (d xmlDetalleProceso) tipo() string {
	switch {
	case d.ClasePoliza != "":
		return ports.EIACMensajePoliza
	case d.ClaseRecibo != "":
		return ports.EIACMensajeRecibo
	case d.ClaseSiniestro != "":
		return ports.EIACMensajeSiniestro
	case d.ClaseLiquidacion != "":
		return ports.EIACMensajeLiquidacion
	case d.ClaseMensaje != "":
		return ports.EIACMensajeMensaje
	default:
		return ""
	}
}

type xmlCabecera struct {
	FechaCreacion string              `xml:"FechaCreacion"`
	Emisor        xmlCodigos          `xml:"Emisor"`
	Receptor      xmlCodigos          `xml:"Receptor"`
	Detalles      []xmlDetalleProceso `xml:"DatosProcesos>DetalleProcesos>DetalleProceso"`
	CodigoProceso string              `xml:"DatosProcesos>CodigoProceso"`
	Version       string              `xml:"Version"`
}

func (c xmlCabecera) toHeader() (ports.EIACHeader, error) {
	h := ports.EIACHeader{
		CodigoProceso: strings.TrimSpace(c.CodigoProceso),
		EmisorDGS:     strings.TrimSpace(c.Emisor.CodigoDGS),
		ReceptorDGS:   strings.TrimSpace(c.Receptor.CodigoDGS),
	}

	switch v := strings.TrimSpace(c.Version); v {
	case "6.0":
		h.Version = ports.EIACVersionV06
	case "7.1":
		h.Version = ports.EIACVersionV071
	default:
		return ports.EIACHeader{}, fmt.Errorf("%w: %q", ErrVersionNoSoportada, v)
	}

	fecha, err := ParseFecha(c.FechaCreacion)
	if err != nil {
		return ports.EIACHeader{}, fmt.Errorf("fecha de creación de la cabecera: %w", err)
	}
	h.FechaCreacion = fecha

	h.TipoMensaje = tipoMensaje(c)
	return h, nil
}

// tipoMensaje deduce el tipo de mensaje de los detalles de proceso (MIXTO si
// declaran varios tipos) o, en su defecto, del código de proceso.
func tipoMensaje(c xmlCabecera) string {
	tipo := ""
	for _, d := range c.Detalles {
		t := d.tipo()
		switch {
		case t == "" || t == tipo:
		case tipo == "":
			tipo = t
		default:
			return ports.EIACMensajeMixto
		}
	}
	if tipo != "" {
		return tipo
	}

	cod := strings.TrimSpace(c.CodigoProceso)
	if cod == "" {
		return ""
	}
	switch {
	case cod[0] == '1':
		return ports.EIACMensajePoliza
	case cod[0] == '2', strings.HasPrefix(cod, "72"), strings.HasPrefix(cod, "76"), strings.HasPrefix(cod, "77"):
		return ports.EIACMensajeRecibo
	case cod[0] == '3', cod[0] == '8':
		return ports.EIACMensajeSiniestro
	case cod[0] == '5':
		return ports.EIACMensajeLiquidacion
	case cod[0] == '6':
		return ports.EIACMensajeMensaje // 601, V07.1
	default:
		return ""
	}
}
