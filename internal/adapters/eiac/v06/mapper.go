package v06

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac"
	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// mapper convierte un <Poliza> V06 en entidades de dominio y acumula las
// incidencias con su XPath, sin abortar en la primera.
type mapper struct {
	base        eiac.XPath
	incidencias []ports.EIACRecordError
}

func (m *mapper) add(sev, codigo string, path eiac.XPath, format string, args ...any) {
	m.incidencias = append(m.incidencias, ports.EIACRecordError{
		Severidad: sev,
		Codigo:    codigo,
		Mensaje:   fmt.Sprintf(format, args...),
		XPath:     path.String(),
	})
}

func (m *mapper) hasErrors() bool {
	return slices.ContainsFunc(m.incidencias, func(e ports.EIACRecordError) bool {
		return e.Severidad == ports.SeveridadError
	})
}

// mapPoliza devuelve la póliza mapeada, o nil si alguna incidencia es un
// ERROR o la póliza debe omitirse. El error solo se devuelve ante fallos
// internos, no por datos incorrectos del fichero.
func mapPoliza(x *xmlPoliza, base eiac.XPath) (*ports.EIACPoliza, []ports.EIACRecordError, error) {
	m := &mapper{base: base}
	res, err := m.poliza(x)
	if err != nil {
		return nil, nil, err
	}
	if m.hasErrors() {
		res = nil
	}
	return res, m.incidencias, nil
}

func (m *mapper) poliza(x *xmlPoliza) (*ports.EIACPoliza, error) {
	num := strings.TrimSpace(x.DatosPoliza.IdPoliza)

	situacion := strings.TrimSpace(x.SituacionPoliza)
	estado, ok := situacionPoliza[situacion]
	if situacion == situacionPR {
		if !prorrogada(x.Fechas) {
			m.add(ports.SeveridadAviso, codPolizaPropuesta, m.base.Hijo("SituacionPoliza"),
				"póliza %s en propuesta (PR anterior a la fecha de efecto): se omite hasta que entre en vigor", num)
			return nil, nil
		}
		m.add(ports.SeveridadAviso, codPolizaProrrogada, m.base.Hijo("SituacionPoliza"),
			"póliza %s con situación PR posterior a la fecha de efecto: se trata como prorrogada (VIGENTE)", num)
		estado, ok = domain.PolizaVigente, true
	}
	if !ok {
		m.add(ports.SeveridadError, codSituacionDesconoc, m.base.Hijo("SituacionPoliza"),
			"situación de póliza %q desconocida", situacion)
	}

	tipoMov, ok := clasePoliza[strings.TrimSpace(x.ClasePoliza)]
	if !ok {
		m.add(ports.SeveridadError, codClaseDesconocida, m.base.Hijo("ClasePoliza"),
			"clase de póliza %q desconocida", x.ClasePoliza)
	}

	fechas := m.base.Hijo("Fechas")
	// FechaEfecto es el efecto del periodo en curso; FechaEfectoInicial se
	// guarda aparte (ver efectoInicial).
	efecto, _ := m.fecha(x.Fechas.FechaEfectoActual, fechas.Hijo("FechaEfectoActual"), true)
	vencimiento, _ := m.fecha(x.Fechas.FechaVencimiento, fechas.Hijo("FechaVencimiento"), true)
	if vencimiento != nil && vencimiento.Equal(eiac.FechaIndefinida) {
		vencimiento = nil // póliza vitalicia
	}

	p := domain.Poliza{
		CompaniaDGS:       strings.TrimSpace(x.DatosPoliza.CodigoEntidad.CodigoDGS),
		RamoCodigo:        strings.TrimSpace(x.DatosPoliza.DatosRamo.RamoDGS),
		NumeroPoliza:      num,
		Certificado:       strings.TrimSpace(x.DatosPoliza.IdAplicacion),
		Estado:            estado,
		FechaVencimiento:  vencimiento,
		FormaPago:         m.formaPago(x.FraccionPago),
		PrimaTotal:        m.prima(x.Importes),
		Producto:          producto(x.DatosPoliza.DatosRamo),
		DescripcionRiesgo: descripcionRiesgo(x.Riesgos),
	}
	if efecto != nil {
		p.FechaEfecto = *efecto
		p.FechaEfectoInicial = m.efectoInicial(x.Fechas, fechas, *efecto)
		p.FechaPrimerVencimiento = m.primerVencimiento(x.Fechas, fechas, p.FechaEfectoInicial)
	}

	if err := p.Validate(); err != nil && !m.hasErrors() {
		m.add(ports.SeveridadError, codPolizaInvalida, m.base.Hijo("DatosPoliza"), "%v", err)
	}

	mov := domain.MovimientoPoliza{Tipo: tipoMov, Fecha: m.fechaMovimiento(x, tipoMov, p.FechaEfecto)}
	origen, err := json.Marshal(x)
	if err != nil {
		return nil, fmt.Errorf("serializar datos de origen de la póliza %s: %w", num, err)
	}
	mov.DatosOrigen = origen

	return &ports.EIACPoliza{
		Poliza:         p,
		Intervinientes: m.intervinientes(x),
		Movimiento:     mov,
	}, nil
}

// efectoInicial devuelve FechaEfectoInicial (primer efecto del contrato, del
// que depende la nueva producción). Si falta, no se lee o es posterior al
// efecto actual, avisa y usa el efecto actual: la póliza no se pierde por un
// dato secundario, pero contará como nueva producción hasta que se corrija.
func (m *mapper) efectoInicial(f xmlFechas, fechas eiac.XPath, efecto time.Time) time.Time {
	path := fechas.Hijo("FechaEfectoInicial")
	inicial, ok := m.fecha(f.FechaEfectoInicial, path, false)
	switch {
	case !ok:
		// m.fecha ya ha registrado el aviso de fecha inválida.
	case inicial == nil:
		m.add(ports.SeveridadAviso, codEfectoInicial, path,
			"sin fecha de efecto inicial: se usa la de efecto actual %s", efecto.Format(time.DateOnly))
	case inicial.After(efecto):
		m.add(ports.SeveridadAviso, codEfectoInicial, path,
			"efecto inicial %s posterior al efecto actual %s: se usa el efecto actual",
			inicial.Format(time.DateOnly), efecto.Format(time.DateOnly))
	default:
		return *inicial
	}
	return efecto
}

// primerVencimiento devuelve FechaPrimerVencimiento, que solo se informa
// cuando el primer periodo no dura un año. Si no es posterior al efecto
// inicial se avisa y se ignora (la primera renovación se calcula a un año).
func (m *mapper) primerVencimiento(f xmlFechas, fechas eiac.XPath, inicial time.Time) *time.Time {
	path := fechas.Hijo("FechaPrimerVencimiento")
	vto, ok := m.fecha(f.FechaPrimerVencimiento, path, false)
	if !ok || vto == nil {
		return nil
	}
	if !vto.After(inicial) {
		m.add(ports.SeveridadAviso, codPrimerVencimiento, path,
			"primer vencimiento %s no posterior al efecto inicial %s: se ignora",
			vto.Format(time.DateOnly), inicial.Format(time.DateOnly))
		return nil
	}
	return vto
}

// prorrogada indica si una póliza con situación PR la recibió en o después de
// su fecha de efecto (prórroga) y no antes (propuesta). Sin fechas legibles se
// aplica el significado EIAC: propuesta.
func prorrogada(f xmlFechas) bool {
	situacion, err := eiac.ParseFecha(f.FechaSituacion)
	if err != nil {
		return false
	}
	efecto, err := eiac.ParseFecha(f.FechaEfectoActual)
	if err != nil {
		return false
	}
	return !situacion.Before(efecto)
}

func (m *mapper) fecha(s string, path eiac.XPath, obligatoria bool) (*time.Time, bool) {
	if strings.TrimSpace(s) == "" && !obligatoria {
		return nil, true
	}

	t, err := eiac.ParseFecha(s)
	if err != nil {
		sev := ports.SeveridadAviso
		if obligatoria {
			sev = ports.SeveridadError
		}
		m.add(sev, codFechaInvalida, path, "%v", err)
		return nil, false
	}
	return &t, true
}

func (m *mapper) formaPago(clave string) domain.FormaPago {
	clave = strings.TrimSpace(clave)
	fp, ok := fraccionPago[clave]
	if !ok {
		m.add(ports.SeveridadAviso, codFraccionDesconocida, m.base.Hijo("FraccionPago"),
			"fracción de pago %q sin equivalente: forma de pago sin informar", clave)
	}
	return fp
}

func (m *mapper) prima(imp *xmlImportes) *domain.Importe {
	if imp == nil {
		return nil
	}

	v, err := domain.ParseImporte(imp.PrimaTotal)
	if err != nil {
		m.add(ports.SeveridadAviso, codImporteInvalido,
			m.base.Hijo("DatosImportes", "Importes", "PrimaTotal"), "%v", err)
		return nil
	}
	return &v
}

func (m *mapper) fechaMovimiento(x *xmlPoliza, tipo domain.TipoMovimiento, efecto time.Time) time.Time {
	if tipo != domain.MovAnulacion {
		return efecto
	}

	if x.DatosAnulacion != nil {
		path := m.base.Hijo("DatosAnulacion", "FechaAnulacion")
		if t, ok := m.fecha(x.DatosAnulacion.FechaAnulacion, path, false); ok && t != nil {
			return *t
		}
	}
	if t, ok := m.fecha(x.Fechas.FechaSituacion, m.base.Hijo("Fechas", "FechaSituacion"), false); ok && t != nil {
		return *t
	}
	return efecto
}

func producto(r xmlRamo) string {
	if d := strings.TrimSpace(r.DescripcionModalidad); d != "" {
		return d
	}
	return strings.TrimSpace(r.DescripcionRamo)
}

func descripcionRiesgo(riesgos []xmlRiesgo) string {
	var partes []string
	for _, r := range riesgos {
		if d := strings.TrimSpace(r.DescripcionRiesgo); d != "" && !slices.Contains(partes, d) {
			partes = append(partes, d)
		}
	}
	return strings.Join(partes, "; ")
}

// intervinientes reúne tomador, asegurados, conductores y beneficiarios,
// sin repetir el mismo cliente con el mismo rol.
func (m *mapper) intervinientes(x *xmlPoliza) []domain.Interviniente {
	var res []domain.Interviniente
	add := func(rol domain.Rol, c *domain.Cliente) {
		if c == nil {
			return
		}
		dup := slices.ContainsFunc(res, func(i domain.Interviniente) bool {
			return i.Rol == rol && i.Cliente.Documento == c.Documento
		})
		if dup {
			return
		}
		cli := *c
		if rol == domain.RolTomador {
			cli.Contactos = domain.MarcarPrincipales(cli.Contactos)
		}
		res = append(res, domain.Interviniente{Rol: rol, Cliente: cli})
	}

	add(domain.RolTomador, m.persona(x.Tomador, m.base.Hijo("Tomador"), true))
	if x.Asegurado != nil {
		add(domain.RolAsegurado, m.persona(*x.Asegurado, m.base.Hijo("Asegurado"), false))
	}

	for i, r := range x.Riesgos {
		path := m.base.Hijo("DatosRiesgos").Indice("Riesgo", i+1)

		asegurados := []struct {
			nodo    string
			persona *xmlPersonaFisica
		}{
			{"RiesgoVida", r.AseguradoVida},
			{"RiesgoSalud", r.AseguradoSalud},
			{"RiesgoAccidentes", r.AseguradoAccid},
		}
		for _, a := range asegurados {
			if a.persona != nil {
				add(domain.RolAsegurado, m.fisica(*a.persona, path.Hijo(a.nodo, "Persona"), false))
			}
		}
		for j, c := range r.Conductores {
			cp := path.Hijo("RiesgoAutos", "Conductores").Indice("Conductor", j+1).Hijo("DatosConductor")
			add(domain.RolConductor, m.fisica(c.DatosConductor, cp, false))
		}
		for j, b := range r.Beneficiarios {
			if b.Persona != nil {
				bp := path.Hijo("Beneficiarios").Indice("Beneficiario", j+1).Hijo("Persona")
				add(domain.RolBeneficiario, m.persona(*b.Persona, bp, false))
			}
		}
	}

	return res
}

// persona mapea tipo_persona. Con obligatoria (tomador), cualquier problema de
// identificación es un ERROR; en el resto de figuras es un AVISO y la persona
// se omite.
func (m *mapper) persona(p xmlPersona, path eiac.XPath, obligatoria bool) *domain.Cliente {
	switch {
	case p.Fisica != nil:
		return m.fisica(*p.Fisica, path.Hijo("PersonaFisica"), obligatoria)
	case p.Juridica != nil:
		return m.juridica(*p.Juridica, path.Hijo("PersonaJuridica"), obligatoria)
	default:
		m.add(severidad(obligatoria), codPersonaVacia, path, "sin PersonaFisica ni PersonaJuridica")
		return nil
	}
}

func (m *mapper) fisica(f xmlPersonaFisica, path eiac.XPath, obligatoria bool) *domain.Cliente {
	doc, ok := m.documento(f.TipoIdentificacion, f.IdPersona, path, obligatoria)
	if !ok {
		return nil
	}

	c := &domain.Cliente{
		Documento:   doc,
		TipoPersona: domain.PersonaFisica,
		Nombre:      strings.TrimSpace(f.Nombre),
		Apellido1:   strings.TrimSpace(f.Apellido1),
		Apellido2:   strings.TrimSpace(f.Apellido2),
		Contactos:   contactos(f.Domicilio, f.Contacto),
	}
	c.FechaNacimiento, _ = m.fecha(f.FechaNacimiento, path.Hijo("FechaNacimiento"), false)
	return c
}

func (m *mapper) juridica(j xmlPersonaJuridica, path eiac.XPath, obligatoria bool) *domain.Cliente {
	doc, ok := m.documento(j.TipoIdentificacion, j.IdPersona, path, obligatoria)
	if !ok {
		return nil
	}

	return &domain.Cliente{
		Documento:   doc,
		TipoPersona: domain.PersonaJuridica,
		Nombre:      strings.TrimSpace(j.RazonSocial),
		Contactos:   contactos(j.Domicilio, j.Contacto),
	}
}

func (m *mapper) documento(tipo, id string, path eiac.XPath, obligatoria bool) (domain.TaxID, bool) {
	sev := severidad(obligatoria)

	var (
		doc domain.TaxID
		err error
	)
	switch strings.TrimSpace(tipo) {
	case idNIF, idCIF, idExtranjero:
		doc, err = domain.NormalizeTaxID(id)
	case idPasaporte:
		doc, err = domain.NormalizeOtherID(domain.DocPAS, id)
	case idOtro:
		doc, err = domain.NormalizeOtherID(domain.DocOtros, id)
	case idNoIdentifica:
		m.add(sev, codSinIdentificar, path.Hijo("TipoIdentificacion"),
			"persona sin documento identificativo: no se puede unificar")
		return domain.TaxID{}, false
	default:
		m.add(sev, codTipoIdentificacion, path.Hijo("TipoIdentificacion"),
			"tipo de identificación %q desconocido", tipo)
		return domain.TaxID{}, false
	}

	if err != nil {
		m.add(sev, codDocumentoInvalido, path.Hijo("IdPersona"), "%v", err)
		return domain.TaxID{}, false
	}
	return doc, true
}

func severidad(obligatoria bool) string {
	if obligatoria {
		return ports.SeveridadError
	}
	return ports.SeveridadAviso
}

func contactos(dom *xmlDomicilio, c *xmlContacto) []domain.Contacto {
	var res []domain.Contacto
	add := func(tipo domain.TipoContacto, valor string) {
		valor = strings.TrimSpace(valor)
		if valor == "" {
			return
		}
		ct := domain.Contacto{Tipo: tipo, Valor: valor}
		if !slices.Contains(res, ct) {
			res = append(res, ct)
		}
	}

	if dom != nil {
		add(domain.ContactoDireccion, direccion(*dom))
	}
	if c != nil {
		for _, t := range c.Telefonos {
			tipo := domain.ContactoTelefono
			if strings.TrimSpace(t.Clase) == claseTelefonoMovil {
				tipo = domain.ContactoMovil
			}
			add(tipo, t.Numero)
		}
		for _, e := range c.Emails {
			add(domain.ContactoEmail, strings.ToLower(strings.TrimSpace(e.Direccion)))
		}
	}
	return res
}

// direccion compone una línea postal: "Calle Principal Número 1, 05001 Ávila (5) ESP".
func direccion(d xmlDomicilio) string {
	via := strings.Join(strings.Fields(strings.Join([]string{d.ClaseVia, d.NombreVia, d.OtrosDatosVia}, " ")), " ")
	localidad := strings.Join(strings.Fields(d.CodigoPostal+" "+d.Poblacion), " ")
	if p := strings.TrimSpace(d.Provincia); p != "" {
		localidad += " (" + p + ")"
	}
	if p := strings.TrimSpace(d.Pais); p != "" {
		localidad += " " + p
	}

	if via == "" {
		return strings.TrimSpace(localidad)
	}
	return via + ", " + strings.TrimSpace(localidad)
}
