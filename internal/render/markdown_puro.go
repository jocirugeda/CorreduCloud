package render

import (
	"bytes"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
)

// Versión en Markdown puro del vault (ADR 0004): las mismas notas sin la
// sintaxis propia de Obsidian, para lectores Markdown genéricos como la app
// Markdown Wiki de Nextcloud.
//
//   - Sin propiedades YAML (front matter) ni etiquetas: los datos de la nota
//     ya están en su cuerpo.
//   - Los [[wikilinks]] y los ![[embebidos]] pasan a enlaces Markdown con la
//     ruta relativa a la carpeta de la nota ([Nota](../Otra/Nota.md)),
//     codificada por segmentos.
//   - Los callouts ("> [!warning] Texto") pasan a citas con el tipo en negrita.
//   - El código (bloques ``` y `en línea`) no se toca.

// ResolverNota devuelve la ruta, relativa a la raíz del vault, de la nota o
// el fichero que nombra un wikilink (sin alias ni encabezado); ok es false si
// no existe o no se publica en la versión Markdown (p. ej. paneles .base).
type ResolverNota func(nombre, desde string) (ruta string, ok bool)

// ResumenMarkdownPuro cuenta lo convertido en una nota.
type ResumenMarkdownPuro struct {
	Enlaces     int // wikilinks y embebidos convertidos en enlaces
	SinResolver int // wikilinks que quedan como texto
}

var (
	reWikilink = regexp.MustCompile(`(!?)\[\[([^\[\]\n]+?)\]\]`)
	reCallout  = regexp.MustCompile(`^((?:\s*>)+\s*)\[!([A-Za-z-]+)\][+-]?[ \t]*(.*)$`)
	// Tamaño de una imagen embebida (![[foto.png|200]], |200x100): no es texto.
	reTamano = regexp.MustCompile(`^\d+(x\d+)?$`)
	// Comentarios de Obsidian (%%…%%) en una línea.
	reComentario = regexp.MustCompile(`%%.*?%%`)
	// Caracteres que el texto de un enlace o un nombre suelto no puede llevar
	// sin escapar: abrirían énfasis, enlaces, HTML o columnas de tabla.
	escapeTexto = strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`, `|`, `\|`,
		`*`, `\*`, `_`, `\_`, `<`, `\<`, `>`, `\>`, "`", "\\`")
)

// etiquetasCallout traduce los tipos de callout que usan las notas.
var etiquetasCallout = map[string]string{
	"note": "Nota", "info": "Información", "warning": "Aviso", "caution": "Aviso",
	"tip": "Consejo", "important": "Importante", "danger": "Peligro", "error": "Error",
	"example": "Ejemplo", "quote": "Cita", "abstract": "Resumen", "summary": "Resumen",
	"todo": "Pendiente", "success": "Hecho", "question": "Pregunta", "failure": "Fallo", "bug": "Error",
}

var extImagen = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
	".svg": true, ".webp": true, ".bmp": true, ".avif": true}

// MarkdownPuro convierte una nota del vault (ruta relativa a la raíz) a
// Markdown puro.
func MarkdownPuro(ruta string, contenido []byte, resolver ResolverNota) ([]byte, ResumenMarkdownPuro) {
	var res ResumenMarkdownPuro
	texto := strings.ReplaceAll(string(contenido), "\r\n", "\n")
	texto = sinFrontMatter(texto)

	var out strings.Builder
	valla := "" // valla (``` o ~~~, con su longitud) del bloque de código abierto
	comentario := false
	lineas := strings.Split(texto, "\n")
	escritas := 0
	for _, linea := range lineas {
		recortada := strings.TrimLeft(linea, " ")
		switch {
		case valla != "":
			// CommonMark: cierra una valla del mismo carácter, al menos igual
			// de larga y sin texto detrás.
			if v := vallaDe(recortada); v != "" && v[0] == valla[0] && len(v) >= len(valla) &&
				strings.TrimSpace(recortada[len(v):]) == "" {
				valla = ""
			}
		case comentario:
			if i := strings.Index(linea, "%%"); i >= 0 {
				comentario = false
				linea = convertirLinea(linea[i+2:], ruta, resolver, &res)
				if strings.TrimSpace(linea) == "" {
					continue
				}
			} else {
				continue
			}
		case vallaDe(recortada) != "":
			valla = vallaDe(recortada)
		default:
			linea = reComentario.ReplaceAllString(linea, "")
			if i := strings.Index(linea, "%%"); i >= 0 { // comentario de varias líneas
				comentario = true
				linea = linea[:i]
				if strings.TrimSpace(linea) == "" {
					continue
				}
			}
			linea = convertirLinea(linea, ruta, resolver, &res)
		}
		if escritas > 0 {
			out.WriteByte('\n')
		}
		out.WriteString(linea)
		escritas++
	}
	return []byte(strings.TrimLeft(out.String(), "\n")), res
}

// vallaDe devuelve la valla de código con la que empieza la línea (3 o más
// ` o ~), o "".
func vallaDe(linea string) string {
	if len(linea) < 3 || (linea[0] != '`' && linea[0] != '~') {
		return ""
	}
	n := 0
	for n < len(linea) && linea[n] == linea[0] {
		n++
	}
	if n < 3 {
		return ""
	}
	return linea[:n]
}

// sinFrontMatter quita el bloque de propiedades inicial (--- … ---).
func sinFrontMatter(texto string) string {
	if fin, ok := finFrontMatter(texto); ok {
		return texto[fin:]
	}
	return texto
}

// frontMatter devuelve el YAML del bloque de propiedades inicial.
func frontMatter(texto string) (string, bool) {
	fin, ok := finFrontMatter(texto)
	if !ok {
		return "", false
	}
	yamlTexto := texto[len("---\n"):fin]
	// Sin la línea de cierre.
	yamlTexto = strings.TrimRight(yamlTexto, "\n")
	if i := strings.LastIndexByte(yamlTexto, '\n'); i >= 0 {
		return yamlTexto[:i+1], true
	}
	return "", true
}

// finFrontMatter da dónde acaba el bloque (--- … ---) que abre el texto,
// tras la línea de cierre.
func finFrontMatter(texto string) (int, bool) {
	if !strings.HasPrefix(texto, "---\n") {
		return 0, false
	}
	inicio := len("---\n")
	for off := inicio; off <= len(texto); {
		fin := strings.IndexByte(texto[off:], '\n')
		linea := texto[off:]
		if fin >= 0 {
			linea = texto[off : off+fin]
		}
		if strings.TrimRight(linea, " \t") == "---" {
			if fin < 0 {
				return len(texto), true
			}
			return off + fin + 1, true
		}
		if fin < 0 {
			break
		}
		off += fin + 1
	}
	return 0, false // sin cierre: no es front matter
}

func convertirLinea(linea, ruta string, resolver ResolverNota, res *ResumenMarkdownPuro) string {
	if m := reCallout.FindStringSubmatch(linea); m != nil {
		etiqueta := etiquetasCallout[strings.ToLower(m[2])]
		if etiqueta == "" {
			etiqueta = strings.ToUpper(m[2][:1]) + strings.ToLower(m[2][1:])
		}
		linea = m[1] + "**" + etiqueta + ".**"
		if m[3] != "" {
			linea += " " + m[3]
		}
	}
	// Solo fuera del código en línea: los tramos entre comillas invertidas se
	// copian tal cual.
	var out strings.Builder
	for len(linea) > 0 {
		ini := strings.IndexByte(linea, '`')
		if ini < 0 {
			out.WriteString(convertirEnlaces(linea, ruta, resolver, res))
			break
		}
		n := 1
		for ini+n < len(linea) && linea[ini+n] == '`' {
			n++
		}
		valla := linea[ini : ini+n]
		fin := strings.Index(linea[ini+n:], valla)
		if fin < 0 {
			out.WriteString(convertirEnlaces(linea, ruta, resolver, res))
			break
		}
		out.WriteString(convertirEnlaces(linea[:ini], ruta, resolver, res))
		out.WriteString(linea[ini : ini+n+fin+n])
		linea = linea[ini+n+fin+n:]
	}
	return out.String()
}

func convertirEnlaces(s, ruta string, resolver ResolverNota, res *ResumenMarkdownPuro) string {
	return reWikilink.ReplaceAllStringFunc(s, func(m string) string {
		sub := reWikilink.FindStringSubmatch(m)
		embebido := sub[1] == "!"
		destino, alias := partirWikilink(sub[2])
		nombre, encabezado, _ := strings.Cut(destino, "#")
		nombre = strings.TrimSpace(nombre)
		esImagen := embebido && extImagen[strings.ToLower(path.Ext(nombre))]
		if esImagen && reTamano.MatchString(alias) {
			alias = "" // ![[foto.png|200]]: tamaño, no texto alternativo
		}
		if strings.HasPrefix(encabezado, "^") {
			encabezado = "" // ancla de bloque (#^id): no existe fuera de Obsidian
		}
		texto := alias
		if texto == "" {
			texto = path.Base(nombre)
			if encabezado != "" && nombre == "" {
				texto = encabezado
			}
		}
		var href string
		if nombre == "" { // [[#Encabezado]]: en la misma nota
			href = "#" + anclaEncabezado(encabezado)
		} else {
			destinoRuta, ok := resolver(nombre, ruta)
			if !ok {
				res.SinResolver++
				return escapeTexto.Replace(strings.TrimSuffix(texto, ".md"))
			}
			href = RutaRelativa(path.Dir(ruta), destinoRuta)
			if encabezado != "" {
				href += "#" + anclaEncabezado(encabezado)
			}
			if alias == "" {
				texto = strings.TrimSuffix(path.Base(destinoRuta), ".md")
			}
		}
		res.Enlaces++
		enlace := "[" + escapeTexto.Replace(texto) + "](" + href + ")"
		if esImagen {
			return "!" + enlace
		}
		return enlace
	})
}

// partirWikilink separa destino y alias. En las tablas el separador va
// escapado ("\|") para no romper la columna.
func partirWikilink(s string) (destino, alias string) {
	if i := strings.Index(s, `\|`); i >= 0 {
		return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+2:])
	}
	if i := strings.IndexByte(s, '|'); i >= 0 {
		return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+1:])
	}
	return strings.TrimSpace(s), ""
}

// anclaEncabezado da el identificador de un encabezado al estilo de GitHub:
// minúsculas, espacios a guiones y sin puntuación.
func anclaEncabezado(h string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(h)) {
		switch {
		case r == ' ' || r == '-':
			b.WriteRune('-')
		case r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || r > 127:
			b.WriteRune(r)
		}
	}
	return url.PathEscape(b.String())
}

// RutaRelativa es el destino de un enlace Markdown desde la carpeta desde
// (relativa a la raíz, "." para la raíz) a la ruta hasta, con cada segmento
// codificado (espacios, paréntesis y letras no ASCII incluidos).
func RutaRelativa(desde, hasta string) string {
	d := partes(desde)
	h := partes(hasta)
	comun := 0
	for comun < len(d) && comun < len(h)-1 && d[comun] == h[comun] {
		comun++
	}
	segs := make([]string, 0, len(d)-comun+len(h)-comun)
	for range d[comun:] {
		segs = append(segs, "..")
	}
	for _, s := range h[comun:] {
		segs = append(segs, url.PathEscape(s))
	}
	r := strings.Join(segs, "/")
	// "a:b.md" se leería como un esquema de URL ("a:"); "./a:b.md" no.
	if primero, _, _ := strings.Cut(r, "/"); strings.Contains(primero, ":") {
		r = "./" + r
	}
	return r
}

func partes(p string) []string {
	p = strings.Trim(path.Clean("/"+p), "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

// MaxInformesInicio son los informes de ingesta que lista la portada.
const MaxInformesInicio = 20

// InicioMarkdownPuro genera la portada de la versión Markdown: sustituye al
// Inicio.md del vault, cuyos paneles embebidos y etiquetas son de Obsidian,
// por índices de paneles, clientes e informes de ingesta con enlaces
// relativos. Las rutas son relativas a la raíz y se ordenan como llegan.
func InicioMarkdownPuro(clientes, informes, paneles []string) []byte {
	var b bytes.Buffer
	b.WriteString("# CorreduCloud\n\n")
	fmt.Fprintf(&b, "> **Información.** Versión en Markdown de la cartera de la correduría, generada por CorreduCloud a partir de la base de datos. Se regenera sola: no la edites. Los paneles (vencimientos, recibos pendientes, siniestros abiertos, declaración a la DGSFP…) son tablas con los datos de la última publicación: su fecha está en [%s](%s).\n\n",
		NotaActualizacion, RutaRelativa(".", RutaActualizacion))
	lista := func(titulo string, rutas []string, vacio string) {
		fmt.Fprintf(&b, "## %s (%d)\n\n", titulo, len(rutas))
		for _, r := range rutas {
			fmt.Fprintf(&b, "- [%s](%s)\n", escapeTexto.Replace(strings.TrimSuffix(path.Base(r), ".md")), RutaRelativa(".", r))
		}
		if len(rutas) == 0 {
			b.WriteString(vacio + "\n")
		}
		b.WriteString("\n")
	}
	lista("Paneles", paneles, "Sin paneles.")
	lista("Clientes", clientes, "Sin clientes publicados.")
	// Solo los últimos informes: la portada no cambia con cada fichero
	// recibido más que en esta lista corta (ADR 0009). Todos, por mes, en el
	// panel Informes de ingesta.
	if len(informes) > MaxInformesInicio {
		fmt.Fprintf(&b, "## Últimos informes de ingesta (%d de %d)\n\n", MaxInformesInicio, len(informes))
		fmt.Fprintf(&b, "Todos, por mes de recepción, en [Informes de ingesta](%s).\n\n",
			RutaRelativa(".", CarpetaPaneles+"/Informes de ingesta.md"))
		for _, r := range informes[:MaxInformesInicio] {
			fmt.Fprintf(&b, "- [%s](%s)\n", escapeTexto.Replace(strings.TrimSuffix(path.Base(r), ".md")), RutaRelativa(".", r))
		}
		b.WriteString("\n")
	} else {
		lista("Informes de ingesta", informes, "Sin informes.")
	}
	return append(bytes.TrimRight(b.Bytes(), "\n"), '\n')
}
