package v06

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac"
	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// ErrSiniestrosNoSoportado indica un fichero que el lector de siniestros no
// procesa (otra versión u otro tipo de mensaje).
var ErrSiniestrosNoSoportado = errors.New("fichero no soportado por el lector EIAC de siniestros")

const elementoSiniestro = "Siniestro"

// LectorSiniestros lee ficheros EIAC de siniestros (declaraciones,
// movimientos y pagos) en streaming. Como Reader, atiende V06 o V07.1
// (paquete v071), cuyo <Siniestro> añade campos que no se usan.
type LectorSiniestros struct {
	version string // "" equivale a V06
}

var _ ports.EIACReader = LectorSiniestros{}

// NewLectorSiniestros crea un lector EIAC V06 de siniestros.
func NewLectorSiniestros() LectorSiniestros {
	return LectorSiniestros{version: ports.EIACVersionV06}
}

// NewLectorSiniestrosVersion crea un lector de siniestros para una versión
// compatible con el esquema V06 (ports.EIACVersionV06 o ports.EIACVersionV071).
func NewLectorSiniestrosVersion(version string) LectorSiniestros {
	return LectorSiniestros{version: version}
}

// Version implementa ports.EIACReader.
func (ls LectorSiniestros) Version() string {
	if ls.version == "" {
		return ports.EIACVersionV06
	}
	return ls.version
}

// Supports implementa ports.EIACReader.
func (ls LectorSiniestros) Supports(h ports.EIACHeader) bool {
	return h.Version == ls.Version() && h.TipoMensaje == ports.EIACMensajeSiniestro
}

// Read implementa ports.EIACReader.
func (ls LectorSiniestros) Read(ctx context.Context, r io.Reader, emit func(ports.EIACRecord) error) error {
	dec := eiac.NewDecoder(r)
	h, err := eiac.ReadHeader(dec)
	if err != nil {
		return fmt.Errorf("leer cabecera EIAC: %w", err)
	}
	if !ls.Supports(h) {
		return fmt.Errorf("%w: versión %s, mensaje %q", ErrSiniestrosNoSoportado, h.Version, h.TipoMensaje)
	}

	return eiac.LeerObjetos(ctx, dec, func(start *xml.StartElement, rec *ports.EIACRecord) error {
		if start.Name.Local != elementoSiniestro {
			if err := dec.Skip(); err != nil {
				return fmt.Errorf("saltar %s: %w", rec.XPath, err)
			}
			rec.Incidencias = []ports.EIACRecordError{{
				Severidad: ports.SeveridadAviso,
				Codigo:    codObjetoNoSoportado,
				Mensaje:   fmt.Sprintf("objeto <%s> no soportado por el lector de siniestros %s: se ignora", start.Name.Local, ls.Version()),
				XPath:     rec.XPath,
			}}
			return nil
		}

		var x xmlSiniestro
		objeto, err := eiac.DecodificarObjeto(dec, start, &x)
		if err != nil {
			return fmt.Errorf("decodificar %s: %w", rec.XPath, err)
		}
		rec.Siniestro, rec.Incidencias = mapSiniestro(&x, eiac.XPath(rec.XPath))
		if rec.Siniestro != nil {
			rec.Siniestro.Objeto = objeto
		}
		return nil
	}, emit)
}

// Structs del objeto <Siniestro> (tipo_siniestro). Solo los nodos que usa el dominio.
type xmlSiniestro struct {
	DatosPoliza    xmlDatosPoliza `xml:"DatosPoliza"`
	DatosSiniestro struct {
		IDSiniestroEntidad string                  `xml:"IdSiniestroEntidad"`
		FechaDeclaracion   string                  `xml:"FechaDeclaracion"`
		FechaOcurrencia    string                  `xml:"FechaOcurrencia"`
		Situaciones        []xmlSituacionSiniestro `xml:"SituacionesSiniestro>Situacion"`
		Descripcion        string                  `xml:"DescripcionSiniestro"`
		ImporteReserva     string                  `xml:"ImporteReserva"`
		TotalPagos         string                  `xml:"TotalPagos"`
		Pagos              []struct {
			ImportePago string `xml:"ImportePago"`
		} `xml:"PagosSiniestro>PagoSiniestro"`
		Expedientes []struct {
			ImporteReserva string `xml:"ImporteReserva"`
			TotalPagos     string `xml:"TotalPagos"`
		} `xml:"Expedientes>Expediente"`
	} `xml:"DatosSiniestro"`
}

type xmlSituacionSiniestro struct {
	SituacionSiniestro string `xml:"SituacionSiniestro"`
	FechaSituacion     string `xml:"FechaSituacion"`
}

// mapSiniestro traduce un <Siniestro>. Devuelve nil si alguna incidencia es
// un ERROR.
func mapSiniestro(x *xmlSiniestro, base eiac.XPath) (*domain.Siniestro, []ports.EIACRecordError) {
	m := &mapper{base: base}
	datos := base.Hijo("DatosSiniestro")
	d := x.DatosSiniestro

	s := domain.Siniestro{
		CompaniaDGS:     strings.TrimSpace(x.DatosPoliza.CodigoEntidad.CodigoDGS),
		NumeroPoliza:    strings.TrimSpace(x.DatosPoliza.IdPoliza),
		Certificado:     strings.TrimSpace(x.DatosPoliza.IdAplicacion),
		NumeroSiniestro: strings.TrimSpace(d.IDSiniestroEntidad),
		Descripcion:     strings.TrimSpace(d.Descripcion),
	}
	if ocurrencia, _ := m.fecha(d.FechaOcurrencia, datos.Hijo("FechaOcurrencia"), true); ocurrencia != nil {
		s.FechaOcurrencia = *ocurrencia
	}
	s.FechaApertura, _ = m.fecha(d.FechaDeclaracion, datos.Hijo("FechaDeclaracion"), false)

	m.situacion(&s, d.Situaciones, datos.Hijo("SituacionesSiniestro"))

	s.ImporteReserva = m.importeSiniestro(d.ImporteReserva, datos.Hijo("ImporteReserva"))
	if s.ImporteReserva == nil {
		s.ImporteReserva = m.sumaImportes(datos.Hijo("Expedientes"), "Expediente", len(d.Expedientes),
			func(i int) string { return d.Expedientes[i].ImporteReserva }, "ImporteReserva")
	}
	s.ImportePagado = m.importeSiniestro(d.TotalPagos, datos.Hijo("TotalPagos"))
	if s.ImportePagado == nil {
		s.ImportePagado = m.sumaImportes(datos.Hijo("PagosSiniestro"), "PagoSiniestro", len(d.Pagos),
			func(i int) string { return d.Pagos[i].ImportePago }, "ImportePago")
	}
	if s.ImportePagado == nil {
		s.ImportePagado = m.sumaImportes(datos.Hijo("Expedientes"), "Expediente", len(d.Expedientes),
			func(i int) string { return d.Expedientes[i].TotalPagos }, "TotalPagos")
	}

	if err := s.Validate(); err != nil && !m.hasErrors() {
		m.add(ports.SeveridadError, codSiniestroInvalido, datos, "%v", err)
	}
	if m.hasErrors() {
		return nil, m.incidencias
	}
	return &s, m.incidencias
}

// situacion fija el estado según la situación más reciente (la de mayor
// FechaSituacion; a igualdad, la última de la lista). Un siniestro cerrado o
// rechazado toma como fecha de cierre la de esa situación.
func (m *mapper) situacion(s *domain.Siniestro, situaciones []xmlSituacionSiniestro, path eiac.XPath) {
	actual, indice := -1, 0
	var fechaActual time.Time
	for i, sit := range situaciones {
		f, err := eiac.ParseFecha(sit.FechaSituacion)
		if err != nil {
			m.add(ports.SeveridadAviso, codFechaInvalida, path.Indice("Situacion", i+1).Hijo("FechaSituacion"), "%v", err)
			continue
		}
		if actual < 0 || !f.Before(fechaActual) {
			actual, indice, fechaActual = i, i+1, f
		}
	}
	if actual < 0 {
		m.add(ports.SeveridadError, codSituacionSiniestroDesc, path, "el siniestro no tiene ninguna situación con fecha legible")
		return
	}

	clave := strings.TrimSpace(situaciones[actual].SituacionSiniestro)
	estado, ok := situacionSiniestro[clave]
	if !ok {
		m.add(ports.SeveridadError, codSituacionSiniestroDesc, path.Indice("Situacion", indice).Hijo("SituacionSiniestro"),
			"situación de siniestro %q desconocida", clave)
		return
	}
	s.Estado = estado
	if estado == domain.SiniestroCerrado || estado == domain.SiniestroRechazado {
		cierre := fechaActual
		s.FechaCierre = &cierre
	}
}

func (m *mapper) importeSiniestro(valor string, path eiac.XPath) *domain.Importe {
	if strings.TrimSpace(valor) == "" {
		return nil
	}
	v, err := domain.ParseImporte(valor)
	if err != nil {
		m.add(ports.SeveridadAviso, codImporteInvalido, path, "%v", err)
		return nil
	}
	return &v
}

// sumaImportes suma un importe de una lista (pagos o expedientes); nil si
// ninguno está informado.
func (m *mapper) sumaImportes(path eiac.XPath, elemento string, n int, valor func(int) string, campo string) *domain.Importe {
	var suma domain.Importe
	hay := false
	for i := range n {
		if v := m.importeSiniestro(valor(i), path.Indice(elemento, i+1).Hijo(campo)); v != nil {
			suma += *v
			hay = true
		}
	}
	if !hay {
		return nil
	}
	return &suma
}
