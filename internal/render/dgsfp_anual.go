package render

import (
	"bytes"
	"errors"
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
// y una nota índice ("DGSFP <año>.md"). Solo si no existen, como los demás
// paneles: el usuario puede editarlos; uno borrado vuelve con el siguiente
// recibo de ese año.
//
// Los paneles se derivan de los fijos por sustitución de texto; si un fijo
// cambia y una sustitución ya no casa, es un error (y lo detecta el test), no
// un panel con el criterio del ejercicio anterior.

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
		sustituir := func(viejo, nuevo string) error {
			if !strings.Contains(s, viejo) {
				return fmt.Errorf("panel %s: no aparece %q para fijar el ejercicio", e.Name(), viejo)
			}
			s = strings.Replace(s, viejo, nuevo, 1)
			return nil
		}
		var err1, err2 error
		switch {
		case strings.Contains(s, "colectiva == true"):
			// Colectivas en vigor en el ejercicio, con el criterio de las VT de
			// "Pólizas por entidad": alta hasta su fin y vigentes hoy o con
			// vencimiento posterior.
			err1 = sustituir(filtroVigentes,
				"    - fecha_efecto_inicial.year <= "+a+"\n"+
					"    - or:\n"+
					"        - estado == \"VIGENTE\"\n"+
					"        - fecha_vencimiento.year > "+a+"\n")
			err2 = sustituir("(certificados) vigentes.", "(certificados) en vigor en el ejercicio\n"+
				"# (aproximación: alta hasta su fin y vigentes hoy o con vencimiento posterior).")
		case strings.Contains(s, `tipo == "recibo"`):
			err1 = sustituir(comentarioEjercicioAnterior, "# Recibos con efecto en el ejercicio "+a+", sin los anulados.\n")
		case !strings.Contains(s, "today().year - 1"):
			err1 = fmt.Errorf("panel %s: no depende del ejercicio", e.Name())
		}
		if err := errors.Join(err1, err2); err != nil {
			return nil, err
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
	fmt.Fprintf(&b, "> [!info] Paneles de la declaración anual de mediadores con los datos del ejercicio %s: recibos con efecto en %s (sin anular) y pólizas en vigor o de nueva producción en %s. Cada panel tiene vistas para personas físicas (PF) y jurídicas (PJ), agrupadas y con totales. Las pólizas en vigor son una aproximación (alta hasta el fin del ejercicio y vigentes hoy o con vencimiento posterior): la nota no guarda la fecha de anulación.\n\n", a, a, a)
	for _, n := range nombres {
		fmt.Fprintf(&b, "- [[%s %s.base|%s]]\n", n, a, n)
	}
	out = append(out, FicheroFijo{Path: RutaIndiceDGSFP(anio), Contenido: b.Bytes()})
	return out, nil
}
