package render

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"
)

// Paneles DGSFP por ejercicio. Los de Paneles/DGSFP/ calculan el ejercicio
// anterior (today().year - 1); para cada año con recibos el publicador
// escribe en Paneles/DGSFP/<año>/ los mismos paneles con el año fijo, con
// nombre propio ("<Panel> <año>.base", los nombres son únicos en el vault)
// y una nota índice ("DGSFP <año>.md"). Solo si no existen: como los demás
// paneles, son de los usuarios una vez escritos.

// CarpetaDGSFP guarda los paneles de la declaración anual a la DGSFP.
const CarpetaDGSFP = CarpetaPaneles + "/DGSFP"

// Del comentario de los paneles del ejercicio anterior.
const (
	comentarioEjercicioAnterior = "# Recibos con efecto en el ejercicio anterior (el de la declaración), sin los\n" +
		"# anulados. Para otro ejercicio, cambia 'today().year - 1' en el filtro.\n"
	filtroVigentes = "    - estado == \"VIGENTE\"\n"
)

// RutaIndiceDGSFP es la nota índice de los paneles de un ejercicio.
func RutaIndiceDGSFP(anio int) string {
	return fmt.Sprintf("%s/%d/DGSFP %d.md", CarpetaDGSFP, anio, anio)
}

// PanelesDGSFPAnio devuelve los paneles DGSFP del ejercicio anio y su nota
// índice, por ruta.
func PanelesDGSFPAnio(anio int) ([]FicheroFijo, error) {
	a := strconv.Itoa(anio)
	dir := "estaticos/" + CarpetaDGSFP
	entradas, err := fs.ReadDir(fsEstaticos, dir)
	if err != nil {
		return nil, fmt.Errorf("leer paneles DGSFP: %w", err)
	}
	var out []FicheroFijo
	var nombres []string
	for _, e := range entradas {
		if e.IsDir() || path.Ext(e.Name()) != ".base" {
			continue
		}
		b, err := fsEstaticos.ReadFile(dir + "/" + e.Name())
		if err != nil {
			return nil, err
		}
		s := string(b)
		s = strings.Replace(s, comentarioEjercicioAnterior,
			"# Recibos con efecto en el ejercicio "+a+", sin los anulados.\n", 1)
		if strings.Contains(s, "colectiva == true") {
			// Colectivas en vigor en el ejercicio, con el criterio de las VT de
			// "Pólizas por entidad": alta hasta su fin y vigentes hoy o con
			// vencimiento posterior.
			s = strings.Replace(s, filtroVigentes,
				"    - fecha_efecto_inicial.year <= "+a+"\n"+
					"    - or:\n"+
					"        - estado == \"VIGENTE\"\n"+
					"        - fecha_vencimiento.year > "+a+"\n", 1)
			s = strings.Replace(s, "(certificados) vigentes.", "(certificados) en vigor en el ejercicio.", 1)
		}
		s = strings.ReplaceAll(s, "today().year - 1", a)
		if strings.Contains(s, "today()") {
			return nil, fmt.Errorf("panel %s: queda today() tras fijar el ejercicio", e.Name())
		}
		nombre := strings.TrimSuffix(e.Name(), ".base")
		nombres = append(nombres, nombre)
		out = append(out, FicheroFijo{
			Path:      fmt.Sprintf("%s/%s/%s %s.base", CarpetaDGSFP, a, nombre, a),
			Contenido: []byte("# Ejercicio " + a + ": generado por CorreduCloud para cada año con recibos.\n" + s),
		})
	}
	sort.Strings(nombres)

	var b bytes.Buffer
	fmt.Fprintf(&b, "# Declaración a la DGSFP %s\n\n", a)
	fmt.Fprintf(&b, "> [!info] Paneles de la declaración anual de mediadores con los datos del ejercicio %s: recibos con efecto en %s (sin anular) y pólizas en vigor o de nueva producción en %s. Cada panel tiene vistas para personas físicas (PF) y jurídicas (PJ), agrupadas y con totales.\n\n", a, a, a)
	for _, n := range nombres {
		fmt.Fprintf(&b, "- [[%s %s.base|%s]]\n", n, a, n)
	}
	out = append(out, FicheroFijo{Path: RutaIndiceDGSFP(anio), Contenido: b.Bytes()})
	return out, nil
}
