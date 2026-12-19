package render

import (
	"bytes"
	"cmp"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"text/template"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// Canal IA_LOCAL (ADR 0006): una wiki en Markdown de toda la cartera para que
// una IA local responda preguntas sobre ella. Está pensada para una IA, no
// para una persona:
//
//   - fichas pequeñas y autocontenidas (un cliente, una póliza, una compañía,
//     un ramo), cada una con cabecera YAML y un resumen en lenguaje natural:
//     trozos que un sistema RAG recupera enteros;
//   - las cifras de conjunto ya calculadas en resumen/, porque un modelo
//     pequeño suma y cuenta mal;
//   - un AGENTS.md que explica el contenido, cómo responder y las reglas de
//     protección de datos;
//   - los datos personales minimizados (art. 5.1.c RGPD) según OpcionesIA.

// PrivacidadIA es el nivel de minimización de datos personales de la wiki.
type PrivacidadIA string

const (
	// PrivacidadMinimizada (por defecto): nombres de las personas, documentos
	// y contactos enmascarados, población y provincia, año de nacimiento.
	PrivacidadMinimizada PrivacidadIA = "minimizada"
	// PrivacidadSeudonimizada: las personas físicas solo por su código
	// CLI-…, sin documento, contactos, nacimiento ni descripción del riesgo;
	// solo la provincia.
	PrivacidadSeudonimizada PrivacidadIA = "seudonimizada"
)

// PrivacidadIAValida indica si p es un nivel de privacidad conocido.
func PrivacidadIAValida(p string) bool {
	return p == string(PrivacidadMinimizada) || p == string(PrivacidadSeudonimizada)
}

// Prefijos de los códigos internos de la wiki.
const (
	PrefijoClienteIA = "CLI-"
	PrefijoPolizaIA  = "POL-"
)

// ResumenWikiIA cuenta lo que contiene una wiki generada.
type ResumenWikiIA struct {
	Ficheros, Clientes, Polizas, Recibos, Siniestros, Companias, Ramos int
}

//go:embed plantillas/ia/AGENTS.md.tmpl
var plantillaAgentsIA string

//go:embed plantillas/ia/glosario.md
var glosarioIA []byte

var tmplAgentsIA = template.Must(template.New("AGENTS.md").Parse(plantillaAgentsIA))

// WikiIA genera la wiki de la cartera: ruta relativa ("/") → contenido. Es
// determinista: con el mismo corpus da los mismos bytes (no depende de la
// hora de generación), así que una publicación sin cambios no reescribe
// nada.
func WikiIA(c ports.CorpusIA, privacidad PrivacidadIA) (map[string][]byte, ResumenWikiIA) {
	if privacidad == "" {
		privacidad = PrivacidadMinimizada
	}
	w := nuevaWikiIA(c, privacidad)
	w.fichasClientes()
	w.fichasPolizas()
	w.fichasAgrupadas()
	w.resumenes()
	w.indice()
	w.agents()
	w.out["glosario.md"] = glosarioIA
	w.res.Ficheros = len(w.out)
	return w.out, w.res
}

// wikiIA es el estado de una generación.
type wikiIA struct {
	c    ports.CorpusIA
	priv PrivacidadIA
	out  map[string][]byte
	res  ResumenWikiIA

	clientes   map[uuid.UUID]*ports.PersonaAgenda
	codCliente map[uuid.UUID]string
	codPoliza  map[uuid.UUID]string
	polizas    map[uuid.UUID]*ports.PolizaIA
	datosA     time.Time
}

func nuevaWikiIA(c ports.CorpusIA, priv PrivacidadIA) *wikiIA {
	c = escaparCorpus(c)
	w := &wikiIA{
		c: c, priv: priv, out: map[string][]byte{},
		clientes: map[uuid.UUID]*ports.PersonaAgenda{},
		polizas:  map[uuid.UUID]*ports.PolizaIA{},
	}
	idsC := make([]uuid.UUID, len(c.Clientes))
	for i := range c.Clientes {
		p := &c.Clientes[i]
		w.clientes[p.Cliente.ID] = p
		idsC[i] = p.Cliente.ID
		w.fecha(p.Cliente.Actualizado)
	}
	idsP := make([]uuid.UUID, len(c.Polizas))
	for i := range c.Polizas {
		p := &c.Polizas[i]
		w.polizas[p.ID] = p
		idsP[i] = p.ID
		w.fecha(p.Actualizado)
		for _, r := range p.Recibos {
			w.fecha(r.Actualizado)
		}
		for _, s := range p.Siniestros {
			w.fecha(s.Actualizado)
		}
	}
	w.codCliente = CodigosCortos(idsC, PrefijoClienteIA)
	w.codPoliza = CodigosCortos(idsP, PrefijoPolizaIA)
	return w
}

// escaparCorpus devuelve una copia del corpus con los textos libres que
// vienen de las compañías (nombres, números, productos…) escapados para
// Markdown (estados, roles y tipos son valores cerrados de la BD): un nombre como «[x](http://…)» o «**URGENTE**» no se convierte en
// un enlace ni en énfasis. Los contactos y documentos no se escapan: se
// enmascaran y se muestran como código.
func escaparCorpus(c ports.CorpusIA) ports.CorpusIA {
	c.Clientes = slices.Clone(c.Clientes)
	for i := range c.Clientes {
		cl := &c.Clientes[i].Cliente
		cl.Nombre, cl.Apellido1, cl.Apellido2 = textoMD(cl.Nombre), textoMD(cl.Apellido1), textoMD(cl.Apellido2)
	}
	c.Polizas = slices.Clone(c.Polizas)
	for i := range c.Polizas {
		p := &c.Polizas[i]
		for _, f := range []*string{&p.CompaniaDGS, &p.CompaniaNombre, &p.RamoCodigo, &p.RamoNombre, &p.Numero,
			&p.Certificado, &p.Producto, &p.FormaPago} {
			*f = textoMD(*f)
		}
		p.Recibos = slices.Clone(p.Recibos)
		for j := range p.Recibos {
			r := &p.Recibos[j]
			r.Numero = textoMD(r.Numero) // estado y tipo: valores cerrados de la BD
		}
		p.Siniestros = slices.Clone(p.Siniestros)
		for j := range p.Siniestros {
			sn := &p.Siniestros[j]
			sn.Numero = textoMD(sn.Numero)
		}
	}
	return c
}

// textoMD es s sin caracteres de control y con los caracteres especiales de
// Markdown escapados.
func textoMD(s string) string {
	return escaparMD.Replace(limpio(s))
}

var escaparMD = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`, "<", `\<`, ">", `\>`,
	"#", `\#`, "|", `\|`, "`", "\\`")

var desescaparMD = strings.NewReplacer(`\\`, `\`, `\*`, "*", `\_`, "_", `\[`, "[", `\]`, "]", `\<`, "<", `\>`, ">",
	`\#`, "#", `\|`, "|", "\\`", "`")

func (w *wikiIA) fecha(t time.Time) {
	if t.After(w.datosA) {
		w.datosA = t
	}
}

func (w *wikiIA) seudonimizada() bool { return w.priv == PrivacidadSeudonimizada }

// CodigosCortos da a cada id un código estable "<prefijo><8 hex>" (los 8
// primeros caracteres hexadecimales del UUID). Si dos ids comparten esos 8,
// ambos usan el UUID entero (sin guiones).
func CodigosCortos(ids []uuid.UUID, prefijo string) map[uuid.UUID]string {
	corto := func(id uuid.UUID) string { return strings.ReplaceAll(id.String(), "-", "")[:8] }
	veces := map[string]int{}
	for _, id := range ids {
		veces[corto(id)]++
	}
	out := make(map[uuid.UUID]string, len(ids))
	for _, id := range ids {
		if veces[corto(id)] > 1 {
			out[id] = prefijo + strings.ReplaceAll(id.String(), "-", "")
			continue
		}
		out[id] = prefijo + corto(id)
	}
	return out
}

// --- rutas y enlaces ---------------------------------------------------------

func rutaClienteIA(cod string) string { return "clientes/" + cod + ".md" }
func rutaPolizaIA(cod string) string  { return "polizas/" + cod + ".md" }
func rutaCompaniaIA(dgs string) string {
	return "companias/" + segmentoSeguro(dgs) + ".md"
}
func rutaRamoIA(codigo string) string { return "ramos/" + segmentoSeguro(codigo) + ".md" }

// segmentoSeguro deja solo letras ASCII, dígitos, "-" y "_" (los códigos DGS
// y de ramo ya lo son).
func segmentoSeguro(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)), r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "_"
	}
	return b.String()
}

// enlace es un enlace Markdown de desde a destino (rutas de la wiki).
func enlace(texto, desde, destino string) string {
	sube := strings.Repeat("../", strings.Count(desde, "/"))
	return "[" + escaparEnlace(texto) + "](" + sube + destino + ")"
}

// escaparEnlace quita del texto de un enlace los corchetes y barras que
// queden sin escapar.
func escaparEnlace(s string) string {
	s = strings.NewReplacer(`\[`, "(", `\]`, ")", `\|`, "/").Replace(s)
	return strings.NewReplacer("[", "(", "]", ")", "|", "/").Replace(s)
}

// --- datos personales --------------------------------------------------------

// nombreIA es cómo aparece una persona: su nombre, salvo las personas
// físicas en modo seudonimizado, que aparecen por su código.
func (w *wikiIA) nombreIA(p *ports.PersonaAgenda) string {
	c := p.Cliente
	if c.TipoPersona != string(domain.PersonaJuridica) && w.seudonimizada() {
		return "Persona física " + w.codCliente[c.ID]
	}
	return limpio(NombreVisible(c))
}

// personaIA es «CLI-x (Nombre)» enlazado, o un texto si la persona no está
// en la wiki (p. ej. fusionada con otra).
func (w *wikiIA) personaIA(id uuid.UUID, desde string) string {
	p, ok := w.clientes[id]
	if !ok {
		return "(persona sin ficha)"
	}
	cod := w.codCliente[id]
	l := enlace(cod, desde, rutaClienteIA(cod))
	if c := p.Cliente; c.TipoPersona != string(domain.PersonaJuridica) && w.seudonimizada() {
		return l
	}
	return l + " " + celdaIA(w.nombreIA(p))
}

// documentoIA: las personas jurídicas, completo (su CIF no es un dato
// personal); las físicas, enmascarado o, si se seudonimiza, nada.
func (w *wikiIA) documentoIA(c ports.ClienteVault) string {
	if c.TipoPersona == string(domain.PersonaJuridica) {
		return limpio(c.Documento)
	}
	if w.seudonimizada() {
		return ""
	}
	return EnmascararDocumento(c.Documento)
}

// EnmascararDocumento deja a la vista cuatro cifras de un DNI o NIE, al estilo
// de la AEPD (disposición adicional séptima de la LOPDGDD): 12345678Z →
// ***4567**, X1234567L → ****4567*. De otros documentos solo muestra los
// cuatro caracteres centrales, y nada si tienen menos de seis.
func EnmascararDocumento(doc string) string {
	r := []rune(strings.ToUpper(strings.TrimSpace(doc)))
	n := len(r)
	desde := -1
	switch {
	case n == 9 && strings.ContainsRune("XYZ", r[0]):
		desde = 4
	case n == 9:
		desde = 3
	case n >= 6:
		desde = (n - 4) / 2
	}
	out := make([]rune, n)
	for i := range r {
		if desde >= 0 && i >= desde && i < desde+4 {
			out[i] = r[i]
		} else {
			out[i] = '*'
		}
	}
	return string(out)
}

// EnmascararTelefono deja a la vista las tres últimas cifras.
func EnmascararTelefono(tel string) string {
	var cifras []rune
	for _, r := range tel {
		if unicode.IsDigit(r) {
			cifras = append(cifras, r)
		}
	}
	if len(cifras) <= 3 {
		return strings.Repeat("*", len(cifras))
	}
	return strings.Repeat("*", len(cifras)-3) + string(cifras[len(cifras)-3:])
}

// EnmascararEmail deja a la vista la primera letra del usuario y el dominio.
func EnmascararEmail(email string) string {
	email = strings.TrimSpace(email)
	usuario, dominio, ok := strings.Cut(email, "@")
	if !ok || usuario == "" {
		return "***"
	}
	primera := []rune(usuario)[0]
	return string(primera) + "***@" + limpio(dominio)
}

// LocalidadIA reduce una dirección de contacto («CL MAYOR 1, 28001 MADRID
// (MADRID) ESPAÑA») a la población y la provincia («MADRID (MADRID)»), o
// solo a la provincia: sin vía, número ni código postal.
//
// Solo reconoce la forma que genera la ingesta: «[vía, ]CP población
// (provincia)[ país]», o «[vía, ]CP población» sin provincia. Si no la
// reconoce devuelve "": nunca devuelve la dirección de entrada, que podría
// ser la calle.
func LocalidadIA(direccion string, soloProvincia bool) string {
	d := strings.TrimSpace(direccion)
	poblacion, provincia := "", ""
	if i := strings.LastIndex(d, "("); i >= 0 {
		if j := strings.Index(d[i:], ")"); j > 0 {
			provincia = strings.TrimSpace(d[i+1 : i+j])
			antes := strings.TrimSpace(d[:i])
			if k := strings.LastIndex(antes, ","); k >= 0 {
				antes = strings.TrimSpace(antes[k+1:])
			}
			poblacion = poblacionTrasCP(antes)
		}
	} else {
		tramo := d
		if k := strings.LastIndex(d, ","); k >= 0 {
			tramo = strings.TrimSpace(d[k+1:])
		}
		poblacion = poblacionTrasCP(tramo)
	}
	// La provincia es un código INE o el texto entre paréntesis tras «CP
	// población»; cualquier otro paréntesis («(bajo)») es parte de la vía.
	if nombre, ok := provinciasINE[strings.TrimLeft(provincia, "0")]; ok && provincia != "" {
		provincia = nombre // EIAC suele traer el código INE de la provincia
	} else if poblacion == "" || strings.ContainsAny(provincia, "0123456789") {
		provincia = ""
	}
	if soloProvincia {
		return limpio(provincia)
	}
	switch {
	case provincia == "":
		return limpio(poblacion)
	case poblacion == "":
		return limpio(provincia)
	}
	return limpio(poblacion + " (" + provincia + ")")
}

// poblacionTrasCP devuelve la población de «CP población»: "" si no empieza
// por un código postal o si lo que sigue tiene cifras (sería una vía).
func poblacionTrasCP(s string) string {
	campos := strings.Fields(s)
	if len(campos) < 2 || !esCodigoPostal(campos[0]) {
		return ""
	}
	resto := strings.Join(campos[1:], " ")
	if strings.ContainsAny(resto, "0123456789") {
		return ""
	}
	return resto
}

// provinciasINE son los nombres de las provincias por su código INE (sin
// ceros a la izquierda).
var provinciasINE = map[string]string{
	"1": "Araba/Álava", "2": "Albacete", "3": "Alicante/Alacant", "4": "Almería", "5": "Ávila",
	"6": "Badajoz", "7": "Illes Balears", "8": "Barcelona", "9": "Burgos", "10": "Cáceres",
	"11": "Cádiz", "12": "Castellón/Castelló", "13": "Ciudad Real", "14": "Córdoba", "15": "A Coruña",
	"16": "Cuenca", "17": "Girona", "18": "Granada", "19": "Guadalajara", "20": "Gipuzkoa",
	"21": "Huelva", "22": "Huesca", "23": "Jaén", "24": "León", "25": "Lleida",
	"26": "La Rioja", "27": "Lugo", "28": "Madrid", "29": "Málaga", "30": "Murcia",
	"31": "Navarra", "32": "Ourense", "33": "Asturias", "34": "Palencia", "35": "Las Palmas",
	"36": "Pontevedra", "37": "Salamanca", "38": "Santa Cruz de Tenerife", "39": "Cantabria", "40": "Segovia",
	"41": "Sevilla", "42": "Soria", "43": "Tarragona", "44": "Teruel", "45": "Toledo",
	"46": "Valencia/València", "47": "Valladolid", "48": "Bizkaia", "49": "Zamora", "50": "Zaragoza",
	"51": "Ceuta", "52": "Melilla",
}

func esCodigoPostal(s string) bool {
	if len(s) != 5 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (w *wikiIA) localidad(p *ports.PersonaAgenda) string {
	for _, ct := range p.Contactos {
		if ct.Tipo == string(domain.ContactoDireccion) {
			if l := LocalidadIA(ct.Valor, w.seudonimizada()); l != "" {
				return textoMD(l)
			}
		}
	}
	return ""
}

// --- texto -----------------------------------------------------------------

// limpio quita caracteres de control y junta los espacios: los campos vienen
// de ficheros de terceros y no deben romper el Markdown ni la cabecera.
func limpio(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// celdaIA es un texto apto para una celda de tabla Markdown.
func celdaIA(s string) string {
	s = limpio(s) // los textos de terceros ya vienen escapados (escaparCorpus)
	if s == "" {
		return "—"
	}
	return s
}

// codigo pone s entre comillas invertidas, para que los asteriscos de un dato
// enmascarado no se lean como énfasis de Markdown. "—" y "" quedan igual.
func codigo(s string) string {
	if s == "" || s == "—" {
		return s
	}
	return "`" + strings.ReplaceAll(s, "`", "'") + "`"
}

// yamlStr es s como cadena YAML, sin el escapado de Markdown (escaparCorpus).
func yamlStr(s string) string {
	b, _ := json.Marshal(desescaparMD.Replace(limpio(s))) // JSON es YAML válido
	return string(b)
}

func fechaIA(t *time.Time) string {
	if t == nil {
		return "—"
	}
	return t.Format(time.DateOnly)
}

func importeIA(i *domain.Importe) string {
	if i == nil {
		return "—"
	}
	return i.String()
}

func suma(a *domain.Importe, total *domain.Importe) {
	if a != nil {
		*total += *a
	}
}

func referenciaIA(p *ports.PolizaIA) string {
	if p.Certificado != "" {
		return limpio(p.Numero) + " (certificado " + limpio(p.Certificado) + ")"
	}
	return limpio(p.Numero)
}

func plural(n int, uno, varios string) string {
	if n == 1 {
		return "1 " + uno
	}
	return strconv.Itoa(n) + " " + varios
}

// documento es un fichero de la wiki en construcción.
type documento struct {
	bytes.Buffer
}

func (d *documento) linea(format string, args ...any) {
	_, _ = fmt.Fprintf(d, format, args...)
	d.WriteByte('\n')
}

// cabecera escribe la cabecera YAML: pares clave, valor (ya formateado).
func (d *documento) cabecera(pares ...string) {
	d.linea("---")
	for i := 0; i+1 < len(pares); i += 2 {
		if pares[i+1] == "" || pares[i+1] == `""` {
			continue
		}
		d.linea("%s: %s", pares[i], pares[i+1])
	}
	d.linea("---")
}

// --- fichas de cliente -----------------------------------------------------

func (w *wikiIA) tomadorDe(p *ports.PolizaIA) (uuid.UUID, bool) {
	for _, iv := range p.Intervinientes {
		if iv.Rol == string(domain.RolTomador) {
			return iv.ClienteID, true
		}
	}
	return uuid.Nil, false
}

func (w *wikiIA) fichasClientes() {
	// Pólizas y relacionados de cada cliente, de las intervenciones.
	roles := map[uuid.UUID]map[uuid.UUID][]string{} // cliente → póliza → roles
	for i := range w.c.Polizas {
		p := &w.c.Polizas[i]
		for _, iv := range p.Intervinientes {
			if roles[iv.ClienteID] == nil {
				roles[iv.ClienteID] = map[uuid.UUID][]string{}
			}
			if !slices.Contains(roles[iv.ClienteID][p.ID], iv.Rol) {
				roles[iv.ClienteID][p.ID] = append(roles[iv.ClienteID][p.ID], iv.Rol)
			}
		}
	}
	for i := range w.c.Clientes {
		w.fichaCliente(&w.c.Clientes[i], roles)
	}
	w.res.Clientes = len(w.c.Clientes)
	w.indiceClientes(roles)
}

func (w *wikiIA) fichaCliente(p *ports.PersonaAgenda, roles map[uuid.UUID]map[uuid.UUID][]string) {
	c := p.Cliente
	cod := w.codCliente[c.ID]
	rel := rutaClienteIA(cod)
	juridica := c.TipoPersona == string(domain.PersonaJuridica)
	tipo := "persona física"
	if juridica {
		tipo = "persona jurídica"
	}
	nombre := w.nombreIA(p)
	doc := w.documentoIA(c)
	loc := w.localidad(p)
	nacimiento := ""
	if !juridica && !w.seudonimizada() && c.FechaNacimiento != nil {
		nacimiento = strconv.Itoa(c.FechaNacimiento.Year())
	}

	// Pólizas del cliente, por compañía y número.
	var polizas []*ports.PolizaIA
	for id := range roles[c.ID] {
		if pz, ok := w.polizas[id]; ok {
			polizas = append(polizas, pz)
		}
	}
	slices.SortFunc(polizas, compararPolizasIA)
	vigentes, tomador := 0, 0
	var primaTomador domain.Importe
	for _, pz := range polizas {
		r := roles[c.ID][pz.ID]
		if pz.Estado == string(domain.PolizaVigente) {
			vigentes++
		}
		if slices.Contains(r, string(domain.RolTomador)) {
			tomador++
			if pz.Estado == string(domain.PolizaVigente) {
				suma(pz.PrimaTotal, &primaTomador)
			}
		}
	}

	var d documento
	d.cabecera(
		"tipo", "cliente",
		"codigo", yamlStr(cod),
		"nombre", yamlStr(nombre),
		"persona", yamlStr(tipo),
		"documento", yamlStr(doc),
		"localidad", yamlStr(loc),
		"anio_nacimiento", nacimiento,
		"polizas", strconv.Itoa(len(polizas)),
		"polizas_vigentes", strconv.Itoa(vigentes),
		"tomador_de", strconv.Itoa(tomador),
		"prima_vigente_como_tomador", primaTomador.String(),
	)
	d.linea("# Cliente %s — %s", cod, nombre)
	d.linea("")
	var resumen strings.Builder
	fmt.Fprintf(&resumen, "%s, %s", nombre, tipo)
	if doc != "" {
		fmt.Fprintf(&resumen, " con documento %s", codigo(doc))
	}
	if nacimiento != "" {
		fmt.Fprintf(&resumen, ", año de nacimiento %s", nacimiento)
	}
	if loc != "" {
		fmt.Fprintf(&resumen, ", de %s", loc)
	}
	fmt.Fprintf(&resumen, ". Interviene en %s (vigentes: %d) y es tomador de %s.",
		plural(len(polizas), "póliza", "pólizas"), vigentes, plural(tomador, "póliza", "pólizas"))
	if tomador > 0 {
		fmt.Fprintf(&resumen, " Prima vigente de las pólizas que contrata: %s €.", primaTomador.String())
	}
	d.linea("**Resumen:** %s", resumen.String())
	d.linea("")

	d.linea("## Contacto")
	d.linea("")
	w.contactosIA(&d, p)
	d.linea("")

	d.linea("## Pólizas")
	d.linea("")
	if len(polizas) == 0 {
		d.linea("Sin pólizas.")
	} else {
		d.linea("| Póliza | Compañía | Ramo | Estado | Rol | Vencimiento | Prima total |")
		d.linea("|---|---|---|---|---|---|---|")
		for _, pz := range polizas {
			d.linea("| %s %s | %s | %s | %s | %s | %s | %s |",
				enlace(w.codPoliza[pz.ID], rel, rutaPolizaIA(w.codPoliza[pz.ID])), celdaIA(referenciaIA(pz)),
				enlace(limpio(pz.CompaniaNombre), rel, rutaCompaniaIA(pz.CompaniaDGS)),
				enlace(limpio(pz.RamoNombre), rel, rutaRamoIA(pz.RamoCodigo)),
				pz.Estado, strings.Join(roles[c.ID][pz.ID], ", "), fechaIA(pz.FechaVencimiento), importeIA(pz.PrimaTotal))
		}
	}
	d.linea("")

	// Relacionados: quienes comparten alguna póliza con el cliente.
	type rel2 struct {
		id    uuid.UUID
		notas []string
	}
	vistos := map[uuid.UUID]*rel2{}
	var relacionados []*rel2
	for _, pz := range polizas {
		for _, iv := range pz.Intervinientes {
			if iv.ClienteID == c.ID {
				continue
			}
			r, ok := vistos[iv.ClienteID]
			if !ok {
				r = &rel2{id: iv.ClienteID}
				vistos[iv.ClienteID] = r
				relacionados = append(relacionados, r)
			}
			r.notas = append(r.notas, iv.Rol+" en "+w.codPoliza[pz.ID])
		}
	}
	if len(relacionados) > 0 {
		d.linea("## Relacionados")
		d.linea("")
		d.linea("Personas que comparten alguna póliza con este cliente:")
		d.linea("")
		for _, r := range relacionados {
			d.linea("- %s: %s", w.personaIA(r.id, rel), strings.Join(r.notas, "; "))
		}
		d.linea("")
	}
	w.out[rel] = d.Bytes()
}

func (w *wikiIA) contactosIA(d *documento, p *ports.PersonaAgenda) {
	cuenta := map[string]int{}
	for _, ct := range p.Contactos {
		cuenta[ct.Tipo]++
	}
	if len(p.Contactos) == 0 {
		d.linea("Sin datos de contacto.")
		return
	}
	if w.seudonimizada() {
		d.linea("Datos de contacto no incluidos (seudonimización). Constan: %d email, %d teléfonos y %d direcciones; consúltalos en la aplicación de gestión.",
			cuenta[string(domain.ContactoEmail)],
			cuenta[string(domain.ContactoTelefono)]+cuenta[string(domain.ContactoMovil)],
			cuenta[string(domain.ContactoDireccion)])
		return
	}
	for _, ct := range p.Contactos {
		principal := ""
		if ct.Principal {
			principal = " (principal)"
		}
		switch domain.TipoContacto(ct.Tipo) {
		case domain.ContactoEmail:
			d.linea("- Email: %s%s", codigo(EnmascararEmail(ct.Valor)), principal)
		case domain.ContactoMovil:
			d.linea("- Móvil: %s%s", codigo(EnmascararTelefono(ct.Valor)), principal)
		case domain.ContactoTelefono:
			d.linea("- Teléfono: %s%s", codigo(EnmascararTelefono(ct.Valor)), principal)
		case domain.ContactoDireccion:
			if l := textoMD(LocalidadIA(ct.Valor, false)); l != "" {
				d.linea("- Dirección en: %s%s", l, principal)
			}
		}
	}
	d.linea("")
	d.linea("Los contactos están enmascarados; el dato completo está en la aplicación de gestión.")
}

func (w *wikiIA) indiceClientes(roles map[uuid.UUID]map[uuid.UUID][]string) {
	const rel = "clientes/INDICE.md"
	orden := make([]*ports.PersonaAgenda, len(w.c.Clientes))
	for i := range w.c.Clientes {
		orden[i] = &w.c.Clientes[i]
	}
	slices.SortFunc(orden, func(a, b *ports.PersonaAgenda) int {
		return cmp.Or(
			cmp.Compare(strings.ToLower(w.nombreIA(a)), strings.ToLower(w.nombreIA(b))),
			cmp.Compare(w.codCliente[a.Cliente.ID], w.codCliente[b.Cliente.ID]))
	})
	var d documento
	d.cabecera("tipo", "indice", "contenido", yamlStr("clientes"), "total", strconv.Itoa(len(orden)))
	d.linea("# Clientes")
	d.linea("")
	d.linea("**Resumen:** los %s de la cartera (personas que intervienen en alguna póliza), por nombre. Cada uno tiene su ficha con sus pólizas y relacionados.",
		strconv.Itoa(len(orden)))
	d.linea("")
	d.linea("| Cliente | Nombre | Persona | Documento | Localidad | Pólizas (vigentes) |")
	d.linea("|---|---|---|---|---|---|")
	for _, p := range orden {
		cod := w.codCliente[p.Cliente.ID]
		total, vig := 0, 0
		for id := range roles[p.Cliente.ID] {
			if pz, ok := w.polizas[id]; ok {
				total++
				if pz.Estado == string(domain.PolizaVigente) {
					vig++
				}
			}
		}
		persona := "física"
		if p.Cliente.TipoPersona == string(domain.PersonaJuridica) {
			persona = "jurídica"
		}
		d.linea("| %s | %s | %s | %s | %s | %d (%d) |", enlace(cod, rel, rutaClienteIA(cod)), celdaIA(w.nombreIA(p)),
			persona, codigo(celdaIA(w.documentoIA(p.Cliente))), celdaIA(w.localidad(p)), total, vig)
	}
	w.out[rel] = d.Bytes()
}

// --- fichas de póliza ------------------------------------------------------

func compararPolizasIA(a, b *ports.PolizaIA) int {
	return cmp.Or(
		cmp.Compare(a.CompaniaDGS, b.CompaniaDGS),
		cmp.Compare(a.Numero, b.Numero),
		cmp.Compare(a.Certificado, b.Certificado),
		cmp.Compare(a.ID.String(), b.ID.String()))
}

func (w *wikiIA) fichasPolizas() {
	for i := range w.c.Polizas {
		p := &w.c.Polizas[i]
		w.fichaPoliza(p)
		w.res.Recibos += len(p.Recibos)
		w.res.Siniestros += len(p.Siniestros)
	}
	w.res.Polizas = len(w.c.Polizas)

	const rel = "polizas/INDICE.md"
	var d documento
	d.cabecera("tipo", "indice", "contenido", yamlStr("pólizas"), "total", strconv.Itoa(len(w.c.Polizas)))
	d.linea("# Pólizas")
	d.linea("")
	d.linea("**Resumen:** las %s de la cartera, por compañía y número. Cada una tiene su ficha con intervinientes, recibos y siniestros.",
		strconv.Itoa(len(w.c.Polizas)))
	d.linea("")
	d.linea("| Póliza | Número | Compañía | Ramo | Estado | Tomador |")
	d.linea("|---|---|---|---|---|---|")
	for i := range w.c.Polizas {
		p := &w.c.Polizas[i]
		cod := w.codPoliza[p.ID]
		tom := "—"
		if id, ok := w.tomadorDe(p); ok {
			tom = w.personaIA(id, rel)
		}
		d.linea("| %s | %s | %s | %s | %s | %s |", enlace(cod, rel, rutaPolizaIA(cod)), celdaIA(referenciaIA(p)),
			celdaIA(p.CompaniaNombre), celdaIA(p.RamoNombre), p.Estado, tom)
	}
	w.out[rel] = d.Bytes()
}

func (w *wikiIA) fichaPoliza(p *ports.PolizaIA) {
	cod := w.codPoliza[p.ID]
	rel := rutaPolizaIA(cod)
	var cobrados, pendientes, devueltos int
	var primaRecibos, comision domain.Importe
	for _, r := range p.Recibos {
		switch domain.EstadoRecibo(r.Estado) {
		case domain.ReciboCobrado:
			cobrados++
		case domain.ReciboPendiente:
			pendientes++
		case domain.ReciboDevuelto:
			devueltos++
		}
		if r.Estado != string(domain.ReciboAnulado) {
			suma(r.PrimaTotal, &primaRecibos)
			suma(r.Comision, &comision)
		}
	}
	tomador := ""
	tomID, hayTomador := w.tomadorDe(p)
	if hayTomador {
		if t, ok := w.clientes[tomID]; ok {
			tomador = w.codCliente[tomID]
			if t.Cliente.TipoPersona == string(domain.PersonaJuridica) || !w.seudonimizada() {
				tomador += " " + w.nombreIA(t)
			}
		}
	}

	var d documento
	d.cabecera(
		"tipo", "poliza",
		"codigo", yamlStr(cod),
		"numero", yamlStr(p.Numero),
		"certificado", yamlStr(p.Certificado),
		"compania", yamlStr(p.CompaniaNombre),
		"compania_dgs", yamlStr(p.CompaniaDGS),
		"ramo", yamlStr(p.RamoNombre),
		"ramo_codigo", yamlStr(p.RamoCodigo),
		"datos_salud", strconv.FormatBool(p.DatosSalud),
		"estado", yamlStr(p.Estado),
		"tomador", yamlStr(tomador),
		"fecha_efecto", fechaYAML(p.FechaEfecto),
		"fecha_vencimiento", fechaYAML(p.FechaVencimiento),
		"prima_total", importeYAML(p.PrimaTotal),
		"recibos", strconv.Itoa(len(p.Recibos)),
		"siniestros", siniestrosYAML(p),
	)
	d.linea("# Póliza %s — %s, %s", referenciaIA(p), limpio(p.CompaniaNombre), limpio(p.RamoNombre))
	d.linea("")
	var resumen strings.Builder
	fmt.Fprintf(&resumen, "Póliza %s de %s (DGS %s), ramo %s, en estado %s", referenciaIA(p),
		limpio(p.CompaniaNombre), limpio(p.CompaniaDGS), limpio(p.RamoNombre), p.Estado)
	if tomador != "" {
		fmt.Fprintf(&resumen, "; tomador %s", tomador)
	}
	if p.FechaVencimiento != nil {
		fmt.Fprintf(&resumen, "; vence el %s", fechaIA(p.FechaVencimiento))
	}
	if p.PrimaTotal != nil {
		fmt.Fprintf(&resumen, "; prima total %s €", p.PrimaTotal.String())
	}
	fmt.Fprintf(&resumen, ". Tiene %s (%d cobrados, %d pendientes, %d devueltos)",
		plural(len(p.Recibos), "recibo", "recibos"), cobrados, pendientes, devueltos)
	if p.DatosSalud {
		resumen.WriteString(". Ramo con datos de salud: sin producto ni información de siniestros.")
	} else {
		fmt.Fprintf(&resumen, " y %s.", plural(len(p.Siniestros), "siniestro", "siniestros"))
	}
	d.linea("**Resumen:** %s", resumen.String())
	d.linea("")

	d.linea("## Datos")
	d.linea("")
	d.linea("- Compañía: %s (DGS %s)", enlace(limpio(p.CompaniaNombre), rel, rutaCompaniaIA(p.CompaniaDGS)), celdaIA(p.CompaniaDGS))
	d.linea("- Ramo: %s (código %s)", enlace(limpio(p.RamoNombre), rel, rutaRamoIA(p.RamoCodigo)), celdaIA(p.RamoCodigo))
	if p.Producto != "" && !p.DatosSalud {
		d.linea("- Producto: %s", limpio(p.Producto))
	}
	d.linea("- Estado: %s", p.Estado)
	if p.FormaPago != "" {
		d.linea("- Forma de pago: %s", limpio(p.FormaPago))
	}
	d.linea("- Efecto: %s · Efecto inicial: %s · Vencimiento: %s", fechaIA(p.FechaEfecto), fechaIA(p.FechaEfectoInicial), fechaIA(p.FechaVencimiento))
	d.linea("- Prima total: %s", importeIA(p.PrimaTotal))
	if p.NuevaProduccion {
		d.linea("- Nueva producción de la correduría")
	}
	d.linea("")

	d.linea("## Intervinientes")
	d.linea("")
	if len(p.Intervinientes) == 0 {
		d.linea("Sin intervinientes.")
	}
	for _, iv := range p.Intervinientes {
		d.linea("- %s: %s", iv.Rol, w.personaIA(iv.ClienteID, rel))
	}
	d.linea("")

	d.linea("## Recibos")
	d.linea("")
	if len(p.Recibos) == 0 {
		d.linea("Sin recibos.")
	} else {
		d.linea("Total sin anulados: prima %s €, comisión %s €.", primaRecibos.String(), comision.String())
		d.linea("")
		d.linea("| Recibo | Tipo | Estado | Efecto | Vencimiento | Prima neta | Impuestos | Prima total | Comisión | Liquidado |")
		d.linea("|---|---|---|---|---|---|---|---|---|---|")
		for _, r := range p.Recibos {
			liq := "no"
			if r.LiquidadoCia {
				liq = "sí"
			}
			d.linea("| %s | %s | %s | %s | %s | %s | %s | %s | %s | %s |", celdaIA(r.Numero), celdaIA(r.Tipo), r.Estado,
				fechaIA(r.FechaEfecto), fechaIA(r.FechaVencimiento), importeIA(r.PrimaNeta), importeIA(r.Impuestos),
				importeIA(r.PrimaTotal), importeIA(r.Comision), liq)
		}
	}
	d.linea("")

	d.linea("## Siniestros")
	d.linea("")
	switch {
	case p.DatosSalud:
		// Ni siquiera cuántos: junto al nombre del asegurado revelaría
		// sucesos de salud (art. 9 RGPD).
		d.linea("No se incluye información de siniestros: es un ramo con datos de salud (art. 9 RGPD).")
	case len(p.Siniestros) == 0:
		d.linea("Sin siniestros.")
	default:
		d.linea("| Siniestro | Estado | Ocurrencia | Apertura | Cierre | Reserva | Pagado |")
		d.linea("|---|---|---|---|---|---|---|")
		for _, s := range p.Siniestros {
			d.linea("| %s | %s | %s | %s | %s | %s | %s |", celdaIA(s.Numero), s.Estado, fechaIA(s.FechaOcurrencia),
				fechaIA(s.FechaApertura), fechaIA(s.FechaCierre), importeIA(s.ImporteReserva), importeIA(s.ImportePagado))
		}
		d.linea("")
		d.linea("La descripción de los siniestros no se incluye (puede tener datos de salud o de terceros).")
	}
	d.linea("")
	w.out[rel] = d.Bytes()
}

// siniestrosYAML es el número de siniestros de una póliza, salvo en los ramos
// de salud (no consta).
func siniestrosYAML(p *ports.PolizaIA) string {
	if p.DatosSalud {
		return ""
	}
	return strconv.Itoa(len(p.Siniestros))
}

func fechaYAML(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.DateOnly)
}

func importeYAML(i *domain.Importe) string {
	if i == nil {
		return ""
	}
	return i.String()
}

// --- compañías y ramos -----------------------------------------------------

// grupoIA son las pólizas de una compañía o de un ramo.
type grupoIA struct {
	clave, nombre string
	polizas       []*ports.PolizaIA
}

// totalesIA son las cifras de un conjunto de pólizas.
type totalesIA struct {
	polizas, vigentes, recibos, siniestros, siniestrosAbiertos int
	primaVigente                                               domain.Importe
}

func totalesDe(polizas []*ports.PolizaIA) totalesIA {
	var t totalesIA
	for _, p := range polizas {
		t.polizas++
		if p.Estado == string(domain.PolizaVigente) {
			t.vigentes++
			suma(p.PrimaTotal, &t.primaVigente)
		}
		t.recibos += len(p.Recibos)
		t.siniestros += len(p.Siniestros)
		for _, s := range p.Siniestros {
			if s.Estado == string(domain.SiniestroAbierto) || s.Estado == string(domain.SiniestroEnTramite) {
				t.siniestrosAbiertos++
			}
		}
	}
	return t
}

func (w *wikiIA) agrupar(clave func(*ports.PolizaIA) (string, string)) []*grupoIA {
	idx := map[string]*grupoIA{}
	var out []*grupoIA
	for i := range w.c.Polizas {
		p := &w.c.Polizas[i]
		k, n := clave(p)
		g, ok := idx[k]
		if !ok {
			g = &grupoIA{clave: k, nombre: n}
			idx[k] = g
			out = append(out, g)
		}
		g.polizas = append(g.polizas, p)
	}
	slices.SortFunc(out, func(a, b *grupoIA) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.nombre), strings.ToLower(b.nombre)), cmp.Compare(a.clave, b.clave))
	})
	return out
}

func (w *wikiIA) companias() []*grupoIA {
	return w.agrupar(func(p *ports.PolizaIA) (string, string) { return p.CompaniaDGS, limpio(p.CompaniaNombre) })
}

func (w *wikiIA) ramos() []*grupoIA {
	return w.agrupar(func(p *ports.PolizaIA) (string, string) { return p.RamoCodigo, limpio(p.RamoNombre) })
}

func (w *wikiIA) fichasAgrupadas() {
	companias, ramos := w.companias(), w.ramos()
	w.res.Companias, w.res.Ramos = len(companias), len(ramos)
	for _, g := range companias {
		w.fichaGrupo(g, true)
	}
	for _, g := range ramos {
		w.fichaGrupo(g, false)
	}
	w.indiceGrupos("companias/INDICE.md", "Compañías", companias, true)
	w.indiceGrupos("ramos/INDICE.md", "Ramos", ramos, false)
}

func (w *wikiIA) fichaGrupo(g *grupoIA, esCompania bool) {
	rel, tipo, etiqueta := rutaRamoIA(g.clave), "ramo", "código"
	if esCompania {
		rel, tipo, etiqueta = rutaCompaniaIA(g.clave), "compania", "DGS"
	}
	t := totalesDe(g.polizas)
	var d documento
	d.cabecera(
		"tipo", tipo,
		"codigo", yamlStr(g.clave),
		"nombre", yamlStr(g.nombre),
		"polizas", strconv.Itoa(t.polizas),
		"polizas_vigentes", strconv.Itoa(t.vigentes),
		"prima_vigente", t.primaVigente.String(),
		"recibos", strconv.Itoa(t.recibos),
		"siniestros", strconv.Itoa(t.siniestros),
	)
	if esCompania {
		d.linea("# Compañía %s (DGS %s)", g.nombre, limpio(g.clave))
	} else {
		d.linea("# Ramo %s (código %s)", g.nombre, limpio(g.clave))
	}
	d.linea("")
	d.linea("**Resumen:** %s %s (%s %s) tiene en la cartera %s (vigentes: %d), con una prima vigente de %s €; %s y %s (abiertos o en trámite: %d).",
		map[bool]string{true: "La compañía", false: "El ramo"}[esCompania], g.nombre, etiqueta, limpio(g.clave),
		plural(t.polizas, "póliza", "pólizas"), t.vigentes, t.primaVigente.String(),
		plural(t.recibos, "recibo", "recibos"), plural(t.siniestros, "siniestro", "siniestros"), t.siniestrosAbiertos)
	d.linea("")

	// Desglose por la otra dimensión.
	var sub []*grupoIA
	idx := map[string]*grupoIA{}
	for _, p := range g.polizas {
		k, n := p.RamoCodigo, limpio(p.RamoNombre)
		if !esCompania {
			k, n = p.CompaniaDGS, limpio(p.CompaniaNombre)
		}
		s, ok := idx[k]
		if !ok {
			s = &grupoIA{clave: k, nombre: n}
			idx[k] = s
			sub = append(sub, s)
		}
		s.polizas = append(s.polizas, p)
	}
	slices.SortFunc(sub, func(a, b *grupoIA) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.nombre), strings.ToLower(b.nombre)), cmp.Compare(a.clave, b.clave))
	})
	if esCompania {
		d.linea("## Por ramo")
		d.linea("")
		d.linea("| Ramo | Pólizas | Vigentes | Prima vigente |")
	} else {
		d.linea("## Por compañía")
		d.linea("")
		d.linea("| Compañía | Pólizas | Vigentes | Prima vigente |")
	}
	d.linea("|---|---|---|---|")
	for _, s := range sub {
		destino := rutaCompaniaIA(s.clave)
		if esCompania {
			destino = rutaRamoIA(s.clave)
		}
		st := totalesDe(s.polizas)
		d.linea("| %s | %d | %d | %s |", enlace(s.nombre, rel, destino), st.polizas, st.vigentes, st.primaVigente.String())
	}
	d.linea("")

	d.linea("## Pólizas")
	d.linea("")
	otra := "Ramo"
	if !esCompania {
		otra = "Compañía"
	}
	d.linea("| Póliza | Número | %s | Estado | Tomador | Vencimiento | Prima total |", otra)
	d.linea("|---|---|---|---|---|---|---|")
	for _, p := range g.polizas {
		cod := w.codPoliza[p.ID]
		col := celdaIA(p.RamoNombre)
		if !esCompania {
			col = celdaIA(p.CompaniaNombre)
		}
		tom := "—"
		if id, ok := w.tomadorDe(p); ok {
			tom = w.personaIA(id, rel)
		}
		d.linea("| %s | %s | %s | %s | %s | %s | %s |", enlace(cod, rel, rutaPolizaIA(cod)), celdaIA(referenciaIA(p)),
			col, p.Estado, tom, fechaIA(p.FechaVencimiento), importeIA(p.PrimaTotal))
	}
	w.out[rel] = d.Bytes()
}

func (w *wikiIA) indiceGrupos(rel, titulo string, grupos []*grupoIA, esCompania bool) {
	var d documento
	d.cabecera("tipo", "indice", "contenido", yamlStr(strings.ToLower(titulo)), "total", strconv.Itoa(len(grupos)))
	d.linea("# %s", titulo)
	d.linea("")
	d.linea("**Resumen:** %d %s con pólizas en la cartera. Cada una tiene su ficha con el desglose y la lista de pólizas.",
		len(grupos), strings.ToLower(titulo))
	d.linea("")
	clave := "Código"
	if esCompania {
		clave = "DGS"
	}
	d.linea("| %s | Nombre | Pólizas | Vigentes | Prima vigente | Siniestros abiertos |", clave)
	d.linea("|---|---|---|---|---|---|")
	for _, g := range grupos {
		destino := rutaRamoIA(g.clave)
		if esCompania {
			destino = rutaCompaniaIA(g.clave)
		}
		t := totalesDe(g.polizas)
		d.linea("| %s | %s | %d | %d | %s | %d |", celdaIA(g.clave), enlace(g.nombre, rel, destino),
			t.polizas, t.vigentes, t.primaVigente.String(), t.siniestrosAbiertos)
	}
	w.out[rel] = d.Bytes()
}

// --- resúmenes -------------------------------------------------------------

func (w *wikiIA) todas() []*ports.PolizaIA {
	out := make([]*ports.PolizaIA, len(w.c.Polizas))
	for i := range w.c.Polizas {
		out[i] = &w.c.Polizas[i]
	}
	return out
}

func (w *wikiIA) resumenes() {
	w.cartera()
	w.anios()
	w.vencimientos()
	w.recibosPendientes()
	w.siniestros()
}

func (w *wikiIA) cartera() {
	const rel = "resumen/cartera.md"
	todas := w.todas()
	t := totalesDe(todas)
	fisicas := 0
	for _, p := range w.c.Clientes {
		if p.Cliente.TipoPersona != string(domain.PersonaJuridica) {
			fisicas++
		}
	}
	porEstado := map[string]int{}
	for _, p := range todas {
		porEstado[p.Estado]++
	}
	sinEstado := map[string]int{}
	var reserva, pagado domain.Importe
	for _, p := range todas {
		for _, s := range p.Siniestros {
			sinEstado[s.Estado]++
			suma(s.ImporteReserva, &reserva)
			suma(s.ImportePagado, &pagado)
		}
	}

	var d documento
	d.cabecera(
		"tipo", "resumen",
		"contenido", yamlStr("cartera"),
		"datos_a", yamlStr(w.datosAFecha()),
		"clientes", strconv.Itoa(len(w.c.Clientes)),
		"polizas", strconv.Itoa(t.polizas),
		"polizas_vigentes", strconv.Itoa(t.vigentes),
		"prima_vigente", t.primaVigente.String(),
		"recibos", strconv.Itoa(t.recibos),
		"siniestros", strconv.Itoa(t.siniestros),
	)
	d.linea("# Resumen de la cartera")
	d.linea("")
	d.linea("**Resumen:** la cartera tiene %s (personas físicas: %d; jurídicas: %d) y %s de %s y %s (vigentes: %d), con una prima vigente total de %s €. Hay %s y %s (abiertos o en trámite: %d).",
		plural(len(w.c.Clientes), "cliente", "clientes"), fisicas, len(w.c.Clientes)-fisicas,
		plural(t.polizas, "póliza", "pólizas"), plural(w.res.Companias, "compañía", "compañías"), plural(w.res.Ramos, "ramo", "ramos"),
		t.vigentes, t.primaVigente.String(), plural(t.recibos, "recibo", "recibos"), plural(t.siniestros, "siniestro", "siniestros"),
		t.siniestrosAbiertos)
	d.linea("")

	d.linea("## Pólizas por estado")
	d.linea("")
	d.linea("| Estado | Pólizas |")
	d.linea("|---|---|")
	for _, e := range ordenClaves(porEstado, []string{"VIGENTE", "SUSPENDIDA", "ANULADA", "VENCIDA"}) {
		d.linea("| %s | %d |", e, porEstado[e])
	}
	d.linea("")

	tablaGrupos := func(titulo, columna string, grupos []*grupoIA, esCompania bool) {
		d.linea("## %s", titulo)
		d.linea("")
		d.linea("| %s | Pólizas | Vigentes | Prima vigente | Recibos | Siniestros | Abiertos |", columna)
		d.linea("|---|---|---|---|---|---|---|")
		for _, g := range grupos {
			destino := rutaRamoIA(g.clave)
			if esCompania {
				destino = rutaCompaniaIA(g.clave)
			}
			gt := totalesDe(g.polizas)
			d.linea("| %s | %d | %d | %s | %d | %d | %d |", enlace(g.nombre+" ("+g.clave+")", rel, destino),
				gt.polizas, gt.vigentes, gt.primaVigente.String(), gt.recibos, gt.siniestros, gt.siniestrosAbiertos)
		}
		d.linea("| **Total** | %d | %d | %s | %d | %d | %d |", t.polizas, t.vigentes, t.primaVigente.String(), t.recibos, t.siniestros, t.siniestrosAbiertos)
		d.linea("")
	}
	tablaGrupos("Por compañía", "Compañía (DGS)", w.companias(), true)
	tablaGrupos("Por ramo", "Ramo (código)", w.ramos(), false)

	d.linea("## Siniestros por estado")
	d.linea("")
	d.linea("| Estado | Siniestros |")
	d.linea("|---|---|")
	for _, e := range ordenClaves(sinEstado, []string{"ABIERTO", "EN_TRAMITE", "CERRADO", "RECHAZADO"}) {
		d.linea("| %s | %d |", e, sinEstado[e])
	}
	d.linea("")
	d.linea("Reserva total: %s €. Pagado total: %s €.", reserva.String(), pagado.String())
	d.linea("")
	d.linea("Recibos por año: ver %s.", enlace("resumen/anios.md", rel, "resumen/anios.md"))
	w.out[rel] = d.Bytes()
}

// ordenClaves devuelve las claves de m: primero las de preferidas que estén,
// luego las demás por orden alfabético.
func ordenClaves(m map[string]int, preferidas []string) []string {
	var out []string
	for _, k := range preferidas {
		if _, ok := m[k]; ok {
			out = append(out, k)
		}
	}
	var resto []string
	for k := range m {
		if !slices.Contains(preferidas, k) {
			resto = append(resto, k)
		}
	}
	slices.Sort(resto)
	return append(out, resto...)
}

// cifrasRecibos son las cifras de un conjunto de recibos.
type cifrasRecibos struct {
	n                                       int
	porEstado                               map[string]int
	prima, comision, primaCobrada, primaPdt domain.Importe
}

func (c *cifrasRecibos) sumar(r ports.ReciboIA) {
	if c.porEstado == nil {
		c.porEstado = map[string]int{}
	}
	c.n++
	c.porEstado[r.Estado]++
	if r.Estado == string(domain.ReciboAnulado) {
		return
	}
	suma(r.PrimaTotal, &c.prima)
	suma(r.Comision, &c.comision)
	switch domain.EstadoRecibo(r.Estado) {
	case domain.ReciboCobrado:
		suma(r.PrimaTotal, &c.primaCobrada)
	case domain.ReciboPendiente, domain.ReciboDevuelto:
		suma(r.PrimaTotal, &c.primaPdt)
	}
}

func anioRecibo(r ports.ReciboIA) string {
	if r.FechaEfecto == nil {
		return "sin fecha"
	}
	return strconv.Itoa(r.FechaEfecto.Year())
}

func (w *wikiIA) anios() {
	const rel = "resumen/anios.md"
	total := map[string]*cifrasRecibos{}
	porCia := map[string]map[string]*cifrasRecibos{} // año → DGS → cifras
	nombres := map[string]string{}
	for i := range w.c.Polizas {
		p := &w.c.Polizas[i]
		nombres[p.CompaniaDGS] = limpio(p.CompaniaNombre)
		for _, r := range p.Recibos {
			a := anioRecibo(r)
			if total[a] == nil {
				total[a] = &cifrasRecibos{}
				porCia[a] = map[string]*cifrasRecibos{}
			}
			total[a].sumar(r)
			if porCia[a][p.CompaniaDGS] == nil {
				porCia[a][p.CompaniaDGS] = &cifrasRecibos{}
			}
			porCia[a][p.CompaniaDGS].sumar(r)
		}
	}
	anios := make([]string, 0, len(total))
	for a := range total {
		anios = append(anios, a)
	}
	slices.Sort(anios) // "sin fecha" queda al final

	var d documento
	d.cabecera("tipo", "resumen", "contenido", yamlStr("recibos por año"), "anios", yamlStr(strings.Join(anios, ", ")))
	d.linea("# Recibos por año")
	d.linea("")
	d.linea("**Resumen:** recibos agrupados por el año de su fecha de efecto (%s). Las primas y comisiones no cuentan los recibos anulados; «pendiente» suma los pendientes y los devueltos.",
		strings.Join(anios, ", "))
	d.linea("")
	d.linea("| Año | Recibos | Cobrados | Pendientes | Devueltos | Anulados | Prima total | Prima cobrada | Prima pendiente | Comisión |")
	d.linea("|---|---|---|---|---|---|---|---|---|---|")
	for _, a := range anios {
		c := total[a]
		d.linea("| %s | %d | %d | %d | %d | %d | %s | %s | %s | %s |", a, c.n, c.porEstado["COBRADO"], c.porEstado["PENDIENTE"],
			c.porEstado["DEVUELTO"], c.porEstado["ANULADO"], c.prima.String(), c.primaCobrada.String(), c.primaPdt.String(), c.comision.String())
	}
	d.linea("")
	for _, a := range anios {
		d.linea("## %s por compañía", a)
		d.linea("")
		d.linea("| Compañía | Recibos | Cobrados | Pendientes | Devueltos | Prima total | Comisión |")
		d.linea("|---|---|---|---|---|---|---|")
		dgs := make([]string, 0, len(porCia[a]))
		for k := range porCia[a] {
			dgs = append(dgs, k)
		}
		slices.SortFunc(dgs, func(x, y string) int {
			return cmp.Or(cmp.Compare(strings.ToLower(nombres[x]), strings.ToLower(nombres[y])), cmp.Compare(x, y))
		})
		for _, k := range dgs {
			c := porCia[a][k]
			d.linea("| %s | %d | %d | %d | %d | %s | %s |", enlace(nombres[k]+" ("+k+")", rel, rutaCompaniaIA(k)), c.n,
				c.porEstado["COBRADO"], c.porEstado["PENDIENTE"], c.porEstado["DEVUELTO"], c.prima.String(), c.comision.String())
		}
		d.linea("")
	}
	w.out[rel] = d.Bytes()
}

func (w *wikiIA) vencimientos() {
	const rel = "resumen/vencimientos.md"
	var vig []*ports.PolizaIA
	for _, p := range w.todas() {
		if p.Estado == string(domain.PolizaVigente) {
			vig = append(vig, p)
		}
	}
	slices.SortStableFunc(vig, func(a, b *ports.PolizaIA) int {
		switch {
		case a.FechaVencimiento == nil && b.FechaVencimiento == nil:
			return 0
		case a.FechaVencimiento == nil:
			return 1
		case b.FechaVencimiento == nil:
			return -1
		}
		return a.FechaVencimiento.Compare(*b.FechaVencimiento)
	})
	var d documento
	d.cabecera("tipo", "resumen", "contenido", yamlStr("vencimientos"), "polizas_vigentes", strconv.Itoa(len(vig)))
	d.linea("# Vencimientos de las pólizas vigentes")
	d.linea("")
	d.linea("**Resumen:** pólizas vigentes (%d), de la que vence antes a la que vence después (las que no tienen fecha, al final). Compara con la fecha de hoy para saber cuáles vencen pronto.",
		len(vig))
	d.linea("")
	mes := ""
	for _, p := range vig {
		m := "Sin fecha de vencimiento"
		if p.FechaVencimiento != nil {
			m = p.FechaVencimiento.Format("2006-01")
		}
		if m != mes {
			if mes != "" {
				d.linea("")
			}
			mes = m
			d.linea("## %s", m)
			d.linea("")
			d.linea("| Vencimiento | Póliza | Compañía | Ramo | Tomador | Prima total |")
			d.linea("|---|---|---|---|---|---|")
		}
		cod := w.codPoliza[p.ID]
		tom := "—"
		if id, ok := w.tomadorDe(p); ok {
			tom = w.personaIA(id, rel)
		}
		d.linea("| %s | %s %s | %s | %s | %s | %s |", fechaIA(p.FechaVencimiento), enlace(cod, rel, rutaPolizaIA(cod)),
			celdaIA(referenciaIA(p)), celdaIA(p.CompaniaNombre), celdaIA(p.RamoNombre), tom, importeIA(p.PrimaTotal))
	}
	w.out[rel] = d.Bytes()
}

func (w *wikiIA) recibosPendientes() {
	const rel = "resumen/recibos-pendientes.md"
	type fila struct {
		p *ports.PolizaIA
		r ports.ReciboIA
	}
	var filas []fila
	var pdt, dev domain.Importe
	for _, p := range w.todas() {
		for _, r := range p.Recibos {
			switch domain.EstadoRecibo(r.Estado) {
			case domain.ReciboPendiente:
				suma(r.PrimaTotal, &pdt)
			case domain.ReciboDevuelto:
				suma(r.PrimaTotal, &dev)
			default:
				continue
			}
			filas = append(filas, fila{p, r})
		}
	}
	slices.SortStableFunc(filas, func(a, b fila) int {
		fa, fb := a.r.FechaEfecto, b.r.FechaEfecto
		switch {
		case fa == nil && fb == nil:
			return 0
		case fa == nil:
			return 1
		case fb == nil:
			return -1
		}
		return fa.Compare(*fb)
	})
	var d documento
	d.cabecera("tipo", "resumen", "contenido", yamlStr("recibos pendientes"), "recibos", strconv.Itoa(len(filas)),
		"prima_pendiente", pdt.String(), "prima_devuelta", dev.String())
	d.linea("# Recibos pendientes y devueltos")
	d.linea("")
	d.linea("**Resumen:** %s sin cobrar: pendientes por %s € y devueltos por %s €, por fecha de efecto.",
		plural(len(filas), "recibo", "recibos"), pdt.String(), dev.String())
	d.linea("")
	if len(filas) == 0 {
		d.linea("No hay recibos pendientes ni devueltos.")
	} else {
		d.linea("| Efecto | Recibo | Estado | Póliza | Compañía | Tomador | Prima total |")
		d.linea("|---|---|---|---|---|---|---|")
		for _, f := range filas {
			cod := w.codPoliza[f.p.ID]
			tom := "—"
			if id, ok := w.tomadorDe(f.p); ok {
				tom = w.personaIA(id, rel)
			}
			d.linea("| %s | %s | %s | %s %s | %s | %s | %s |", fechaIA(f.r.FechaEfecto), celdaIA(f.r.Numero), f.r.Estado,
				enlace(cod, rel, rutaPolizaIA(cod)), celdaIA(referenciaIA(f.p)), celdaIA(f.p.CompaniaNombre), tom, importeIA(f.r.PrimaTotal))
		}
	}
	w.out[rel] = d.Bytes()
}

func (w *wikiIA) siniestros() {
	const rel = "resumen/siniestros.md"
	type fila struct {
		p *ports.PolizaIA
		s ports.SiniestroIA
	}
	var filas []fila
	salud := 0
	for _, p := range w.todas() {
		for _, s := range p.Siniestros {
			if p.DatosSalud {
				salud++
				continue
			}
			filas = append(filas, fila{p, s})
		}
	}
	slices.SortStableFunc(filas, func(a, b fila) int {
		fa, fb := a.s.FechaOcurrencia, b.s.FechaOcurrencia
		switch {
		case fa == nil && fb == nil:
			return 0
		case fa == nil:
			return 1
		case fb == nil:
			return -1
		}
		return fb.Compare(*fa) // los más recientes primero
	})
	var d documento
	d.cabecera("tipo", "resumen", "contenido", yamlStr("siniestros"), "siniestros", strconv.Itoa(len(filas)+salud),
		"siniestros_ramos_salud", strconv.Itoa(salud))
	d.linea("# Siniestros")
	d.linea("")
	d.linea("**Resumen:** %s en la cartera, del más reciente al más antiguo. %s de ramos con datos de salud solo se cuentan (sin detalle).",
		plural(len(filas)+salud, "siniestro", "siniestros"), plural(salud, "siniestro", "siniestros"))
	d.linea("")
	if len(filas) > 0 {
		d.linea("| Ocurrencia | Siniestro | Estado | Póliza | Compañía | Ramo | Tomador | Reserva | Pagado |")
		d.linea("|---|---|---|---|---|---|---|---|---|")
		for _, f := range filas {
			cod := w.codPoliza[f.p.ID]
			tom := "—"
			if id, ok := w.tomadorDe(f.p); ok {
				tom = w.personaIA(id, rel)
			}
			d.linea("| %s | %s | %s | %s %s | %s | %s | %s | %s | %s |", fechaIA(f.s.FechaOcurrencia), celdaIA(f.s.Numero), f.s.Estado,
				enlace(cod, rel, rutaPolizaIA(cod)), celdaIA(referenciaIA(f.p)), celdaIA(f.p.CompaniaNombre), celdaIA(f.p.RamoNombre),
				tom, importeIA(f.s.ImporteReserva), importeIA(f.s.ImportePagado))
		}
	}
	w.out[rel] = d.Bytes()
}

// --- índice y AGENTS.md ----------------------------------------------------

func (w *wikiIA) datosAFecha() string {
	if w.datosA.IsZero() {
		return "sin datos"
	}
	return w.datosA.UTC().Format("2006-01-02 15:04 UTC")
}

func (w *wikiIA) indice() {
	const rel = "INDICE.md"
	var d documento
	d.cabecera("tipo", "indice", "datos_a", yamlStr(w.datosAFecha()), "privacidad", yamlStr(string(w.priv)))
	d.linea("# Wiki de cartera de CorreduCloud")
	d.linea("")
	d.linea("**Resumen:** cartera de la correduría a fecha de %s: %s, %s, %s y %s de %s. Lee %s antes de responder.",
		w.datosAFecha(), plural(w.res.Clientes, "cliente", "clientes"), plural(w.res.Polizas, "póliza", "pólizas"),
		plural(w.res.Recibos, "recibo", "recibos"), plural(w.res.Siniestros, "siniestro", "siniestros"),
		plural(w.res.Companias, "compañía", "compañías"), enlace("AGENTS.md", rel, "AGENTS.md"))
	d.linea("")
	d.linea("## Resúmenes (cifras ya calculadas)")
	d.linea("")
	d.linea("- %s: totales y desgloses por compañía, ramo y estado", enlace("Cartera", rel, "resumen/cartera.md"))
	d.linea("- %s: recibos, primas y comisiones por año", enlace("Recibos por año", rel, "resumen/anios.md"))
	d.linea("- %s: pólizas vigentes por fecha de vencimiento", enlace("Vencimientos", rel, "resumen/vencimientos.md"))
	d.linea("- %s: recibos por cobrar", enlace("Recibos pendientes y devueltos", rel, "resumen/recibos-pendientes.md"))
	d.linea("- %s: siniestros por fecha", enlace("Siniestros", rel, "resumen/siniestros.md"))
	d.linea("")
	d.linea("## Fichas")
	d.linea("")
	d.linea("- %s (%d)", enlace("Compañías", rel, "companias/INDICE.md"), w.res.Companias)
	d.linea("- %s (%d)", enlace("Ramos", rel, "ramos/INDICE.md"), w.res.Ramos)
	d.linea("- %s (%d)", enlace("Clientes", rel, "clientes/INDICE.md"), w.res.Clientes)
	d.linea("- %s (%d)", enlace("Pólizas", rel, "polizas/INDICE.md"), w.res.Polizas)
	d.linea("")
	d.linea("## Referencia")
	d.linea("")
	d.linea("- %s: estados, roles, tipos y términos", enlace("Glosario", rel, "glosario.md"))
	d.linea("- %s: cómo usar esta wiki y reglas de protección de datos", enlace("AGENTS.md", rel, "AGENTS.md"))
	w.out[rel] = d.Bytes()
}

func (w *wikiIA) agents() {
	vigentes := 0
	for _, p := range w.c.Polizas {
		if p.Estado == string(domain.PolizaVigente) {
			vigentes++
		}
	}
	reglas := []string{
		"No hay IBAN, cuentas ni datos bancarios, ni los ficheros EIAC originales, ni los adjuntos de los siniestros.",
		"Las descripciones de los siniestros y los mensajes con las compañías no se incluyen (pueden tener datos de salud o de terceros).",
		"No hay descripción del riesgo de ninguna póliza (puede llevar direcciones o matrículas).",
		"En los ramos con datos de salud no hay producto ni ninguna información de siniestros por póliza; en los resúmenes solo cuentan en los totales.",
		"Las personas jurídicas aparecen con su nombre y su CIF completos: no son datos personales.",
	}
	if w.seudonimizada() {
		reglas = append(reglas,
			"Las personas físicas están **seudonimizadas**: solo aparecen por su código `CLI-…`, sin nombre, documento, contactos ni fecha de nacimiento.",
			"De su domicilio solo consta la provincia.")
	} else {
		reglas = append(reglas,
			"De las personas físicas consta el nombre, pero el DNI/NIE está enmascarado (solo cuatro cifras, al estilo de la AEPD: `***4567**`).",
			"Teléfonos y emails, enmascarados (`******789`, `m***@example.com`). Del domicilio solo constan población y provincia, sin calle ni código postal.",
			"De la fecha de nacimiento solo consta el año.")
	}
	datos := struct {
		DatosA, Privacidad                                                 string
		Seudonimizada                                                      bool
		Clientes, Polizas, Vigentes, Recibos, Siniestros, Companias, Ramos int
		Reglas                                                             []string
	}{
		DatosA: w.datosAFecha(), Privacidad: string(w.priv), Seudonimizada: w.seudonimizada(),
		Clientes: w.res.Clientes, Polizas: w.res.Polizas, Vigentes: vigentes, Recibos: w.res.Recibos,
		Siniestros: w.res.Siniestros, Companias: w.res.Companias, Ramos: w.res.Ramos, Reglas: reglas,
	}
	var b bytes.Buffer
	if err := tmplAgentsIA.Execute(&b, datos); err != nil {
		panic(err) // plantilla embebida: un error es un fallo de programación
	}
	w.out["AGENTS.md"] = b.Bytes()
}
