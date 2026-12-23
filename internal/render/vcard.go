package render

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// Agenda de contactos (F6): cada persona es una tarjeta vCard 3.0 de la
// libreta CardDAV de Nextcloud.
const (
	// PrefijoUID marca las tarjetas de CorreduCloud: la sincronización solo
	// sustituye o borra tarjetas con este prefijo.
	PrefijoUID = "correducloud-"
	// PropiedadHuella guarda en la tarjeta la huella de su contenido, para
	// saber sin descargarla entera si ha cambiado.
	PropiedadHuella = "X-CORREDUCLOUD-SHA"
	// CategoriaAgenda es el grupo con todas las tarjetas de CorreduCloud.
	CategoriaAgenda = "CorreduCloud"
)

// Tarjeta es la vCard de una persona de la agenda.
type Tarjeta struct {
	UID    string
	Nombre string // FN, para los logs
	VCard  string // con CRLF y líneas plegadas
	Huella string // valor de X-CORREDUCLOUD-SHA
}

// UIDTarjeta es el UID de la tarjeta de un cliente.
func UIDTarjeta(id uuid.UUID) string { return PrefijoUID + id.String() }

// GrupoTomador es el grupo (CATEGORIES) de un tomador: él, que es el contacto
// principal, y todas las personas de sus pólizas.
func GrupoTomador(c ports.ClienteVault) string {
	// Sin comas: algunos clientes CardDAV parten las categorías por la coma
	// aunque vaya escapada.
	return strings.ReplaceAll("Tomador "+c.Documento+" - "+NombreVisible(c), ",", "")
}

// participante es una persona en una póliza, con sus roles en ella.
type participante struct {
	persona int
	roles   []string
}

// TarjetasAgenda genera las tarjetas de la agenda: una por persona, en el
// orden recibido.
//
// Cada tarjeta lleva todos los datos de contacto de la persona (los
// principales, los que constan cuando es tomadora, marcados como
// preferidos), un grupo por cada tomador de sus pólizas (el suyo propio si es
// tomadora) y las personas con las que comparte pólizas.
func TarjetasAgenda(personas []ports.PersonaAgenda) []Tarjeta {
	// Participantes de cada póliza, con sus roles.
	polizas := map[uuid.UUID][]participante{}
	for i, p := range personas {
		for _, iv := range p.Intervenciones {
			ps := polizas[iv.PolizaID]
			j := slices.IndexFunc(ps, func(x participante) bool { return x.persona == i })
			if j < 0 {
				ps = append(ps, participante{persona: i})
				j = len(ps) - 1
			}
			if !slices.Contains(ps[j].roles, iv.Rol) {
				ps[j].roles = append(ps[j].roles, iv.Rol)
			}
			polizas[iv.PolizaID] = ps
		}
	}

	out := make([]Tarjeta, len(personas))
	for i, p := range personas {
		grupos := []string{}
		relacionados := map[int][]string{} // persona → roles en las pólizas compartidas
		vistas := map[uuid.UUID]bool{}
		for _, iv := range p.Intervenciones {
			if vistas[iv.PolizaID] {
				continue
			}
			vistas[iv.PolizaID] = true
			for _, x := range polizas[iv.PolizaID] {
				if slices.Contains(x.roles, string(domain.RolTomador)) {
					if g := GrupoTomador(personas[x.persona].Cliente); !slices.Contains(grupos, g) {
						grupos = append(grupos, g)
					}
				}
				if x.persona == i {
					continue
				}
				for _, rol := range x.roles {
					if !slices.Contains(relacionados[x.persona], rol) {
						relacionados[x.persona] = append(relacionados[x.persona], rol)
					}
				}
			}
		}
		slices.Sort(grupos)
		out[i] = tarjeta(p, grupos, relacionadosOrdenados(personas, relacionados))
	}
	return out
}

type relacionadoAgenda struct {
	cliente ports.ClienteVault
	roles   []string
}

// relacionadosOrdenados: primero los tomadores (contacto principal), luego
// por nombre y documento.
func relacionadosOrdenados(personas []ports.PersonaAgenda, rel map[int][]string) []relacionadoAgenda {
	out := make([]relacionadoAgenda, 0, len(rel))
	for i, roles := range rel {
		roles = slices.Clone(roles)
		slices.SortFunc(roles, func(a, b string) int { return rangoRol(a) - rangoRol(b) })
		out = append(out, relacionadoAgenda{cliente: personas[i].Cliente, roles: roles})
	}
	slices.SortFunc(out, func(a, b relacionadoAgenda) int {
		return cmp.Or(
			cmp.Compare(rangoRol(a.roles[0]), rangoRol(b.roles[0])),
			strings.Compare(NombreCliente(a.cliente), NombreCliente(b.cliente)),
		)
	})
	return out
}

func tarjeta(p ports.PersonaAgenda, grupos []string, relacionados []relacionadoAgenda) Tarjeta {
	c := p.Cliente
	var v vcard
	v.linea("BEGIN", "", "VCARD")
	v.linea("VERSION", "", "3.0")
	v.linea("PRODID", "", "-//CorreduCloud//Agenda F6//ES")
	v.linea("UID", "", UIDTarjeta(c.ID))
	fn := cmp.Or(NombreVisible(c), strings.TrimSpace(c.TipoDocumento+" "+c.Documento)) // FN es obligatorio
	v.linea("FN", "", escaparValor(fn))
	if c.TipoPersona == "J" {
		v.linea("N", "", escaparValor(c.Nombre)+";;;;")
		v.linea("ORG", "", escaparValor(c.Nombre))
		v.linea("X-ABSHOWAS", "", "COMPANY")
	} else {
		apellidos := strings.TrimSpace(c.Apellido1 + " " + c.Apellido2)
		v.linea("N", "", escaparValor(apellidos)+";"+escaparValor(c.Nombre)+";;;")
		if c.FechaNacimiento != nil {
			v.linea("BDAY", "", c.FechaNacimiento.Format("2006-01-02"))
		}
	}

	roles := rolesPersona(p)
	if len(roles) > 0 {
		partes := make([]string, len(roles))
		for i, r := range roles {
			partes[i] = titulo(r)
		}
		v.linea("ROLE", "", escaparValor(strings.Join(partes, ", ")))
	}

	for _, ct := range p.Contactos {
		var tipo string
		switch domain.TipoContacto(ct.Tipo) {
		case domain.ContactoMovil:
			tipo = "CELL,VOICE"
		case domain.ContactoTelefono:
			tipo = "VOICE"
		case domain.ContactoEmail:
			tipo = "INTERNET"
		case domain.ContactoDireccion:
			tipo = "HOME"
		default:
			continue
		}
		if ct.Principal {
			tipo += ",pref"
		}
		switch domain.TipoContacto(ct.Tipo) {
		case domain.ContactoEmail:
			v.linea("EMAIL", "TYPE="+tipo, escaparValor(ct.Valor))
		case domain.ContactoDireccion:
			// El domicilio se guarda como texto: va entero en la calle.
			v.linea("ADR", "TYPE="+tipo, ";;"+escaparValor(ct.Valor)+";;;;")
		default:
			v.linea("TEL", "TYPE="+tipo, escaparValor(ct.Valor))
		}
	}

	cats := []string{escaparValor(CategoriaAgenda)}
	for _, g := range grupos {
		cats = append(cats, escaparValor(g))
	}
	v.linea("CATEGORIES", "", strings.Join(cats, ","))

	for _, r := range relacionados {
		v.linea("RELATED", "TYPE=contact;VALUE=text",
			escaparValor(fmt.Sprintf("%s (%s)", NombreVisible(r.cliente), relacionTexto(r.roles))))
	}

	v.linea("NOTE", "", escaparValor(nota(p, relacionados)))
	v.linea("X-CORREDUCLOUD-DOCUMENTO", "", escaparValor(strings.TrimSpace(c.TipoDocumento+" "+c.Documento)))

	sin := v.String()
	suma := sha256.Sum256([]byte(sin))
	huella := hex.EncodeToString(suma[:])
	v.linea(PropiedadHuella, "", huella)
	v.linea("END", "", "VCARD")
	return Tarjeta{UID: UIDTarjeta(c.ID), Nombre: fn, VCard: v.String(), Huella: huella}
}

// NombreVisible es el nombre de la tarjeta: "María García López" o la razón
// social.
func NombreVisible(c ports.ClienteVault) string {
	if c.TipoPersona == "J" {
		return c.Nombre
	}
	return strings.Join(strings.Fields(c.Nombre+" "+c.Apellido1+" "+c.Apellido2), " ")
}

// rolesPersona son los roles de una persona en todas sus pólizas, tomador
// primero.
func rolesPersona(p ports.PersonaAgenda) []string {
	var roles []string
	for _, iv := range p.Intervenciones {
		if !slices.Contains(roles, iv.Rol) {
			roles = append(roles, iv.Rol)
		}
	}
	slices.SortFunc(roles, func(a, b string) int { return rangoRol(a) - rangoRol(b) })
	return roles
}

func relacionTexto(roles []string) string {
	partes := make([]string, len(roles))
	for i, rol := range roles {
		partes[i] = titulo(rol)
		if domain.Rol(rol) == domain.RolTomador {
			partes[i] += ", contacto principal"
		}
	}
	return strings.Join(partes, ", ")
}

// nota resume en NOTE el documento, las pólizas y las personas relacionadas.
func nota(p ports.PersonaAgenda, relacionados []relacionadoAgenda) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s · ficha %s", p.Cliente.TipoDocumento, p.Cliente.Documento, NombreCliente(p.Cliente))
	if len(p.Intervenciones) > 0 {
		b.WriteString("\nPólizas:")
		// Una línea por póliza, con todos los roles de la persona en ella.
		var orden []uuid.UUID
		roles := map[uuid.UUID][]string{}
		primera := map[uuid.UUID]ports.IntervencionAgenda{}
		for _, iv := range p.Intervenciones {
			if _, ok := primera[iv.PolizaID]; !ok {
				orden = append(orden, iv.PolizaID)
				primera[iv.PolizaID] = iv
			}
			if !slices.Contains(roles[iv.PolizaID], iv.Rol) {
				roles[iv.PolizaID] = append(roles[iv.PolizaID], iv.Rol)
			}
		}
		for _, id := range orden {
			iv := primera[id]
			ref := iv.Compania + " " + iv.Numero
			if iv.Certificado != "" {
				ref += "/" + iv.Certificado
			}
			rs := roles[id]
			slices.SortFunc(rs, func(a, b string) int { return rangoRol(a) - rangoRol(b) })
			nombres := make([]string, len(rs))
			for i, r := range rs {
				nombres[i] = titulo(r)
			}
			fmt.Fprintf(&b, "\n- %s (%s, %s): %s", ref, iv.Ramo, strings.ToLower(iv.Estado), strings.Join(nombres, ", "))
		}
	}
	if len(relacionados) > 0 {
		b.WriteString("\nPersonas relacionadas:")
		for _, r := range relacionados {
			fmt.Fprintf(&b, "\n- %s (%s)", NombreVisible(r.cliente), relacionTexto(r.roles))
			if r.cliente.Telefono != "" {
				b.WriteString(" · " + r.cliente.Telefono)
			}
			if r.cliente.Email != "" {
				b.WriteString(" · " + r.cliente.Email)
			}
		}
	}
	return b.String()
}

// vcard acumula líneas de contenido plegadas (RFC 6350 3.2, igual en 3.0).
type vcard struct{ b strings.Builder }

func (v *vcard) linea(nombre, params, valor string) {
	l := nombre
	if params != "" {
		l += ";" + params
	}
	v.b.WriteString(plegar(l + ":" + valor))
}

func (v *vcard) String() string { return v.b.String() }

// plegar corta una línea en tramos de 75 octetos como mucho, sin partir
// caracteres UTF-8; cada continuación empieza por un espacio.
func plegar(l string) string {
	const max = 75
	var b strings.Builder
	ancho := max
	for len(l) > ancho {
		corte := ancho
		for corte > 0 && !utf8.RuneStart(l[corte]) {
			corte--
		}
		b.WriteString(l[:corte])
		b.WriteString("\r\n ")
		l = l[corte:]
		ancho = max - 1 // el espacio inicial cuenta
	}
	b.WriteString(l)
	b.WriteString("\r\n")
	return b.String()
}

// escaparValor escapa un valor de texto: barra invertida, coma, punto y coma
// y saltos de línea.
func escaparValor(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	// Fuera los caracteres de control (salvo el salto de línea, que se escapa).
	s = strings.Map(func(r rune) rune {
		if r != '\n' && r != '\r' && (unicode.IsControl(r) || r == '\u2028' || r == '\u2029') {
			return -1
		}
		return r
	}, s)
	r := strings.NewReplacer(`\`, `\\`, ",", `\,`, ";", `\;`, "\n", `\n`, "\r", `\n`)
	return r.Replace(s)
}
