package render

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"
	"text/template"
	"time"
	_ "time/tzdata" // zona Europe/Madrid aunque el sistema no la tenga

	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

//go:embed plantillas/*.md.tmpl
var fsPlantillas embed.FS

var plantillas = template.Must(template.New("").Funcs(template.FuncMap{
	"q":               comillas,
	"enlace":          func(nombre string) string { return comillas("[[" + nombre + "]]") },
	"fecha":           fecha,
	"hora":            hora,
	"horaCorta":       func(t time.Time) string { return t.In(Madrid).Format("2006-01-02 15:04") },
	"importe":         importe,
	"celda":           celda,
	"cita":            cita,
	"base":            path.Base,
	"lower":           strings.ToLower,
	"titulo":          titulo,
	"nombrePersona":   NombrePersona,
	"nombreCliente":   NombreCliente,
	"nombrePoliza":    NombrePoliza,
	"nombreCompania":  NombreCompania,
	"companiaPoliza":  NombreCompaniaPoliza,
	"nombreRecibo":    NombreRecibo,
	"nombreSiniestro": NombreSiniestro,
	"ramoCompania":    NombreRamoCompania,
	"tipoPersona":     TipoPersona,
	"grupoRamo":       GrupoRamo,
	"ccaa":            CCAA,
	"reciboNP":        ReciboNuevaProduccion,
	"datosEIAC":       DatosEIAC,
	"objetosEIAC":     ObjetosEIAC,
	"tipoContacto":    TipoContacto,
	"telefono":        func(tipo string) bool { return tipo == "MOVIL" || tipo == "TEL" },
	"relacion":        Relacion,
}).ParseFS(fsPlantillas, "plantillas/*.md.tmpl"))

// Nota es una nota generada.
type Nota struct {
	Nombre    string // sin extensión; es también el texto de los wikilinks
	Contenido []byte
	Etiquetas []string
}

type datos struct {
	Actualizado time.Time
	Etiquetas   []string
	V           any
}

func ejecutar(plantilla, nombre string, etiquetas []string, actualizado time.Time, v any) (Nota, error) {
	var b bytes.Buffer
	d := datos{Actualizado: actualizado, Etiquetas: etiquetas, V: v}
	if err := plantillas.ExecuteTemplate(&b, plantilla, d); err != nil {
		return Nota{}, fmt.Errorf("plantilla %s: %w", plantilla, err)
	}
	return Nota{Nombre: nombre, Contenido: limpiar(b.Bytes()), Etiquetas: etiquetas}, nil
}

var (
	finDeLinea   = regexp.MustCompile(`[ \t]+\n`)
	lineasVacias = regexp.MustCompile(`\n{3,}`)
)

// limpiar quita los espacios al final de línea (las propiedades vacías
// quedan "clave:" y no se cuelan saltos de línea forzados de Markdown), deja
// como mucho una línea en blanco seguida y termina en un único salto.
func limpiar(b []byte) []byte {
	b = finDeLinea.ReplaceAll(b, []byte("\n"))
	b = lineasVacias.ReplaceAll(b, []byte("\n\n"))
	return append(bytes.TrimRight(b, "\n"), '\n')
}

// La propiedad `actualizado` de cada nota es la última modificación de los
// datos que muestra, no la hora de publicación: así, republicar sin cambios
// genera el mismo contenido y no reescribe el fichero.
func ultima(ts ...time.Time) time.Time {
	var max time.Time
	for _, t := range ts {
		if t.After(max) {
			max = t
		}
	}
	return max
}

func actualizadoPoliza(p ports.PolizaVault) time.Time {
	ts := []time.Time{p.Actualizado, p.Tomador.Actualizado}
	for _, i := range p.Intervinientes {
		ts = append(ts, i.Cliente.Actualizado)
	}
	return ultima(ts...)
}

// Cliente genera la ficha 360º de un cliente.
func Cliente(f ports.FichaClienteVault) (Nota, error) {
	ts := []time.Time{f.Cliente.Actualizado}
	for _, p := range f.Polizas {
		ts = append(ts, p.Poliza.Actualizado)
	}
	for _, r := range f.RecibosPendientes {
		ts = append(ts, r.Actualizado)
	}
	for _, s := range f.SiniestrosAbiertos {
		ts = append(ts, s.Actualizado)
	}
	for _, r := range f.Relacionados {
		ts = append(ts, r.Cliente.Actualizado)
	}
	return ejecutar("cliente.md.tmpl", NombreCliente(f.Cliente), EtiquetasCliente(f), ultima(ts...), f)
}

// Poliza genera la nota de una póliza.
func Poliza(n ports.NotaPolizaVault) (Nota, error) {
	// Muestra los pendientes, el último ejercicio entero y un resumen del
	// resto: su `actualizado` sale de lo que muestra, no de todos los recibos,
	// para que un cambio en un recibo de un año cerrado no la reescriba.
	res := resumenRecibos(n)
	ts := []time.Time{actualizadoPoliza(n.Poliza)}
	for _, r := range res.Pendientes {
		ts = append(ts, r.Actualizado)
	}
	if res.Ultimo != nil {
		for _, r := range res.Ultimo.Recibos {
			ts = append(ts, r.Actualizado)
		}
	}
	for _, s := range n.Siniestros {
		ts = append(ts, s.Actualizado)
	}
	if n.Objeto != nil {
		ts = append(ts, n.Objeto.Recibido)
	}
	return ejecutar("poliza.md.tmpl", NombrePoliza(n.Poliza), EtiquetasPoliza(n.Poliza), ultima(ts...), VistaPoliza{n, res})
}

// Recibo genera la nota de un recibo.
func Recibo(r ports.ReciboVault) (Nota, error) {
	t := ultima(r.Actualizado, r.Poliza.Actualizado, r.Poliza.Tomador.Actualizado)
	if r.Objeto != nil {
		t = ultima(t, r.Objeto.Recibido)
	}
	return ejecutar("recibo.md.tmpl", NombreRecibo(r), EtiquetasRecibo(r), t, r)
}

// Siniestro genera la nota de un siniestro: sus datos, su último movimiento
// y los índices de sus mensajes y movimientos (PartesSiniestro los escribe).
func Siniestro(s ports.SiniestroVault) (Nota, error) {
	ts := []time.Time{s.Actualizado, s.Poliza.Actualizado, s.Poliza.Tomador.Actualizado}
	for _, m := range s.Mensajes {
		ts = append(ts, m.Fecha)
	}
	for _, o := range s.Objetos {
		ts = append(ts, o.Recibido)
	}
	return ejecutar("siniestro.md.tmpl", NombreSiniestro(s), EtiquetasSiniestro(s), ultima(ts...), vistaSiniestro(s))
}

// Informe genera el informe de ingesta de un fichero EIAC.
func Informe(i ports.InformeVault) (Nota, error) {
	t := i.Recibido
	if i.Procesado != nil {
		t = *i.Procesado
	}
	return ejecutar("informe.md.tmpl", NombreInforme(i), EtiquetasInforme(i), t, i)
}

// --- funciones de las plantillas -------------------------------------------

// comillas escribe un escalar YAML entre comillas dobles (un string JSON es
// un escalar YAML válido). Vacío, no escribe nada (la propiedad queda nula).
func comillas(s string) string {
	if s == "" {
		return ""
	}
	b, err := json.Marshal(s)
	if err != nil {
		return `""` // no ocurre con un string
	}
	return string(b)
}

// fecha admite time.Time y *time.Time; la vacía no escribe nada.
func fecha(v any) string {
	switch t := v.(type) {
	case time.Time:
		if t.IsZero() {
			return ""
		}
		return t.Format(time.DateOnly)
	case *time.Time:
		if t == nil {
			return ""
		}
		return fecha(*t)
	}
	return ""
}

// hora escribe una fecha y hora en ISO 8601 con la zona de Madrid.
func hora(v any) string {
	switch t := v.(type) {
	case time.Time:
		if t.IsZero() {
			return ""
		}
		return t.In(Madrid).Format(time.RFC3339)
	case *time.Time:
		if t == nil {
			return ""
		}
		return hora(*t)
	}
	return ""
}

// importe escribe el importe como número ("412.50"), o nada si falta.
func importe(v any) string {
	switch i := v.(type) {
	case domain.Importe:
		return i.String()
	case *domain.Importe:
		if i == nil {
			return ""
		}
		return i.String()
	}
	return ""
}

// celda deja un texto apto para una celda de tabla Markdown.
func celda(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.ReplaceAll(s, "|", `\|`)
}

// cita antepone "> " a cada línea, para meter un texto libre en un callout,
// y escapa los marcadores de bloque al inicio de línea (# > | - + *) para que
// el texto no se convierta en encabezados, citas, tablas o listas.
func cita(s string) string {
	lineas := strings.Split(strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n"), "\n")
	for i, l := range lineas {
		l = strings.TrimSpace(l)
		if l != "" && strings.ContainsRune("#>|-+*", rune(l[0])) {
			l = `\` + l
		}
		lineas[i] = strings.TrimRight("> "+l, " ")
	}
	return strings.Join(lineas, "\n")
}

// titulo pone en mayúscula la primera letra y el resto en minúsculas, con
// "_" como espacio: EN_TRAMITE → "En tramite".
func titulo(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "_", " "))
	for i, r := range s {
		return strings.ToUpper(string(r)) + s[i+len(string(r)):]
	}
	return s
}
