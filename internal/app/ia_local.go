package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
	"github.com/jocirugeda/CorreduCloud/internal/render"
)

// MarcaIALocal identifica un directorio generado por ExportadorIA: solo se
// vacía un directorio que la lleve (o uno vacío).
const MarcaIALocal = ".correducloud-ia"

// ErrDestinoAjenoIA impide generar la wiki en un directorio con contenido que
// no generó ExportadorIA: la generación borra lo que no es suyo.
var ErrDestinoAjenoIA = errors.New("el directorio de la wiki IA_LOCAL tiene ficheros que no son suyos (falta " + MarcaIALocal + "): no se genera")

// ErrCorpusVacio detiene una generación sin clientes ni pólizas: sería una
// base de datos vacía o equivocada, y vaciaría la wiki.
var ErrCorpusVacio = errors.New("la cartera está vacía (sin clientes ni pólizas): no se genera la wiki IA_LOCAL")

// ExportadorIA genera en Dir la wiki de la cartera para una IA local (canal
// IA_LOCAL, ADR 0006) con render.WikiIA, a partir de la base de datos (no
// del vault): fichas de clientes, pólizas, compañías y ramos, resúmenes ya
// calculados, un glosario y un AGENTS.md, con los datos personales
// minimizados según Privacidad.
//
// Como ExportadorMarkdown: solo escribe lo que cambia (escritura atómica,
// ficheros 0600), borra lo que ya no sale de la cartera y no vacía más de la
// mitad de Dir sin Forzar.
type ExportadorIA struct {
	Repo       ports.CorpusIARepo
	Dir        string // IA_LOCAL_DIR
	Privacidad render.PrivacidadIA
	// Excluir son directorios que Dir no puede contener ni estar dentro de
	// ellos (VAULT_DIR, MARKDOWN_DIR): se podarían mutuamente.
	Excluir []string
	Forzar  bool
}

// ResumenIA cuenta lo hecho en una generación.
type ResumenIA struct {
	render.ResumenWikiIA
	Escritos, Iguales, Borrados int
	BytesEscritos               int64 // de los ficheros escritos (ADR 0009)
}

// Exportar deja Dir al día con la cartera.
func (e *ExportadorIA) Exportar(ctx context.Context) (ResumenIA, error) {
	var res ResumenIA
	dir, err := e.ruta()
	if err != nil {
		return res, err
	}
	corpus, err := e.Repo.CorpusIA(ctx)
	if err != nil {
		return res, fmt.Errorf("wiki IA_LOCAL: leer la cartera: %w", err)
	}
	if len(corpus.Clientes) == 0 && len(corpus.Polizas) == 0 {
		return res, ErrCorpusVacio
	}
	if err := prepararDestino(dir, MarcaIALocal, ErrDestinoAjenoIA, "canal IA_LOCAL"); err != nil {
		return res, err
	}
	// Temporales de una generación interrumpida: ocultos (podarDestino no los
	// ve) y con datos personales.
	if err := borrarTemporales(dir); err != nil {
		return res, err
	}
	generado, resumen := render.WikiIA(corpus, e.Privacidad)
	res.ResumenWikiIA = resumen
	salida := make(map[string]string, len(generado))
	for rel := range generado {
		salida[rel] = ""
	}

	if !e.Forzar {
		_, existentes, err := listarVisibles(dir)
		if err != nil {
			return res, err
		}
		sobran := 0
		for _, rel := range existentes {
			if _, ok := salida[rel]; !ok {
				sobran++
			}
		}
		if sobran > MinBorradoMasivo && 2*sobran > len(existentes) {
			return res, fmt.Errorf("%w (%d de %d en %s)", ErrBorradoMasivo, sobran, len(existentes), dir)
		}
	}

	rutas := make([]string, 0, len(generado))
	for rel := range generado {
		rutas = append(rutas, rel)
	}
	sort.Strings(rutas)
	for _, rel := range rutas {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		if err := quitarFicherosEnElCamino(dir, rel); err != nil {
			return res, err
		}
		cambiado, err := escribirSiCambia(filepath.Join(dir, filepath.FromSlash(rel)), generado[rel])
		if err != nil {
			return res, err
		}
		if cambiado {
			res.Escritos++
			res.BytesEscritos += int64(len(generado[rel]))
		} else {
			res.Iguales++
		}
	}
	res.Borrados, err = podarDestino(dir, salida)
	return res, err
}

// borrarTemporales borra los ficheros .correducloud-*.tmp que deja
// escribirSiCambia si el proceso se interrumpe.
func borrarTemporales(dir string) error {
	return filepath.WalkDir(dir, func(abs string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() && strings.HasPrefix(d.Name(), ".correducloud-") && strings.HasSuffix(d.Name(), ".tmp") {
			return os.Remove(abs)
		}
		return nil
	})
}

func (e *ExportadorIA) ruta() (string, error) {
	if e.Dir == "" {
		return "", errors.New("wiki IA_LOCAL: falta IA_LOCAL_DIR")
	}
	if e.Privacidad != "" && !render.PrivacidadIAValida(string(e.Privacidad)) {
		return "", fmt.Errorf("wiki IA_LOCAL: privacidad %q desconocida (minimizada o seudonimizada)", e.Privacidad)
	}
	dir, err := filepath.Abs(e.Dir)
	if err != nil {
		return "", err
	}
	dirReal := rutaReal(dir)
	for _, otro := range e.Excluir {
		if otro == "" {
			continue
		}
		abs, err := filepath.Abs(otro)
		if err != nil {
			return "", err
		}
		otroReal := rutaReal(abs)
		if dentroODebajo(dir, abs) || dentroODebajo(abs, dir) ||
			dentroODebajo(dirReal, otroReal) || dentroODebajo(otroReal, dirReal) {
			return "", fmt.Errorf("wiki IA_LOCAL: IA_LOCAL_DIR (%s) y %s no pueden estar uno dentro del otro", dir, abs)
		}
	}
	return dir, nil
}
