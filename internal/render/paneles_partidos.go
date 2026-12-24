package render

import (
	"bytes"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Paneles partidos de la versión Markdown puro (ADR 0009). Un panel que
// lista toda la cartera (vencimientos, recibos por cobrar, siniestros
// abiertos, informes de ingesta) se reescribía entero con cualquier cambio.
// Partido, la nota del panel es un índice con una fila por mes, año o valor
// (recuento y resúmenes) y cada fila enlaza a un fichero con sus notas: un
// cambio solo reescribe el fichero de su periodo, y los periodos pasados se
// congelan.

// Periodos de una partición.
const (
	PeriodoMes  = "mes"  // AAAA-MM de una fecha
	PeriodoAnio = "anio" // AAAA de una fecha
)

// ParticionPanel parte una vista de un panel en ficheros.
type ParticionPanel struct {
	Vista   string // nombre de la vista en el .base
	Prop    string // propiedad de la nota que da la clave
	Periodo string // PeriodoMes, PeriodoAnio o "" (el valor como texto)
	Carpeta string // carpeta de los ficheros, relativa a la raíz del vault
	Titulo  string // título de la columna de la clave en el índice
}

// ConfigPanel dice cómo publicar un panel en Markdown puro.
type ConfigPanel struct {
	Particiones []ParticionPanel
	// Omitir son las vistas que no se publican porque dependen de today() y
	// cambiarían cada día; sus datos están en otra vista partida.
	Omitir []string
}

func (c ConfigPanel) particion(vista string) (ParticionPanel, bool) {
	for _, p := range c.Particiones {
		if p.Vista == vista {
			return p, true
		}
	}
	return ParticionPanel{}, false
}

// ParteMarkdown es un fichero de un panel partido.
type ParteMarkdown struct {
	Ruta      string // relativa a la raíz
	Contenido []byte
}

// PanelesPartidos son los paneles fijos que se parten en Markdown puro.
var PanelesPartidos = map[string]ConfigPanel{
	CarpetaPaneles + "/Vencimientos.base": {
		Omitir: []string{"Próximos 60 días"},
		Particiones: []ParticionPanel{{Vista: "Por vencimiento", Prop: "fecha_vencimiento", Periodo: PeriodoMes,
			Carpeta: CarpetaPaneles + "/Vencimientos", Titulo: "Mes de vencimiento"}},
	},
	CarpetaPaneles + "/Recibos pendientes.base": {
		Particiones: []ParticionPanel{
			{Vista: "Pendientes", Prop: "fecha_efecto", Periodo: PeriodoMes,
				Carpeta: CarpetaPaneles + "/Recibos pendientes", Titulo: "Mes de efecto"},
			{Vista: "Devueltos", Prop: "fecha_efecto", Periodo: PeriodoMes,
				Carpeta: CarpetaPaneles + "/Recibos devueltos", Titulo: "Mes de efecto"},
			{Vista: "Por compañía", Prop: "compania",
				Carpeta: CarpetaPaneles + "/Recibos pendientes por compañía", Titulo: "Compañía"},
		},
	},
	CarpetaPaneles + "/Siniestros abiertos.base": {
		Particiones: []ParticionPanel{{Vista: "Abiertos", Prop: "fecha_apertura", Periodo: PeriodoAnio,
			Carpeta: CarpetaPaneles + "/Siniestros abiertos", Titulo: "Año de apertura"}},
	},
	CarpetaPaneles + "/Informes de ingesta.base": {
		Particiones: []ParticionPanel{{Vista: "Ficheros EIAC", Prop: "recibido", Periodo: PeriodoMes,
			Carpeta: CarpetaPaneles + "/Informes de ingesta", Titulo: "Mes de recepción"}},
	},
}

// Nota con la fecha de la última publicación de la versión Markdown puro: la
// única que cambia cada día (ADR 0009).
const (
	NotaActualizacion = "Actualización"
	RutaActualizacion = CarpetaPaneles + "/" + NotaActualizacion + ".md"
)

// ActualizacionMarkdownPuro es Paneles/Actualización.md: la fecha de los
// datos de los paneles. Es pequeña y la única que cambia cada día.
func ActualizacionMarkdownPuro(ahora time.Time) []byte {
	var b bytes.Buffer
	b.WriteString("# " + NotaActualizacion + "\n\n")
	fmt.Fprintf(&b, "Los paneles se calcularon con los datos del **%s**. Las vistas que dependen de la fecha de hoy (por ejemplo, «vence en los próximos 60 días») toman ese día como hoy.\n\n",
		ahora.Format("2006-01-02"))
	b.WriteString("Los paneles no llevan la fecha: así, uno cuyos datos no han cambiado no se vuelve a escribir ni a sincronizar.\n")
	return b.Bytes()
}

const sinClave = "sin valor"

// clave de partición de una nota.
func (p *panel) clavePart(n *NotaPanel, part ParticionPanel) string {
	v := n.props[part.Prop]
	if f, ok := v.(valorFecha); ok {
		switch part.Periodo {
		case PeriodoMes:
			return f.t.Format("2006-01")
		case PeriodoAnio:
			return strconv.Itoa(f.t.Year())
		}
	}
	if part.Periodo != "" {
		return sinFecha
	}
	if s := strings.TrimSpace(textoPlano(v)); s != "" {
		return s
	}
	return sinClave
}

// rutaParte es el fichero de una clave: "<carpeta>/2026-03.md".
func rutaParte(part ParticionPanel, clave string) string {
	return part.Carpeta + "/" + nombreNota(clave) + extNota
}

func (p *panel) vistaPartida(b *bytes.Buffer, part ParticionPanel, titulo string, filas []*NotaPanel, columnas []string, resumenes []resumenDef) {
	if len(filas) == 0 {
		b.WriteString("Sin resultados.\n\n")
		return
	}
	grupos := map[string][]*NotaPanel{}
	var claves []string
	for _, n := range filas { // ya ordenadas: cada parte conserva el orden
		k := p.clavePart(n, part)
		if _, ok := grupos[k]; !ok {
			claves = append(claves, k)
		}
		grupos[k] = append(grupos[k], n)
	}
	slices.SortFunc(claves, func(a, c string) int {
		switch {
		case a == c:
			return 0
		case a == sinFecha || a == sinClave:
			return 1
		case c == sinFecha || c == sinClave:
			return -1
		case part.Periodo != "":
			return strings.Compare(a, c)
		}
		return p.col.CompareString(a, c)
	})

	fmt.Fprintf(b, "Un fichero por %s, en %s.\n\n", minusculaInicial(part.Titulo), codigoEnLinea(part.Carpeta+"/"))
	cab := []string{part.Titulo, "Notas"}
	alin := []string{"---", "---:"}
	for _, r := range resumenes {
		cab = append(cab, nombreResumen(r.fn)+" de "+minusculaInicial(p.tituloColumna(r.prop)))
		alin = append(alin, "---:")
	}
	b.WriteString("| " + strings.Join(cab, " | ") + " |\n|" + strings.Join(alin, "|") + "|\n")
	indice := p.rutaMD
	for _, k := range claves {
		destino := rutaParte(part, k)
		fila := []string{"[" + escapeTexto.Replace(k) + "](" + RutaRelativa(path.Dir(indice), destino) + ")", strconv.Itoa(len(grupos[k]))}
		for _, r := range resumenes {
			fila = append(fila, p.resumir(grupos[k], r))
		}
		b.WriteString("| " + strings.Join(fila, " | ") + " |\n")
		p.escribirParte(part, titulo, k, destino, grupos[k], columnas, resumenes)
	}
	total := []string{"**Total**", "**" + strconv.Itoa(len(filas)) + "**"}
	for _, r := range resumenes {
		total = append(total, "**"+p.resumir(filas, r)+"**")
	}
	b.WriteString("| " + strings.Join(total, " | ") + " |\n\n")
}

// escribirParte genera el fichero de una clave. Los enlaces se calculan desde
// él, así que la ruta de la nota en curso cambia mientras se escribe.
func (p *panel) escribirParte(part ParticionPanel, titulo, clave, destino string, filas []*NotaPanel, columnas []string, resumenes []resumenDef) {
	indice := p.rutaMD
	p.rutaMD = destino
	defer func() { p.rutaMD = indice }()

	nombre := strings.TrimSuffix(path.Base(p.ruta), path.Ext(p.ruta))
	var b bytes.Buffer
	fmt.Fprintf(&b, "# %s · %s: %s\n\n", escapeTexto.Replace(nombre), escapeTexto.Replace(titulo), escapeTexto.Replace(clave))
	fmt.Fprintf(&b, "> **Información.** Parte del panel [%s](%s): las notas de la vista «%s» con %s %s. Se regenera en cada publicación: no lo edites.\n\n",
		escapeTexto.Replace(nombre), RutaRelativa(path.Dir(destino), indice), escapeTexto.Replace(titulo),
		minusculaInicial(part.Titulo), escapeTexto.Replace(clave))
	fmt.Fprintf(&b, "## %s (%d)\n\n", escapeTexto.Replace(clave), len(filas))
	p.tabla(&b, filas, columnas, resumenes)
	p.partes = append(p.partes, ParteMarkdown{Ruta: destino, Contenido: append(bytes.TrimRight(b.Bytes(), "\n"), '\n')})
}

// IndiceDGSFPMarkdown sustituye en Markdown puro a un panel DGSFP sin año
// (Paneles/DGSFP/<panel>.base, que repite todos los ejercicios): un índice
// que enlaza el mismo panel de cada ejercicio (anuales, notas ya
// convertidas). Los ejercicios cerrados no cambian, y el índice solo cuando
// aparece un ejercicio (ADR 0009).
func IndiceDGSFPMarkdown(ruta string, anuales []string) []byte {
	nombre := strings.TrimSuffix(path.Base(ruta), path.Ext(ruta))
	destino := RutaPanel(ruta)
	var b bytes.Buffer
	fmt.Fprintf(&b, "# %s\n\n", escapeTexto.Replace(nombre))
	fmt.Fprintf(&b, "> **Información.** En Obsidian, el panel %s calcula el ejercicio anterior. Aquí, un índice con el mismo panel de cada ejercicio, ya calculado. Se regenera en cada publicación: no lo edites.\n\n",
		codigoEnLinea(ruta))
	if len(anuales) == 0 {
		b.WriteString("Todavía no hay ejercicios con recibos.\n")
		return b.Bytes()
	}
	orden := slices.Clone(anuales)
	slices.Sort(orden)
	slices.Reverse(orden) // el más reciente primero
	b.WriteString("## Ejercicios\n\n")
	for _, a := range orden {
		fmt.Fprintf(&b, "- [%s](%s)\n", escapeTexto.Replace(strings.TrimSuffix(path.Base(a), ".md")), RutaRelativa(path.Dir(destino), a))
	}
	return b.Bytes()
}

// PanelDGSFPAnual dice si un .base es el panel DGSFP de un ejercicio de
// otro sin año: "Paneles/DGSFP/2025/Volumen por entidad 2025.base" lo es de
// "Paneles/DGSFP/Volumen por entidad.base".
func PanelDGSFPAnual(general, anual string) bool {
	dir := path.Dir(general)
	if path.Base(dir) != "DGSFP" || path.Dir(path.Dir(anual)) != dir {
		return false
	}
	anio := path.Base(path.Dir(anual))
	if _, err := strconv.Atoi(anio); err != nil || len(anio) != 4 {
		return false
	}
	nombre := strings.TrimSuffix(path.Base(general), path.Ext(general))
	return path.Base(anual) == nombre+" "+anio+path.Ext(general)
}
