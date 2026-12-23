package render

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"gopkg.in/yaml.v3"
)

// Paneles de Obsidian (Bases, ficheros .base) en la versión Markdown puro
// (ADR 0004): cada panel se evalúa sobre las propiedades de las notas del
// vault y se publica como una nota con tablas Markdown, una por vista (o por
// grupo), con sus resúmenes (sumas, recuentos…) y enlaces relativos a las
// notas. Es una foto a la fecha de la exportación: today() es ese día.

// NotaPanel son las propiedades de una nota, lo que filtran los paneles.
type NotaPanel struct {
	Ruta   string              // relativa a la raíz del vault, con ".md"
	props  map[string]any      // valores tipados (texto, número, booleano, valorFecha, lista)
	textos map[string][]string // texto original de cada valor, para mostrarlo
}

// LeerNotaPanel lee las propiedades (front matter) de una nota. Unas
// propiedades que no son YAML válido cuentan como ninguna, como en Obsidian.
func LeerNotaPanel(ruta string, contenido []byte, loc *time.Location) NotaPanel {
	n := NotaPanel{Ruta: ruta, props: map[string]any{}, textos: map[string][]string{}}
	fm, ok := frontMatter(strings.ReplaceAll(string(contenido), "\r\n", "\n"))
	if !ok {
		return n
	}
	var doc yaml.Node
	if yaml.Unmarshal([]byte(fm), &doc) != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return n
	}
	m := doc.Content[0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		clave, v := m.Content[i].Value, m.Content[i+1]
		switch v.Kind {
		case yaml.ScalarNode:
			val := escalar(v, loc)
			n.props[clave] = val
			if val != nil {
				n.textos[clave] = []string{v.Value}
			}
		case yaml.SequenceNode:
			lista := []any{}
			var textos []string
			for _, e := range v.Content {
				if e.Kind != yaml.ScalarNode {
					continue
				}
				if val := escalar(e, loc); val != nil {
					lista = append(lista, val)
					textos = append(textos, e.Value)
				}
			}
			n.props[clave], n.textos[clave] = lista, textos
		}
	}
	return n
}

func escalar(n *yaml.Node, loc *time.Location) any {
	switch n.ShortTag() {
	case "!!null":
		return nil
	case "!!bool":
		var b bool
		if n.Decode(&b) == nil {
			return b
		}
	case "!!int", "!!float":
		var f float64
		if n.Decode(&f) == nil {
			return f
		}
	case "!!timestamp":
		if f, ok := leerFecha(n.Value, loc); ok {
			return f
		}
	}
	return n.Value
}

func (n *NotaPanel) campoFichero(campo string) (any, error) {
	switch campo {
	case "name":
		return path.Base(n.Ruta), nil
	case "basename":
		return strings.TrimSuffix(path.Base(n.Ruta), path.Ext(n.Ruta)), nil
	case "path":
		return n.Ruta, nil
	case "folder":
		if d := path.Dir(n.Ruta); d != "." {
			return d, nil
		}
		return "/", nil
	case "ext":
		return strings.TrimPrefix(path.Ext(n.Ruta), "."), nil
	}
	return nil, fmt.Errorf("file.%s no soportado", campo)
}

// RutaPanel es la nota Markdown que sustituye a un panel .base.
func RutaPanel(base string) string {
	return strings.TrimSuffix(base, path.Ext(base)) + ".md"
}

// ResumenPanel cuenta lo hecho al convertir un panel.
type ResumenPanel struct {
	Vistas, Filas        int
	Enlaces, SinResolver int
	Avisos               []string // vistas o expresiones que no se pudieron evaluar
}

// Definición de un .base (lo que se usa).
type baseDef struct {
	Filters    *filtroBase       `yaml:"filters"`
	Formulas   map[string]string `yaml:"formulas"`
	Properties map[string]struct {
		DisplayName string `yaml:"displayName"`
	} `yaml:"properties"`
	Views []vistaDef `yaml:"views"`
}

type vistaDef struct {
	Type      string            `yaml:"type"`
	Name      string            `yaml:"name"`
	Filters   *filtroBase       `yaml:"filters"`
	GroupBy   *criterio         `yaml:"groupBy"`
	Order     []string          `yaml:"order"`
	Sort      []criterio        `yaml:"sort"`
	Summaries map[string]string `yaml:"summaries"`
	Limit     int               `yaml:"limit"`
}

type criterio struct {
	Property  string `yaml:"property"`
	Direction string `yaml:"direction"`
}

// filtroBase: una expresión o and/or/not de filtros.
type filtroBase struct {
	op    string // "", "and", "or", "not"
	expr  string
	hijos []filtroBase
	nodo  nodo
}

func (f *filtroBase) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		f.expr = strings.TrimSpace(n.Value)
		if f.expr == "" {
			return errors.New("filtro vacío")
		}
		return nil
	case yaml.MappingNode:
		if len(n.Content) == 0 { // filters: {} → sin filtro
			f.op = "and"
			return nil
		}
		if len(n.Content) != 2 {
			return errors.New("un filtro debe tener una sola clave (and, or o not)")
		}
		f.op = n.Content[0].Value
		if f.op != "and" && f.op != "or" && f.op != "not" {
			return fmt.Errorf("filtro %q no soportado (and, or, not)", f.op)
		}
		lista := n.Content[1]
		if lista.Kind != yaml.SequenceNode {
			return fmt.Errorf("%s: se esperaba una lista", f.op)
		}
		for _, h := range lista.Content {
			var hijo filtroBase
			if err := h.Decode(&hijo); err != nil {
				return err
			}
			f.hijos = append(f.hijos, hijo)
		}
		return nil
	}
	return errors.New("filtro no válido")
}

func (f *filtroBase) compilar() error {
	if f == nil {
		return nil
	}
	if f.op == "" {
		n, err := compilarExpr(f.expr)
		f.nodo = n
		return err
	}
	for i := range f.hijos {
		if err := f.hijos[i].compilar(); err != nil {
			return err
		}
	}
	return nil
}

func (f *filtroBase) cumple(c *ctxEval) (bool, error) {
	if f == nil {
		return true, nil
	}
	switch f.op {
	case "":
		v, err := f.nodo.eval(c)
		return verdadero(v), err
	case "and":
		for i := range f.hijos {
			if ok, err := f.hijos[i].cumple(c); err != nil || !ok {
				return false, err
			}
		}
		return true, nil
	case "or":
		for i := range f.hijos {
			if ok, err := f.hijos[i].cumple(c); err != nil || ok {
				return ok, err
			}
		}
		return false, nil
	}
	for i := range f.hijos { // not: ninguno
		if ok, err := f.hijos[i].cumple(c); err != nil || ok {
			return false, err
		}
	}
	return true, nil
}

func (f *filtroBase) describir(b *bytes.Buffer, sangria string) {
	switch f.op {
	case "":
		fmt.Fprintf(b, "%s- %s\n", sangria, codigoEnLinea(f.expr))
		return
	case "and":
		fmt.Fprintf(b, "%s- Todas estas:\n", sangria)
	case "or":
		fmt.Fprintf(b, "%s- Alguna de estas:\n", sangria)
	default:
		fmt.Fprintf(b, "%s- Ninguna de estas:\n", sangria)
	}
	for i := range f.hijos {
		f.hijos[i].describir(b, sangria+"  ")
	}
}

// codigoEnLinea envuelve s en comillas invertidas que no choquen con las suyas.
func codigoEnLinea(s string) string {
	valla := "`"
	for strings.Contains(s, valla) {
		valla += "`"
	}
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") {
		return valla + " " + s + " " + valla
	}
	return valla + s + valla
}

// panel es un .base preparado para evaluar.
type panel struct {
	def      baseDef
	ruta     string // el .base
	rutaMD   string // la nota que se escribe (el índice o una parte)
	cfg      ConfigPanel
	partes   []ParteMarkdown
	resolver ResolverNota
	hoy      time.Time
	formulas map[string]nodo
	columnas map[string]nodo // expresión de cada columna que no es una propiedad simple
	col      *collate.Collator
	res      *ResumenPanel
	avisos   map[string]bool
}

var rePropSimple = regexp.MustCompile(`^(?:note\.)?([\p{L}_][\p{L}\p{N}_ -]*)$`)

// PanelMarkdown convierte un panel .base (ruta relativa a la raíz del vault)
// en una nota Markdown con los datos de notas. ahora es el today() de las
// expresiones; la nota no lleva la fecha (ADR 0009: un panel sin cambios en
// sus datos no se reescribe cada día). Ver PanelMarkdownPartido.
func PanelMarkdown(ruta string, contenido []byte, notas []NotaPanel, resolver ResolverNota, ahora time.Time) ([]byte, ResumenPanel) {
	md, _, res := PanelMarkdownPartido(ruta, contenido, notas, resolver, ahora, ConfigPanel{})
	return md, res
}

// PanelMarkdownPartido es PanelMarkdown con las vistas de cfg partidas en
// ficheros (ParticionPanel): devuelve la nota índice y las partes.
func PanelMarkdownPartido(ruta string, contenido []byte, notas []NotaPanel, resolver ResolverNota, ahora time.Time, cfg ConfigPanel) ([]byte, []ParteMarkdown, ResumenPanel) {
	var res ResumenPanel
	p := &panel{ruta: ruta, rutaMD: RutaPanel(ruta), cfg: cfg, resolver: resolver, hoy: ahora, res: &res,
		formulas: map[string]nodo{}, columnas: map[string]nodo{}, avisos: map[string]bool{},
		col: collate.New(language.Spanish, collate.IgnoreCase)}

	var b bytes.Buffer
	nombre := strings.TrimSuffix(path.Base(ruta), path.Ext(ruta))
	fmt.Fprintf(&b, "# %s\n\n", escapeTexto.Replace(nombre))
	fmt.Fprintf(&b, "> **Información.** Panel de Obsidian (%s) convertido a tablas con los datos de la última publicación (%s). Se regenera en cada publicación: no lo edites.\n\n",
		codigoEnLinea(ruta), "["+NotaActualizacion+"]("+RutaRelativa(path.Dir(p.rutaMD), RutaActualizacion)+")")
	if c := comentariosIniciales(string(contenido)); c != "" {
		b.WriteString(c + "\n\n")
	}

	err := yaml.Unmarshal(contenido, &p.def)
	if err == nil {
		err = p.compilar()
	}
	if err != nil {
		p.avisar(&b, fmt.Sprintf("el panel no se puede convertir: %v", err))
		return b.Bytes(), nil, res
	}
	if p.def.Filters != nil {
		b.WriteString("**Filtro del panel:**\n\n")
		p.def.Filters.describir(&b, "")
		b.WriteString("\n")
	}
	if len(p.def.Views) == 0 {
		b.WriteString("El panel no tiene vistas.\n")
	}
	for i := range p.def.Views {
		p.vista(&b, &p.def.Views[i], notas)
	}
	return append(bytes.TrimRight(b.Bytes(), "\n"), '\n'), p.partes, res
}

// avisar deja constancia en la nota y en el resumen.
func (p *panel) avisar(b *bytes.Buffer, msg string) {
	msg = strings.Join(strings.Fields(msg), " ") // un solo párrafo de la cita
	fmt.Fprintf(b, "> **Aviso.** %s\n\n", escapeTexto.Replace(msg))
	p.res.Avisos = append(p.res.Avisos, msg)
}

func (p *panel) compilar() error {
	for _, k := range clavesOrdenadas(p.def.Formulas) {
		n, err := compilarExpr(p.def.Formulas[k])
		if err != nil {
			return fmt.Errorf("fórmula %s: %w", k, err)
		}
		p.formulas[k] = n
	}
	if err := p.def.Filters.compilar(); err != nil {
		return err
	}
	for i := range p.def.Views {
		v := &p.def.Views[i]
		if err := v.Filters.compilar(); err != nil {
			return fmt.Errorf("vista %q: %w", v.Name, err)
		}
		props := append([]string{}, v.Order...)
		for _, s := range v.Sort {
			props = append(props, s.Property)
		}
		if v.GroupBy != nil {
			props = append(props, v.GroupBy.Property)
		}
		props = append(props, clavesOrdenadas(v.Summaries)...)
		for _, prop := range props {
			if _, ok := p.columnas[prop]; ok || rePropSimple.MatchString(prop) {
				continue
			}
			n, err := compilarExpr(prop)
			if err != nil {
				return fmt.Errorf("vista %q: %w", v.Name, err)
			}
			p.columnas[prop] = n
		}
	}
	return nil
}

func (p *panel) ctx(n *NotaPanel) *ctxEval {
	return &ctxEval{nota: n, formulas: p.formulas, enCurso: map[string]bool{}, hoy: p.hoy}
}

// valor de una propiedad de la vista para una nota.
func (p *panel) valor(n *NotaPanel, prop string) (any, error) {
	if m := rePropSimple.FindStringSubmatch(prop); m != nil {
		return n.props[m[1]], nil
	}
	return p.columnas[prop].eval(p.ctx(n))
}

func (p *panel) vista(b *bytes.Buffer, v *vistaDef, notas []NotaPanel) {
	p.res.Vistas++
	titulo := v.Name
	if titulo == "" {
		titulo = fmt.Sprintf("Vista %d", p.res.Vistas)
	}
	if slices.Contains(p.cfg.Omitir, v.Name) {
		fmt.Fprintf(b, "## %s\n\nEsta vista depende de la fecha de hoy y cambiaría cada día: solo está en Obsidian. Aquí, las demás vistas tienen los mismos datos partidos por periodo.\n\n",
			escapeTexto.Replace(titulo))
		return
	}
	// Filas: las notas que cumplen el filtro del panel y el de la vista.
	// Una nota cuyo filtro no se puede evaluar (un dato con otro tipo) no
	// cumple, como en Obsidian, pero queda constancia: no tumba la vista.
	var filas []*NotaPanel
	var errEval error
	excluidas := 0
	for i := range notas {
		n := &notas[i]
		c := p.ctx(n)
		ok, err := p.def.Filters.cumple(c)
		if err == nil && ok {
			ok, err = v.Filters.cumple(c)
		}
		if err != nil {
			if errEval == nil {
				errEval = fmt.Errorf("%s: %w", n.Ruta, err)
			}
			excluidas++
			continue
		}
		if ok {
			filas = append(filas, n)
		}
	}
	defer func() {
		if errEval != nil {
			p.avisar(b, fmt.Sprintf("en la vista %q, %d notas no se pudieron evaluar y no aparecen (la primera, %v)",
				titulo, excluidas, errEval))
		}
	}()
	if err := p.ordenar(filas, v.Sort); err != nil {
		fmt.Fprintf(b, "## %s\n\n", escapeTexto.Replace(titulo))
		p.avisar(b, fmt.Sprintf("la vista %q no se puede ordenar: %v", titulo, err))
		return
	}
	if v.Limit > 0 && len(filas) > v.Limit {
		filas = filas[:v.Limit]
	}
	p.res.Filas += len(filas)

	fmt.Fprintf(b, "## %s (%d)\n\n", escapeTexto.Replace(titulo), len(filas))
	if v.Type != "" && v.Type != "table" {
		fmt.Fprintf(b, "Vista de tipo %s en Obsidian; aquí, como tabla.\n\n", codigoEnLinea(v.Type))
	}
	if v.Filters != nil {
		b.WriteString("**Filtro de la vista:**\n\n")
		v.Filters.describir(b, "")
		b.WriteString("\n")
	}
	columnas := v.Order
	if len(columnas) == 0 {
		columnas = []string{"file.name"}
	}
	resumenes := p.resumenes(v, columnas)
	if part, ok := p.cfg.particion(v.Name); ok {
		p.vistaPartida(b, part, titulo, filas, columnas, resumenes)
		return
	}
	if len(filas) == 0 {
		b.WriteString("Sin resultados.\n\n")
		return
	}
	if v.GroupBy == nil {
		p.tabla(b, filas, columnas, resumenes)
		return
	}

	// Agrupada: resumen por grupo y una tabla por grupo.
	grupos, err := p.agrupar(filas, *v.GroupBy)
	if err != nil {
		p.avisar(b, fmt.Sprintf("la vista %q no se puede agrupar: %v", titulo, err))
		return
	}
	fmt.Fprintf(b, "### Resumen por %s\n\n", minusculaInicial(p.tituloColumna(v.GroupBy.Property)))
	cab := []string{p.tituloColumna(v.GroupBy.Property), "Notas"}
	alin := []string{"---", "---:"}
	for _, r := range resumenes {
		cab = append(cab, nombreResumen(r.fn)+" de "+minusculaInicial(p.tituloColumna(r.prop)))
		alin = append(alin, "---:")
	}
	b.WriteString("| " + strings.Join(cab, " | ") + " |\n|" + strings.Join(alin, "|") + "|\n")
	for _, g := range grupos {
		fila := []string{p.celdaValor(g.valor, g.filas[0], v.GroupBy.Property), strconv.Itoa(len(g.filas))}
		for _, r := range resumenes {
			fila = append(fila, p.resumir(g.filas, r))
		}
		b.WriteString("| " + strings.Join(fila, " | ") + " |\n")
	}
	total := []string{"**Total**", "**" + strconv.Itoa(len(filas)) + "**"}
	for _, r := range resumenes {
		total = append(total, "**"+p.resumir(filas, r)+"**")
	}
	b.WriteString("| " + strings.Join(total, " | ") + " |\n\n")
	for _, g := range grupos {
		fmt.Fprintf(b, "### %s (%d)\n\n", escapeTexto.Replace(textoPlano(g.valor)), len(g.filas))
		p.tabla(b, g.filas, columnas, resumenes)
	}
}

type resumenDef struct{ prop, fn string }

// resumenes de la vista, en el orden de las columnas y luego el resto.
func (p *panel) resumenes(v *vistaDef, columnas []string) []resumenDef {
	var out []resumenDef
	usados := map[string]bool{}
	for _, c := range columnas {
		for _, k := range clavesOrdenadas(v.Summaries) {
			if !usados[k] && idProp(k) == idProp(c) {
				out = append(out, resumenDef{c, v.Summaries[k]})
				usados[k] = true
			}
		}
	}
	var resto []string
	for k := range v.Summaries {
		if !usados[k] {
			resto = append(resto, k)
		}
	}
	sort.Strings(resto)
	for _, k := range resto {
		out = append(out, resumenDef{k, v.Summaries[k]})
	}
	return out
}

// idProp: "note.x" y "x" son la misma propiedad.
func idProp(s string) string {
	if m := rePropSimple.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return s
}

func (p *panel) tabla(b *bytes.Buffer, filas []*NotaPanel, columnas []string, resumenes []resumenDef) {
	cab := make([]string, len(columnas))
	alin := make([]string, len(columnas))
	for i, c := range columnas {
		cab[i] = p.tituloColumna(c)
		alin[i] = "---"
		if p.numerica(filas, c) {
			alin[i] = "---:"
		}
	}
	b.WriteString("| " + strings.Join(cab, " | ") + " |\n|" + strings.Join(alin, "|") + "|\n")
	for _, n := range filas {
		celdas := make([]string, len(columnas))
		for i, c := range columnas {
			celdas[i] = p.celda(n, c)
		}
		b.WriteString("| " + strings.Join(celdas, " | ") + " |\n")
	}
	if len(resumenes) > 0 {
		celdas := make([]string, len(columnas))
		var fuera []string
		for _, r := range resumenes {
			i := indiceColumna(columnas, r.prop)
			txt := nombreResumen(r.fn) + ": " + p.resumir(filas, r)
			if i < 0 {
				fuera = append(fuera, p.tituloColumna(r.prop)+" · "+txt)
				continue
			}
			if celdas[i] != "" {
				celdas[i] += "; "
			}
			celdas[i] += "**" + txt + "**"
		}
		if celdas[0] == "" {
			celdas[0] = "**Resumen**"
		}
		b.WriteString("| " + strings.Join(celdas, " | ") + " |\n")
		b.WriteString("\n")
		for _, f := range fuera {
			b.WriteString("**" + escapeTexto.Replace(f) + "**\n\n")
		}
		return
	}
	b.WriteString("\n")
}

func indiceColumna(columnas []string, prop string) int {
	for i, c := range columnas {
		if idProp(c) == idProp(prop) {
			return i
		}
	}
	return -1
}

// numerica: todos los valores presentes de la columna son números.
func (p *panel) numerica(filas []*NotaPanel, prop string) bool {
	hay := false
	for _, n := range filas {
		v, err := p.valor(n, prop)
		if err != nil {
			return false
		}
		switch v.(type) {
		case nil:
		case float64:
			hay = true
		default:
			return false
		}
	}
	return hay
}

func (p *panel) tituloColumna(prop string) string {
	for _, k := range []string{prop, "note." + idProp(prop), idProp(prop)} {
		if d := p.def.Properties[k].DisplayName; d != "" {
			return escapeTexto.Replace(d)
		}
	}
	nombre := prop
	switch {
	case prop == "file.name" || prop == "file.basename":
		return "Nombre"
	case strings.HasPrefix(prop, "file."), strings.HasPrefix(prop, "formula."):
		nombre = prop[strings.IndexByte(prop, '.')+1:]
	case rePropSimple.MatchString(prop):
		nombre = idProp(prop)
		if t, ok := titulosPropiedad[nombre]; ok {
			return t
		}
	}
	nombre = strings.ReplaceAll(nombre, "_", " ")
	r, tam := utf8.DecodeRuneInString(nombre)
	return escapeTexto.Replace(string(unicode.ToUpper(r)) + nombre[tam:])
}

// titulosPropiedad: los nombres de las propiedades de las notas de
// CorreduCloud, que van sin tildes, como títulos de columna.
var titulosPropiedad = map[string]string{
	"compania": "Compañía", "compania_nota": "Compañía", "compania_dgs": "Compañía (DGS)",
	"num_polizas": "Pólizas", "polizas_vigentes": "Pólizas vigentes", "prima_vigente": "Prima vigente", "comision": "Comisión",
	"poliza": "Póliza", "numero_poliza": "Número de póliza", "numero_recibo": "Número de recibo",
	"fecha_efecto": "Fecha de efecto", "fecha_efecto_inicial": "Fecha de efecto inicial",
	"fecha_vencimiento": "Fecha de vencimiento", "fecha_ocurrencia": "Fecha de ocurrencia",
	"importe_reserva": "Importe de reserva", "tipo_persona": "Tipo de persona",
	"grupo_ramo": "Grupo de ramo", "ccaa": "CCAA", "telefono": "Teléfono", "direccion": "Dirección",
	"version_eiac": "Versión EIAC", "tipo_mensaje": "Tipo de mensaje", "registros_total": "Registros",
	"registros_ok": "Registros correctos", "nueva_produccion": "Nueva producción",
}

// minusculaInicial pone en minúscula la primera letra salvo en siglas.
func minusculaInicial(s string) string {
	if s == "" {
		return s
	}
	r, tam := utf8.DecodeRuneInString(s)
	if r2, _ := utf8.DecodeRuneInString(s[tam:]); unicode.IsUpper(r2) {
		return s
	}
	return string(unicode.ToLower(r)) + s[tam:]
}

// celda: el valor de prop para la nota, como Markdown de tabla.
func (p *panel) celda(n *NotaPanel, prop string) string {
	if prop == "file.name" || prop == "file.basename" {
		p.res.Enlaces++
		return "[" + escapeTexto.Replace(strings.TrimSuffix(path.Base(n.Ruta), ".md")) + "](" +
			RutaRelativa(path.Dir(p.rutaMD), n.Ruta) + ")"
	}
	if m := rePropSimple.FindStringSubmatch(prop); m != nil {
		val, textos := n.props[m[1]], n.textos[m[1]]
		lista, esLista := val.([]any)
		if !esLista {
			lista = []any{val}
		}
		partes := make([]string, 0, len(textos))
		for i, t := range textos {
			if i < len(lista) {
				switch lista[i].(type) {
				case bool:
					t = formatoValor(lista[i])
				case string:
					partes = append(partes, p.celdaTexto(t))
					continue
				}
			}
			partes = append(partes, escapeTexto.Replace(t))
		}
		return strings.Join(partes, ", ")
	}
	v, err := p.valor(n, prop)
	if err != nil {
		p.avisoUnico(fmt.Sprintf("columna %s: %v", prop, err))
		return "(error)"
	}
	return p.celdaValor(v, n, prop)
}

// celdaValor escribe un valor calculado (o el de un grupo).
func (p *panel) celdaValor(v any, n *NotaPanel, prop string) string {
	if v == nil {
		return "(sin valor)"
	}
	if (prop == "file.name" || prop == "file.basename") && n != nil {
		return p.celda(n, prop)
	}
	return p.celdaTexto(formatoValor(v))
}

func (p *panel) avisoUnico(msg string) {
	if !p.avisos[msg] {
		p.avisos[msg] = true
		p.res.Avisos = append(p.res.Avisos, msg)
	}
}

// celdaTexto: texto con [[wikilinks]] convertidos y el resto escapado.
func (p *panel) celdaTexto(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	var out strings.Builder
	r := ResumenMarkdownPuro{}
	ult := 0
	for _, m := range reWikilink.FindAllStringIndex(s, -1) {
		out.WriteString(escapeTexto.Replace(s[ult:m[0]]))
		out.WriteString(convertirEnlaces(s[m[0]:m[1]], p.rutaMD, p.resolver, &r))
		ult = m[1]
	}
	out.WriteString(escapeTexto.Replace(s[ult:]))
	p.res.Enlaces += r.Enlaces
	p.res.SinResolver += r.SinResolver
	return out.String()
}

// clavesOrdenadas: para que la salida no dependa del orden de los mapas.
func clavesOrdenadas(m map[string]string) []string {
	claves := make([]string, 0, len(m))
	for k := range m {
		claves = append(claves, k)
	}
	sort.Strings(claves)
	return claves
}

// textoPlano de un valor para un encabezado (en una línea): los wikilinks,
// por su nombre.
func textoPlano(v any) string {
	if v == nil {
		return "(sin valor)"
	}
	s := strings.Join(strings.Fields(formatoValor(v)), " ")
	return reWikilink.ReplaceAllStringFunc(s, func(m string) string {
		d, alias := partirWikilink(reWikilink.FindStringSubmatch(m)[2])
		if alias != "" {
			return alias
		}
		return path.Base(d)
	})
}

// cmpValores ordena dos valores: los ausentes al final, los textos con la
// colación española y, entre tipos distintos, por su texto.
func (p *panel) cmpValores(a, b any) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	}
	sa, okA := a.(string)
	sb, okB := b.(string)
	if okA && okB {
		return p.col.CompareString(textoPlano(sa), textoPlano(sb))
	}
	if c, ok := comparar(a, b); ok {
		return c
	}
	if ba, ok := a.(bool); ok {
		if bb, ok := b.(bool); ok {
			switch {
			case ba == bb:
				return 0
			case !ba:
				return -1
			}
			return 1
		}
	}
	return p.col.CompareString(textoPlano(a), textoPlano(b))
}

func descendente(dir string) bool { return strings.EqualFold(dir, "DESC") }

func (p *panel) ordenar(filas []*NotaPanel, criterios []criterio) error {
	claves := make(map[*NotaPanel][]any, len(filas))
	for _, n := range filas {
		vals := make([]any, len(criterios))
		for i, c := range criterios {
			v, err := p.valor(n, c.Property)
			if err != nil {
				return err
			}
			vals[i] = v
		}
		claves[n] = vals
	}
	sort.SliceStable(filas, func(i, j int) bool {
		a, b := claves[filas[i]], claves[filas[j]]
		for k, c := range criterios {
			cmp := p.cmpValores(a[k], b[k])
			if cmp != 0 && a[k] != nil && b[k] != nil && descendente(c.Direction) {
				cmp = -cmp
			}
			if cmp != 0 {
				return cmp < 0
			}
		}
		return filas[i].Ruta < filas[j].Ruta
	})
	return nil
}

type grupo struct {
	valor any
	filas []*NotaPanel
}

func (p *panel) agrupar(filas []*NotaPanel, por criterio) ([]grupo, error) {
	var grupos []grupo
	indice := map[string]int{}
	for _, n := range filas {
		v, err := p.valor(n, por.Property)
		if err != nil {
			return nil, err
		}
		if l, ok := v.([]any); ok && len(l) == 0 {
			v = nil
		}
		clave := "\x00"
		if v != nil {
			clave = tipoDe(v) + "\x00" + formatoValor(v)
		}
		i, ok := indice[clave]
		if !ok {
			i = len(grupos)
			indice[clave] = i
			grupos = append(grupos, grupo{valor: v})
		}
		grupos[i].filas = append(grupos[i].filas, n)
	}
	sort.SliceStable(grupos, func(i, j int) bool {
		a, b := grupos[i].valor, grupos[j].valor
		cmp := p.cmpValores(a, b)
		if a != nil && b != nil && descendente(por.Direction) {
			cmp = -cmp
		}
		return cmp < 0
	})
	return grupos, nil
}

var nombresResumen = map[string]string{
	"sum": "Suma", "average": "Media", "min": "Mínimo", "max": "Máximo", "median": "Mediana",
	"range": "Rango", "stddev": "Desviación típica", "filled": "Con valor", "empty": "Vacías",
	"unique": "Distintos", "checked": "Marcadas", "unchecked": "Sin marcar",
	"earliest": "Primera", "latest": "Última",
}

func nombreResumen(fn string) string {
	if n := nombresResumen[strings.ToLower(fn)]; n != "" {
		return n
	}
	return escapeTexto.Replace(fn)
}

// resumir calcula un resumen de Bases sobre las filas.
func (p *panel) resumir(filas []*NotaPanel, r resumenDef) string {
	var nums []float64
	var fechas []valorFecha
	llenos, vacios, marcadas, sinMarcar := 0, 0, 0, 0
	distintos := map[string]bool{}
	decimales := 0
	for _, n := range filas {
		v, err := p.valor(n, r.prop)
		if err != nil {
			p.avisoUnico(fmt.Sprintf("resumen de %s: %v", r.prop, err))
			return "(error)"
		}
		if v == nil || v == "" {
			vacios++
			continue
		}
		if l, ok := v.([]any); ok && len(l) == 0 {
			vacios++
			continue
		}
		llenos++
		distintos[tipoDe(v)+"\x00"+formatoValor(v)] = true
		switch x := v.(type) {
		case float64:
			nums = append(nums, x)
			if t := n.textos[idProp(r.prop)]; len(t) == 1 {
				if i := strings.IndexByte(t[0], '.'); i >= 0 {
					decimales = max(decimales, len(t[0])-i-1)
				}
			} else if x != math.Trunc(x) {
				decimales = max(decimales, 2)
			}
		case valorFecha:
			fechas = append(fechas, x)
		case bool:
			if x {
				marcadas++
			} else {
				sinMarcar++
			}
		}
	}
	num := func(f float64, d int) string { return strconv.FormatFloat(f, 'f', d, 64) }
	switch strings.ToLower(r.fn) {
	case "filled":
		return strconv.Itoa(llenos)
	case "empty":
		return strconv.Itoa(vacios)
	case "unique":
		return strconv.Itoa(len(distintos))
	case "checked":
		return strconv.Itoa(marcadas)
	case "unchecked":
		return strconv.Itoa(sinMarcar)
	case "earliest", "latest":
		if len(fechas) == 0 {
			return ""
		}
		mejor := fechas[0]
		for _, f := range fechas[1:] {
			if (strings.EqualFold(r.fn, "earliest") && f.t.Before(mejor.t)) ||
				(strings.EqualFold(r.fn, "latest") && f.t.After(mejor.t)) {
				mejor = f
			}
		}
		return formatoValor(mejor)
	}
	if len(nums) == 0 {
		return ""
	}
	sort.Float64s(nums)
	suma := 0.0
	for _, x := range nums {
		suma += x
	}
	media := suma / float64(len(nums))
	switch strings.ToLower(r.fn) {
	case "sum":
		return num(suma, decimales)
	case "average":
		return num(media, max(decimales, 2))
	case "min":
		return num(nums[0], decimales)
	case "max":
		return num(nums[len(nums)-1], decimales)
	case "range":
		return num(nums[len(nums)-1]-nums[0], decimales)
	case "median":
		m := len(nums) / 2
		if len(nums)%2 == 0 {
			return num((nums[m-1]+nums[m])/2, max(decimales, 2))
		}
		return num(nums[m], decimales)
	case "stddev":
		v := 0.0
		for _, x := range nums {
			v += (x - media) * (x - media)
		}
		return num(math.Sqrt(v/float64(len(nums))), max(decimales, 2))
	}
	p.avisoUnico(fmt.Sprintf("resumen %q no soportado", r.fn))
	return "(no soportado)"
}

// comentariosIniciales: las líneas "# …" con que empieza el .base, que
// explican el panel (p. ej. qué casilla de la DGSFP calcula).
func comentariosIniciales(s string) string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(l)
		if !strings.HasPrefix(t, "#") {
			break
		}
		out = append(out, strings.TrimSpace(strings.TrimLeft(t, "#")))
	}
	return escapeTexto.Replace(strings.TrimSpace(strings.Join(out, " ")))
}
