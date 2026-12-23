package render

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Evaluador del lenguaje de expresiones de Obsidian Bases, lo que usan los
// paneles del vault y algo más: propiedades (note.x, x, file.name,
// formula.x), literales, ! && || == != < <= > >= + - * / %, fechas
// (today(), now(), date("…"), .year, .month, .day, fecha ± "60d") y los
// métodos de texto y listas habituales (contains, startsWith, endsWith,
// isEmpty, lower, upper, trim, length). Lo que no reconoce es un error: el
// panel lo avisa en vez de mostrar datos que Obsidian no mostraría.

// valorFecha es un valor de fecha (conHora false: solo el día, en hora local).
type valorFecha struct {
	t       time.Time
	conHora bool
}

// objetos raíz de las propiedades.
type (
	objFile    struct{}
	objNote    struct{}
	objFormula struct{}
)

type tokTipo int

const (
	tokFin tokTipo = iota
	tokIdent
	tokNum
	tokCad
	tokOp
)

type token struct {
	t tokTipo
	s string
	n float64
}

func lexBases(src string) ([]token, error) {
	var toks []token
	rs := []rune(src)
	for i := 0; i < len(rs); {
		c := rs[i]
		switch {
		case unicode.IsSpace(c):
			i++
		case c == '"' || c == '\'':
			var b strings.Builder
			j := i + 1
			for ; j < len(rs) && rs[j] != c; j++ {
				if rs[j] == '\\' && j+1 < len(rs) {
					j++
				}
				b.WriteRune(rs[j])
			}
			if j >= len(rs) {
				return nil, errors.New("cadena sin cerrar")
			}
			toks = append(toks, token{t: tokCad, s: b.String()})
			i = j + 1
		case unicode.IsDigit(c):
			j := i
			for j < len(rs) && (unicode.IsDigit(rs[j]) ||
				(rs[j] == '.' && j+1 < len(rs) && unicode.IsDigit(rs[j+1]))) {
				j++
			}
			n, err := strconv.ParseFloat(string(rs[i:j]), 64)
			if err != nil {
				return nil, err
			}
			toks = append(toks, token{t: tokNum, n: n, s: string(rs[i:j])})
			i = j
		case unicode.IsLetter(c) || c == '_':
			j := i
			for j < len(rs) && (unicode.IsLetter(rs[j]) || unicode.IsDigit(rs[j]) || rs[j] == '_') {
				j++
			}
			toks = append(toks, token{t: tokIdent, s: string(rs[i:j])})
			i = j
		default:
			if i+1 < len(rs) {
				switch dos := string(rs[i : i+2]); dos {
				case "==", "!=", "<=", ">=", "&&", "||":
					toks = append(toks, token{t: tokOp, s: dos})
					i += 2
					continue
				}
			}
			if !strings.ContainsRune("()!.,<>+-*/%[]", c) {
				return nil, fmt.Errorf("carácter inesperado %q", c)
			}
			toks = append(toks, token{t: tokOp, s: string(c)})
			i++
		}
	}
	return append(toks, token{t: tokFin}), nil
}

// Árbol de la expresión.
type nodo interface {
	eval(c *ctxEval) (any, error)
}

type (
	nLit     struct{ v any }
	nIdent   struct{ nombre string }
	nMiembro struct {
		obj    nodo
		nombre string
	}
	nIndice  struct{ obj, idx nodo }
	nLlamada struct {
		obj  nodo // nil: función global
		fn   string
		args []nodo
	}
	nUnario struct {
		op string
		x  nodo
	}
	nBinario struct {
		op   string
		a, b nodo
	}
)

type parser struct {
	toks  []token
	pos   int
	nivel int // anidamiento, con tope para no agotar la pila
}

const maxAnidamiento = 200

// compilarExpr analiza una expresión de Bases.
func compilarExpr(src string) (nodo, error) {
	toks, err := lexBases(src)
	if err != nil {
		return nil, fmt.Errorf("%q: %w", src, err)
	}
	p := &parser{toks: toks}
	n, err := p.binario(0)
	if err == nil && p.ver().t != tokFin {
		err = fmt.Errorf("sobra %q", p.ver().s)
	}
	if err != nil {
		return nil, fmt.Errorf("%q: %w", src, err)
	}
	return n, nil
}

func (p *parser) ver() token { return p.toks[p.pos] }
func (p *parser) sig() token { t := p.toks[p.pos]; p.pos++; return t }
func (p *parser) es(op string) bool {
	if t := p.ver(); t.t == tokOp && t.s == op {
		p.pos++
		return true
	}
	return false
}

var precedencia = map[string]int{
	"||": 1, "&&": 2,
	"==": 3, "!=": 3,
	"<": 4, "<=": 4, ">": 4, ">=": 4,
	"+": 5, "-": 5,
	"*": 6, "/": 6, "%": 6,
}

func (p *parser) binario(min int) (nodo, error) {
	a, err := p.unario()
	if err != nil {
		return nil, err
	}
	for {
		t := p.ver()
		prec, ok := precedencia[t.s]
		if t.t != tokOp || !ok || prec <= min {
			return a, nil
		}
		p.pos++
		b, err := p.binario(prec)
		if err != nil {
			return nil, err
		}
		a = nBinario{op: t.s, a: a, b: b}
	}
}

func (p *parser) unario() (nodo, error) {
	p.nivel++
	defer func() { p.nivel-- }()
	if p.nivel > maxAnidamiento {
		return nil, errors.New("expresión demasiado anidada")
	}
	if p.es("!") {
		x, err := p.unario()
		return nUnario{op: "!", x: x}, err
	}
	if p.es("-") {
		x, err := p.unario()
		return nUnario{op: "-", x: x}, err
	}
	return p.postfijo()
}

func (p *parser) postfijo() (nodo, error) {
	n, err := p.primario()
	if err != nil {
		return nil, err
	}
	for {
		switch {
		case p.es("."):
			t := p.sig()
			if t.t != tokIdent {
				return nil, errors.New("se esperaba un nombre tras '.'")
			}
			if p.es("(") {
				args, err := p.argumentos()
				if err != nil {
					return nil, err
				}
				n = nLlamada{obj: n, fn: t.s, args: args}
			} else {
				n = nMiembro{obj: n, nombre: t.s}
			}
		case p.es("["):
			idx, err := p.binario(0)
			if err != nil {
				return nil, err
			}
			if !p.es("]") {
				return nil, errors.New("falta ']'")
			}
			n = nIndice{obj: n, idx: idx}
		default:
			return n, nil
		}
	}
}

func (p *parser) argumentos() ([]nodo, error) {
	var args []nodo
	if p.es(")") {
		return nil, nil
	}
	for {
		a, err := p.binario(0)
		if err != nil {
			return nil, err
		}
		args = append(args, a)
		if p.es(")") {
			return args, nil
		}
		if !p.es(",") {
			return nil, errors.New("se esperaba ',' o ')'")
		}
	}
}

func (p *parser) primario() (nodo, error) {
	t := p.sig()
	switch t.t {
	case tokNum:
		return nLit{t.n}, nil
	case tokCad:
		return nLit{t.s}, nil
	case tokIdent:
		switch t.s {
		case "true":
			return nLit{true}, nil
		case "false":
			return nLit{false}, nil
		case "null":
			return nLit{nil}, nil
		}
		if p.es("(") {
			args, err := p.argumentos()
			return nLlamada{fn: t.s, args: args}, err
		}
		return nIdent{t.s}, nil
	case tokOp:
		if t.s == "(" {
			n, err := p.binario(0)
			if err != nil {
				return nil, err
			}
			if !p.es(")") {
				return nil, errors.New("falta ')'")
			}
			return n, nil
		}
	}
	if t.t == tokFin {
		return nil, errors.New("expresión incompleta")
	}
	return nil, fmt.Errorf("inesperado %q", t.s)
}

// ctxEval: la nota sobre la que se evalúa y las fórmulas del panel.
type ctxEval struct {
	nota     *NotaPanel
	formulas map[string]nodo
	enCurso  map[string]bool
	hoy      time.Time
}

func (n nLit) eval(*ctxEval) (any, error) { return n.v, nil }

func (n nIdent) eval(c *ctxEval) (any, error) {
	switch n.nombre {
	case "file":
		return objFile{}, nil
	case "note":
		return objNote{}, nil
	case "formula":
		return objFormula{}, nil
	}
	return c.nota.props[n.nombre], nil
}

func (n nMiembro) eval(c *ctxEval) (any, error) {
	obj, err := n.obj.eval(c)
	if err != nil {
		return nil, err
	}
	return miembro(c, obj, n.nombre)
}

func (n nIndice) eval(c *ctxEval) (any, error) {
	obj, err := n.obj.eval(c)
	if err != nil {
		return nil, err
	}
	idx, err := n.idx.eval(c)
	if err != nil {
		return nil, err
	}
	switch o := obj.(type) {
	case objNote, objFile, objFormula:
		s, ok := idx.(string)
		if !ok {
			return nil, errors.New("índice no textual")
		}
		return miembro(c, o, s)
	case []any:
		f, ok := idx.(float64)
		if !ok {
			return nil, errors.New("índice de lista no numérico")
		}
		if i := int(f); i >= 0 && i < len(o) {
			return o[i], nil
		}
		return nil, nil
	case nil:
		return nil, nil
	}
	return nil, fmt.Errorf("no se puede indexar %s", tipoDe(obj))
}

func miembro(c *ctxEval, obj any, nombre string) (any, error) {
	switch o := obj.(type) {
	case objNote:
		return c.nota.props[nombre], nil
	case objFile:
		return c.nota.campoFichero(nombre)
	case objFormula:
		f, ok := c.formulas[nombre]
		if !ok {
			return nil, fmt.Errorf("fórmula %q no definida", nombre)
		}
		if c.enCurso[nombre] {
			return nil, fmt.Errorf("fórmula %q circular", nombre)
		}
		c.enCurso[nombre] = true
		defer delete(c.enCurso, nombre)
		return f.eval(c)
	case valorFecha:
		switch nombre {
		case "year":
			return float64(o.t.Year()), nil
		case "month":
			return float64(o.t.Month()), nil
		case "day":
			return float64(o.t.Day()), nil
		case "hour":
			return float64(o.t.Hour()), nil
		case "minute":
			return float64(o.t.Minute()), nil
		case "second":
			return float64(o.t.Second()), nil
		}
	case string:
		switch nombre {
		case "length":
			return float64(len([]rune(o))), nil
		case "year", "month", "day", "hour", "minute", "second":
			// Una fecha escrita como texto ("2025-03-01" entre comillas) vale;
			// otro texto no tiene fecha: valor vacío, no error.
			if f, ok := leerFecha(o, c.hoy.Location()); ok {
				return miembro(c, f, nombre)
			}
			return nil, nil
		}
	case []any:
		if nombre == "length" {
			return float64(len(o)), nil
		}
	case nil:
		return nil, nil // propiedad ausente: sigue ausente
	}
	return nil, fmt.Errorf("%s no tiene la propiedad %q", tipoDe(obj), nombre)
}

func (n nLlamada) eval(c *ctxEval) (any, error) {
	args := make([]any, len(n.args))
	if n.fn != "if" {
		for i, a := range n.args {
			v, err := a.eval(c)
			if err != nil {
				return nil, err
			}
			args[i] = v
		}
	}
	if n.obj == nil {
		return funcionGlobal(c, n, args)
	}
	obj, err := n.obj.eval(c)
	if err != nil {
		return nil, err
	}
	return metodo(obj, n.fn, args)
}

func aridad(n nLlamada, min, max int) error {
	if len(n.args) < min || len(n.args) > max {
		return fmt.Errorf("%s(): número de argumentos incorrecto", n.fn)
	}
	return nil
}

func funcionGlobal(c *ctxEval, n nLlamada, args []any) (any, error) {
	switch n.fn {
	case "today":
		if err := aridad(n, 0, 0); err != nil {
			return nil, err
		}
		y, m, d := c.hoy.Date()
		return valorFecha{t: time.Date(y, m, d, 0, 0, 0, 0, c.hoy.Location())}, nil
	case "now":
		if err := aridad(n, 0, 0); err != nil {
			return nil, err
		}
		return valorFecha{t: c.hoy, conHora: true}, nil
	case "date":
		if err := aridad(n, 1, 1); err != nil {
			return nil, err
		}
		switch v := args[0].(type) {
		case valorFecha:
			return v, nil
		case string:
			if f, ok := leerFecha(v, c.hoy.Location()); ok {
				return f, nil
			}
		}
		return nil, nil // no es una fecha: valor vacío, como en Obsidian
	case "number":
		if err := aridad(n, 1, 1); err != nil {
			return nil, err
		}
		switch v := args[0].(type) {
		case float64:
			return v, nil
		case bool:
			if v {
				return 1.0, nil
			}
			return 0.0, nil
		case string:
			f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil {
				return nil, nil //nolint:nilerr // un texto que no es número vale null, como en Obsidian Bases
			}
			return f, nil
		case valorFecha:
			return float64(v.t.UnixMilli()), nil
		}
		return nil, nil
	case "if":
		if err := aridad(n, 2, 3); err != nil {
			return nil, err
		}
		cond, err := n.args[0].eval(c)
		if err != nil {
			return nil, err
		}
		if verdadero(cond) {
			return n.args[1].eval(c)
		}
		if len(n.args) == 3 {
			return n.args[2].eval(c)
		}
		return nil, nil
	case "min", "max":
		var mejor any
		for _, a := range args {
			if a == nil {
				continue
			}
			if mejor == nil {
				mejor = a
				continue
			}
			cmp, ok := comparar(a, mejor)
			if !ok {
				return nil, fmt.Errorf("%s(): valores no comparables", n.fn)
			}
			if (n.fn == "min" && cmp < 0) || (n.fn == "max" && cmp > 0) {
				mejor = a
			}
		}
		return mejor, nil
	}
	return nil, fmt.Errorf("función %s() no soportada", n.fn)
}

func metodo(obj any, fn string, args []any) (any, error) {
	if obj == nil {
		if fn == "isEmpty" {
			return true, nil
		}
		return nil, nil // propiedad ausente: el resultado también
	}
	arg := func() (string, error) {
		if len(args) != 1 {
			return "", fmt.Errorf("%s(): número de argumentos incorrecto", fn)
		}
		s, ok := args[0].(string)
		if !ok {
			return "", fmt.Errorf("%s(): el argumento no es texto", fn)
		}
		return s, nil
	}
	switch o := obj.(type) {
	case string:
		switch fn {
		case "contains", "startsWith", "endsWith":
			s, err := arg()
			if err != nil {
				return nil, err
			}
			switch fn {
			case "contains":
				return strings.Contains(o, s), nil
			case "startsWith":
				return strings.HasPrefix(o, s), nil
			}
			return strings.HasSuffix(o, s), nil
		case "isEmpty":
			return o == "", nil
		case "lower":
			return strings.ToLower(o), nil
		case "upper":
			return strings.ToUpper(o), nil
		case "trim":
			return strings.TrimSpace(o), nil
		case "toString":
			return o, nil
		}
	case []any:
		switch fn {
		case "contains":
			if len(args) != 1 {
				return nil, errors.New("contains(): número de argumentos incorrecto")
			}
			for _, e := range o {
				if igual(e, args[0]) || (esCadena(e) && esCadena(args[0]) && enlaceA(e.(string)) == enlaceA(args[0].(string))) {
					return true, nil
				}
			}
			return false, nil
		case "isEmpty":
			return len(o) == 0, nil
		}
	case valorFecha:
		if fn == "toString" {
			return formatoValor(o), nil
		}
	case float64, bool:
		if fn == "toString" {
			return formatoValor(o), nil
		}
		if fn == "isEmpty" {
			return false, nil
		}
	}
	return nil, fmt.Errorf("%s no tiene el método %s()", tipoDe(obj), fn)
}

func esCadena(v any) bool { _, ok := v.(string); return ok }

// enlaceA quita los corchetes y el alias de un wikilink ("[[X|y]]" → "X").
func enlaceA(s string) string {
	if strings.HasPrefix(s, "[[") && strings.HasSuffix(s, "]]") {
		d, _ := partirWikilink(s[2 : len(s)-2])
		return d
	}
	return s
}

func (n nUnario) eval(c *ctxEval) (any, error) {
	v, err := n.x.eval(c)
	if err != nil {
		return nil, err
	}
	if n.op == "!" {
		return !verdadero(v), nil
	}
	switch x := v.(type) {
	case float64:
		return -x, nil
	case nil:
		return nil, nil
	}
	return nil, fmt.Errorf("no se puede negar %s", tipoDe(v))
}

func (n nBinario) eval(c *ctxEval) (any, error) {
	a, err := n.a.eval(c)
	if err != nil {
		return nil, err
	}
	switch n.op {
	case "&&":
		if !verdadero(a) {
			return false, nil
		}
		b, err := n.b.eval(c)
		return verdadero(b), err
	case "||":
		if verdadero(a) {
			return true, nil
		}
		b, err := n.b.eval(c)
		return verdadero(b), err
	}
	b, err := n.b.eval(c)
	if err != nil {
		return nil, err
	}
	switch n.op {
	case "==":
		return igual(a, b), nil
	case "!=":
		return !igual(a, b), nil
	case "<", "<=", ">", ">=":
		cmp, ok := comparar(a, b)
		if !ok {
			return false, nil // con un valor ausente o de otro tipo, no se cumple
		}
		switch n.op {
		case "<":
			return cmp < 0, nil
		case "<=":
			return cmp <= 0, nil
		case ">":
			return cmp > 0, nil
		}
		return cmp >= 0, nil
	}
	return aritmetica(n.op, a, b)
}

func aritmetica(op string, a, b any) (any, error) {
	if a == nil || b == nil {
		return nil, nil
	}
	if fa, ok := a.(valorFecha); ok {
		if fb, ok := b.(valorFecha); ok && op == "-" {
			return float64(fa.t.Sub(fb.t).Milliseconds()), nil
		}
		if op == "+" || op == "-" {
			signo := 1
			if op == "-" {
				signo = -1
			}
			switch d := b.(type) {
			case string:
				return sumarDuracion(fa, d, signo)
			case float64: // milisegundos, como en Obsidian
				fa.t = fa.t.Add(time.Duration(float64(signo)*d) * time.Millisecond)
				fa.conHora = true
				return fa, nil
			}
		}
		return nil, fmt.Errorf("operación %s no válida con una fecha", op)
	}
	if sa, ok := a.(string); ok && op == "+" {
		return sa + formatoValor(b), nil
	}
	fa, ok1 := a.(float64)
	fb, ok2 := b.(float64)
	if !ok1 || !ok2 {
		return nil, fmt.Errorf("operación %s entre %s y %s", op, tipoDe(a), tipoDe(b))
	}
	switch op {
	case "+":
		return fa + fb, nil
	case "-":
		return fa - fb, nil
	case "*":
		return fa * fb, nil
	case "/":
		if fb == 0 {
			return nil, nil
		}
		return fa / fb, nil
	}
	if fb == 0 {
		return nil, nil
	}
	return math.Mod(fa, fb), nil
}

var reDuracion = regexp.MustCompile(`^\s*(-?\d+)\s*([A-Za-z]+)\s*$`)

// sumarDuracion suma (signo 1) o resta (-1) una duración "60d", "1 year",
// "2w"…
func sumarDuracion(f valorFecha, d string, signo int) (any, error) {
	m := reDuracion.FindStringSubmatch(d)
	if m == nil {
		return nil, fmt.Errorf("duración %q no válida", d)
	}
	n, _ := strconv.Atoi(m[1])
	n *= signo
	switch u := m[2]; {
	case u == "y" || strings.HasPrefix(strings.ToLower(u), "year"):
		f.t = f.t.AddDate(n, 0, 0)
	case u == "M" || strings.HasPrefix(strings.ToLower(u), "month"):
		f.t = f.t.AddDate(0, n, 0)
	case u == "w" || strings.HasPrefix(strings.ToLower(u), "week"):
		f.t = f.t.AddDate(0, 0, 7*n)
	case u == "d" || strings.HasPrefix(strings.ToLower(u), "day"):
		f.t = f.t.AddDate(0, 0, n)
	case u == "h" || strings.HasPrefix(strings.ToLower(u), "hour"):
		f.t, f.conHora = f.t.Add(time.Duration(n)*time.Hour), true
	case u == "m" || strings.HasPrefix(strings.ToLower(u), "minute"):
		f.t, f.conHora = f.t.Add(time.Duration(n)*time.Minute), true
	case u == "s" || strings.HasPrefix(strings.ToLower(u), "second"):
		f.t, f.conHora = f.t.Add(time.Duration(n)*time.Second), true
	default:
		return nil, fmt.Errorf("unidad de duración %q no válida", u)
	}
	return f, nil
}

func verdadero(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x != ""
	case []any:
		return len(x) > 0
	}
	return true
}

func igual(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if cmp, ok := comparar(a, b); ok {
		return cmp == 0
	}
	if ba, ok := a.(bool); ok {
		bb, ok := b.(bool)
		return ok && ba == bb
	}
	la, ok1 := a.([]any)
	lb, ok2 := b.([]any)
	if ok1 && ok2 && len(la) == len(lb) {
		for i := range la {
			if !igual(la[i], lb[i]) {
				return false
			}
		}
		return true
	}
	return false
}

// comparar ordena dos valores del mismo tipo (números, textos o fechas).
func comparar(a, b any) (int, bool) {
	switch x := a.(type) {
	case float64:
		if y, ok := b.(float64); ok {
			switch {
			case x < y:
				return -1, true
			case x > y:
				return 1, true
			}
			return 0, true
		}
	case string:
		if y, ok := b.(string); ok {
			return strings.Compare(x, y), true
		}
	case valorFecha:
		switch y := b.(type) {
		case valorFecha:
			return x.t.Compare(y.t), true
		case string: // fecha escrita como texto
			if f, ok := leerFecha(y, x.t.Location()); ok {
				return x.t.Compare(f.t), true
			}
		}
	}
	if s, ok := a.(string); ok {
		if y, ok := b.(valorFecha); ok {
			if f, ok := leerFecha(s, y.t.Location()); ok {
				return f.t.Compare(y.t), true
			}
		}
	}
	return 0, false
}

func tipoDe(v any) string {
	switch v.(type) {
	case nil:
		return "un valor vacío"
	case string:
		return "un texto"
	case float64:
		return "un número"
	case bool:
		return "un booleano"
	case valorFecha:
		return "una fecha"
	case []any:
		return "una lista"
	case objFile:
		return "file"
	case objNote:
		return "note"
	case objFormula:
		return "formula"
	}
	return fmt.Sprintf("%T", v)
}

// leerFecha reconoce "2006-01-02" (en loc) y las fechas con hora RFC 3339.
func leerFecha(s string, loc *time.Location) (valorFecha, bool) {
	s = strings.TrimSpace(s)
	if t, err := time.ParseInLocation("2006-01-02", s, loc); err == nil {
		return valorFecha{t: t}, true
	}
	for _, l := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(l, s, loc); err == nil {
			return valorFecha{t: t, conHora: true}, true
		}
	}
	return valorFecha{}, false
}

// formatoValor escribe un valor calculado como texto.
func formatoValor(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "Sí"
		}
		return "No"
	case valorFecha:
		if x.conHora {
			return x.t.Format("2006-01-02 15:04")
		}
		return x.t.Format("2006-01-02")
	case []any:
		partes := make([]string, len(x))
		for i, e := range x {
			partes[i] = formatoValor(e)
		}
		return strings.Join(partes, ", ")
	}
	return fmt.Sprint(v)
}
