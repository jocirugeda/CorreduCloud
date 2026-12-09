package v06

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac"
	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// ErrRecibosNoSoportado indica un fichero que el lector de recibos no
// procesa (otra versión u otro tipo de mensaje).
var ErrRecibosNoSoportado = errors.New("fichero no soportado por el lector EIAC de recibos")

const elementoRecibo = "Recibo"

// LectorRecibos lee ficheros EIAC de recibos en streaming. Como Reader,
// atiende V06 o V07.1 (paquete v071): el objeto <Recibo> de V07.1 es el de
// V06 con campos opcionales nuevos que no se usan.
type LectorRecibos struct {
	version string // "" equivale a V06
}

var _ ports.EIACReader = LectorRecibos{}

// NewLectorRecibos crea un lector EIAC V06 de recibos.
func NewLectorRecibos() LectorRecibos { return LectorRecibos{version: ports.EIACVersionV06} }

// NewLectorRecibosVersion crea un lector de recibos para una versión
// compatible con el esquema V06 (ports.EIACVersionV06 o ports.EIACVersionV071).
func NewLectorRecibosVersion(version string) LectorRecibos { return LectorRecibos{version: version} }

// Version implementa ports.EIACReader.
func (lr LectorRecibos) Version() string {
	if lr.version == "" {
		return ports.EIACVersionV06
	}
	return lr.version
}

// Supports implementa ports.EIACReader.
func (lr LectorRecibos) Supports(h ports.EIACHeader) bool {
	return h.Version == lr.Version() && h.TipoMensaje == ports.EIACMensajeRecibo
}

// Read implementa ports.EIACReader.
func (lr LectorRecibos) Read(ctx context.Context, r io.Reader, emit func(ports.EIACRecord) error) error {
	dec := eiac.NewDecoder(r)
	h, err := eiac.ReadHeader(dec)
	if err != nil {
		return fmt.Errorf("leer cabecera EIAC: %w", err)
	}
	if !lr.Supports(h) {
		return fmt.Errorf("%w: versión %s, mensaje %q", ErrRecibosNoSoportado, h.Version, h.TipoMensaje)
	}

	return eiac.LeerObjetos(ctx, dec, func(start *xml.StartElement, rec *ports.EIACRecord) error {
		if start.Name.Local != elementoRecibo {
			if err := dec.Skip(); err != nil {
				return fmt.Errorf("saltar %s: %w", rec.XPath, err)
			}
			rec.Incidencias = []ports.EIACRecordError{{
				Severidad: ports.SeveridadAviso,
				Codigo:    codObjetoNoSoportado,
				Mensaje:   fmt.Sprintf("objeto <%s> no soportado por el lector de recibos %s: se ignora", start.Name.Local, lr.Version()),
				XPath:     rec.XPath,
			}}
			return nil
		}

		var x xmlRecibo
		objeto, err := eiac.DecodificarObjeto(dec, start, &x)
		if err != nil {
			return fmt.Errorf("decodificar %s: %w", rec.XPath, err)
		}
		rec.Recibo, rec.Incidencias = mapRecibo(&x, eiac.XPath(rec.XPath))
		if rec.Recibo != nil {
			rec.Recibo.Objeto = objeto
		}
		return nil
	}, emit)
}

// Structs del objeto <Recibo> (tipo_recibo). Solo los nodos que usa el dominio.
type xmlRecibo struct {
	DatosPoliza xmlDatosPoliza `xml:"DatosPoliza"`
	DatosRecibo struct {
		IdRecibo        string        `xml:"IdRecibo"`
		SituacionRecibo string        `xml:"SituacionRecibo"`
		ClaseRecibo     string        `xml:"ClaseRecibo"`
		Fechas          xmlFechas     `xml:"Fechas"`
		Importes        *xmlImportes  `xml:"DatosImportes>Importes"`
		Comisiones      []xmlComision `xml:"DatosComisiones>Comision"`
	} `xml:"DatosRecibo"`
}

type xmlComision struct {
	ClaseComision   string `xml:"ClaseComision"`
	ComisionBruta   string `xml:"ComisionBruta"`
	ComisionLiquida string `xml:"ComisionLiquida"`
}

// mapRecibo traduce un <Recibo>. Devuelve nil si alguna incidencia es un ERROR.
func mapRecibo(x *xmlRecibo, base eiac.XPath) (*domain.Recibo, []ports.EIACRecordError) {
	m := &mapper{base: base}
	datos := base.Hijo("DatosRecibo")
	d := x.DatosRecibo

	r := domain.Recibo{
		CompaniaDGS:  strings.TrimSpace(x.DatosPoliza.CodigoEntidad.CodigoDGS),
		NumeroPoliza: strings.TrimSpace(x.DatosPoliza.IdPoliza),
		Certificado:  strings.TrimSpace(x.DatosPoliza.IdAplicacion),
		NumeroRecibo: strings.TrimSpace(d.IdRecibo),
	}

	situacion := strings.TrimSpace(d.SituacionRecibo)
	estado, ok := situacionRecibo[situacion]
	if !ok {
		m.add(ports.SeveridadError, codSituacionReciboDesconoc, datos.Hijo("SituacionRecibo"),
			"situación de recibo %q desconocida", situacion)
	}
	r.Estado = estado
	r.Retenido = situacion == situacionRetenido

	tipo, ok := claseRecibo[strings.TrimSpace(d.ClaseRecibo)]
	if !ok {
		m.add(ports.SeveridadError, codClaseReciboDesconocida, datos.Hijo("ClaseRecibo"),
			"clase de recibo %q desconocida", d.ClaseRecibo)
	}
	r.Tipo = tipo

	fechas := datos.Hijo("Fechas")
	if efecto, _ := m.fecha(d.Fechas.FechaEfectoActual, fechas.Hijo("FechaEfectoActual"), true); efecto != nil {
		r.FechaEfecto = *efecto
	}
	if venc, _ := m.fecha(d.Fechas.FechaVencimiento, fechas.Hijo("FechaVencimiento"), false); venc != nil && !venc.Equal(eiac.FechaIndefinida) {
		r.FechaVencimiento = venc
	}
	if situacion == situacionLiquidado {
		// La fecha de la situación LI es la de la liquidación con la compañía.
		r.Liquidado = true
		r.FechaLiquidacion, _ = m.fecha(d.Fechas.FechaSituacion, fechas.Hijo("FechaSituacion"), false)
	}

	m.importes(&r, d.Importes, datos.Hijo("DatosImportes", "Importes"))
	r.Comision = m.comision(d.Comisiones, datos.Hijo("DatosComisiones"))

	if err := r.Validate(); err != nil && !m.hasErrors() {
		m.add(ports.SeveridadError, codReciboInvalido, datos, "%v", err)
	}
	if m.hasErrors() {
		return nil, m.incidencias
	}
	return &r, m.incidencias
}

// importes fija la prima total (obligatoria), la neta y los impuestos, que
// son los cargos sobre la prima neta (prima total − prima neta).
func (m *mapper) importes(r *domain.Recibo, imp *xmlImportes, path eiac.XPath) {
	if imp == nil {
		m.add(ports.SeveridadError, codImporteInvalido, path, "el recibo no informa la prima total")
		return
	}
	total, err := domain.ParseImporte(imp.PrimaTotal)
	if err != nil {
		m.add(ports.SeveridadError, codImporteInvalido, path.Hijo("PrimaTotal"), "%v", err)
		return
	}
	r.PrimaTotal = total

	if strings.TrimSpace(imp.PrimaNeta) == "" {
		return
	}
	neta, err := domain.ParseImporte(imp.PrimaNeta)
	if err != nil {
		m.add(ports.SeveridadAviso, codImporteInvalido, path.Hijo("PrimaNeta"), "%v", err)
		return
	}
	cargos := total - neta
	r.PrimaNeta, r.Impuestos = &neta, &cargos
}

// comision suma las comisiones del recibo: la bruta de cada una o, si no
// viene, la líquida. Sin ninguna legible, el recibo queda sin comisión.
func (m *mapper) comision(comisiones []xmlComision, path eiac.XPath) *domain.Importe {
	var suma domain.Importe
	hay := false
	for i, c := range comisiones {
		valor := strings.TrimSpace(c.ComisionBruta)
		if valor == "" {
			valor = strings.TrimSpace(c.ComisionLiquida)
		}
		if valor == "" {
			continue
		}
		v, err := domain.ParseImporte(valor)
		if err != nil {
			m.add(ports.SeveridadAviso, codImporteInvalido, path.Indice("Comision", i+1), "%v", err)
			continue
		}
		suma += v
		hay = true
	}
	if !hay {
		return nil
	}
	return &suma
}
