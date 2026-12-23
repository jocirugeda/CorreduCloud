package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/render"
)

// MarcaMarkdownPuro identifica un directorio generado por ExportadorMarkdown:
// solo se vacía un directorio que la lleve (o uno vacío), y Replicador la
// exige antes de replicarlo.
const MarcaMarkdownPuro = ".correducloud-markdown"

// ErrDestinoAjeno impide exportar a un directorio con contenido que no generó
// ExportadorMarkdown: la exportación borra lo que no corresponde al vault.
var ErrDestinoAjeno = errors.New("el directorio de la versión Markdown tiene ficheros que no son suyos (falta " + MarcaMarkdownPuro + "): no se exporta")

// ExportadorMarkdown genera la versión en Markdown puro del vault (ADR 0004)
// en Dir, que queda como copia exacta del vault con:
//
//   - las notas .md convertidas con render.MarkdownPuro (sin propiedades ni
//     etiquetas, enlaces relativos, sin callouts);
//   - Inicio.md sustituido por render.InicioMarkdownPuro (índices de clientes
//     y los últimos informes de ingesta);
//   - los paneles .base (Bases de Obsidian) evaluados con
//     render.PanelMarkdownPartido sobre las propiedades de las notas y
//     publicados como notas .md con tablas; los de render.PanelesPartidos,
//     como un índice y un fichero por mes, año o compañía, y los DGSFP sin
//     año, como un índice de sus ejercicios (ADR 0009). La fecha de los datos
//     va solo en Paneles/Actualización.md;
//   - los demás ficheros (adjuntos, documentación de usuarios) copiados tal
//     cual;
//   - sin ficheros ni carpetas ocultos.
//
// Solo escribe lo que cambia (escritura atómica) y borra de Dir lo que ya no
// sale del vault. Así se puede replicar Dir con Replicador sin subir nada que
// no haya cambiado.
type ExportadorMarkdown struct {
	Vault string // VAULT_DIR
	Dir   string // MARKDOWN_DIR
	Log   *slog.Logger
	// Forzar permite una exportación que borra más de la mitad de los
	// ficheros de Dir (ErrBorradoMasivo, como en Replicador).
	Forzar bool
	// Ahora da la fecha de los paneles (today()); por defecto, time.Now.
	Ahora func() time.Time
}

// ResumenExportacion cuenta lo hecho en una exportación.
type ResumenExportacion struct {
	Notas, Ficheros, Escritos, Iguales, Borrados int
	Enlaces, SinResolver                         int
	Paneles, FilasPaneles, AvisosPaneles         int
	// PartesPaneles son los ficheros de los paneles partidos; BytesEscritos,
	// los bytes de los ficheros escritos (los que cambian), la medida de lo
	// que se sincroniza después (ADR 0009).
	PartesPaneles int
	BytesEscritos int64
}

// Exportar deja Dir al día con el vault.
func (e *ExportadorMarkdown) Exportar(ctx context.Context) (ResumenExportacion, error) {
	var res ResumenExportacion
	vault, dir, err := e.rutas()
	if err != nil {
		return res, err
	}
	if info, err := os.Stat(filepath.Join(vault, ".obsidian")); err != nil || !info.IsDir() {
		return res, fmt.Errorf("%w (%s)", ErrNoEsVault, vault)
	}
	if err := prepararDestino(dir, MarcaMarkdownPuro, ErrDestinoAjeno, "export-markdown"); err != nil {
		return res, err
	}

	_, ficheros, err := listarVisibles(vault)
	if err != nil {
		return res, fmt.Errorf("leer el vault %s: %w", vault, err)
	}
	if len(ficheros) == 0 {
		return res, fmt.Errorf("%w (%s)", ErrVaultVacio, vault)
	}
	idx := nuevoIndiceNotas(ficheros)

	// Contenido de la versión Markdown: ruta → bytes (notas) o fichero de
	// origen (copias).
	salida := map[string]string{} // ruta → origen absoluto ("" si es nota generada)
	generado := map[string][]byte{}
	var clientes, informes, bases []string
	var notas []render.NotaPanel
	ahora := time.Now()
	if e.Ahora != nil {
		ahora = e.Ahora()
	}
	for _, rel := range ficheros {
		switch {
		case strings.EqualFold(path.Ext(rel), ".base"):
			bases = append(bases, rel) // al final, con las propiedades de todas las notas
			continue
		case rel == "Inicio.md":
			continue // se genera al final, con los índices
		case strings.EqualFold(path.Ext(rel), ".md"):
			datos, err := os.ReadFile(filepath.Join(vault, filepath.FromSlash(rel)))
			if errors.Is(err, fs.ErrNotExist) {
				continue // retirada por el publicador mientras se recorría
			}
			if err != nil {
				return res, err
			}
			notas = append(notas, render.LeerNotaPanel(rel, datos, ahora.Location()))
			md, r := render.MarkdownPuro(rel, datos, idx.resolver)
			generado[rel], salida[rel] = md, ""
			res.Notas++
			res.Enlaces += r.Enlaces
			res.SinResolver += r.SinResolver
			if esFichaCliente(rel) {
				clientes = append(clientes, rel)
			}
			if path.Dir(rel) == render.CarpetaInformes {
				informes = append(informes, rel)
			}
		default:
			salida[rel] = filepath.Join(vault, filepath.FromSlash(rel))
			res.Ficheros++
		}
	}
	// Paneles: una nota por .base, salvo que ya haya una nota con ese nombre.
	var paneles []string
	ocupadas := map[string]bool{"inicio.md": true} // sin distinguir mayúsculas, como Nextcloud
	for rel := range salida {
		ocupadas[strings.ToLower(rel)] = true
	}
	for _, rel := range bases {
		destino := render.RutaPanel(rel)
		if ocupadas[strings.ToLower(destino)] {
			e.log().WarnContext(ctx, "versión Markdown: panel sin publicar, ya hay una nota con su nombre",
				"panel", rel, "nota", destino)
			continue
		}
		// Un panel DGSFP sin año, con ejercicios: índice de sus ejercicios.
		var anuales []string
		for _, otro := range bases {
			if render.PanelDGSFPAnual(rel, otro) {
				anuales = append(anuales, render.RutaPanel(otro))
			}
		}
		if len(anuales) > 0 {
			generado[destino], salida[destino] = render.IndiceDGSFPMarkdown(rel, anuales), ""
			ocupadas[strings.ToLower(destino)] = true
			paneles = append(paneles, destino)
			res.Notas++
			res.Paneles++
			continue
		}
		datos, err := os.ReadFile(filepath.Join(vault, filepath.FromSlash(rel)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return res, err
		}
		md, partes, r := render.PanelMarkdownPartido(rel, datos, notas, idx.resolver, ahora, render.PanelesPartidos[rel])
		generado[destino], salida[destino] = md, ""
		ocupadas[strings.ToLower(destino)] = true
		paneles = append(paneles, destino)
		for _, pm := range partes {
			if ocupadas[strings.ToLower(pm.Ruta)] {
				e.log().WarnContext(ctx, "versión Markdown: parte de panel sin publicar, ya hay una nota con su nombre",
					"panel", rel, "nota", pm.Ruta)
				continue
			}
			generado[pm.Ruta], salida[pm.Ruta] = pm.Contenido, ""
			ocupadas[strings.ToLower(pm.Ruta)] = true
			res.Notas++
			res.PartesPaneles++
		}
		res.Notas++
		res.Paneles++
		res.FilasPaneles += r.Filas
		res.Enlaces += r.Enlaces
		res.SinResolver += r.SinResolver
		res.AvisosPaneles += len(r.Avisos)
		for _, a := range r.Avisos {
			e.log().WarnContext(ctx, "versión Markdown: panel incompleto", "panel", rel, "aviso", a)
		}
	}

	// La fecha de los datos, en una sola nota pequeña (ADR 0009).
	if !ocupadas[strings.ToLower(render.RutaActualizacion)] {
		generado[render.RutaActualizacion], salida[render.RutaActualizacion] = render.ActualizacionMarkdownPuro(ahora), ""
		res.Notas++
	}

	sort.Strings(clientes)
	sort.Sort(sort.Reverse(sort.StringSlice(informes))) // los más recientes primero
	sort.Strings(paneles)
	generado["Inicio.md"], salida["Inicio.md"] = render.InicioMarkdownPuro(clientes, informes, paneles), ""
	res.Notas++

	// Un vault a medio montar vaciaría la copia local (y, con -forzar, la
	// réplica): mismo umbral que Replicador.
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

	// Escritura: solo lo que cambia.
	rutas := make([]string, 0, len(salida))
	for rel := range salida {
		rutas = append(rutas, rel)
	}
	sort.Strings(rutas)
	for _, rel := range rutas {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		datos := generado[rel]
		if origen := salida[rel]; origen != "" {
			if datos, err = os.ReadFile(origen); errors.Is(err, fs.ErrNotExist) {
				delete(salida, rel)
				continue
			} else if err != nil {
				return res, err
			}
		}
		if err := quitarFicherosEnElCamino(dir, rel); err != nil {
			return res, err
		}
		cambiado, err := escribirSiCambia(filepath.Join(dir, filepath.FromSlash(rel)), datos)
		if err != nil {
			return res, err
		}
		if cambiado {
			res.Escritos++
			res.BytesEscritos += int64(len(datos))
		} else {
			res.Iguales++
		}
	}

	// Lo que sobra en Dir.
	borrados, err := podarDestino(dir, salida)
	res.Borrados = borrados
	if err != nil {
		return res, err
	}
	if res.SinResolver > 0 {
		e.log().WarnContext(ctx, "versión Markdown: enlaces sin destino publicado, quedan como texto",
			"enlaces", res.SinResolver)
	}
	return res, nil
}

func (e *ExportadorMarkdown) rutas() (vault, dir string, err error) {
	if e.Vault == "" || e.Dir == "" {
		return "", "", errors.New("versión Markdown: faltan VAULT_DIR o MARKDOWN_DIR")
	}
	if vault, err = filepath.Abs(e.Vault); err != nil {
		return "", "", err
	}
	if dir, err = filepath.Abs(e.Dir); err != nil {
		return "", "", err
	}
	// Con los enlaces simbólicos resueltos: un MARKDOWN_DIR que sea un enlace
	// al vault (o a algo dentro de él) también se rechaza.
	vaultReal, dirReal := rutaReal(vault), rutaReal(dir)
	if dentroODebajo(dir, vault) || dentroODebajo(vault, dir) ||
		dentroODebajo(dirReal, vaultReal) || dentroODebajo(vaultReal, dirReal) {
		return "", "", fmt.Errorf("versión Markdown: MARKDOWN_DIR (%s) y VAULT_DIR (%s) no pueden estar uno dentro del otro", dir, vault)
	}
	return vault, dir, nil
}

// rutaReal resuelve los enlaces simbólicos de la parte de p que existe.
func rutaReal(p string) string {
	resto := ""
	for actual := p; ; {
		if r, err := filepath.EvalSymlinks(actual); err == nil {
			return filepath.Join(r, resto)
		}
		padre := filepath.Dir(actual)
		if padre == actual {
			return p
		}
		resto = filepath.Join(filepath.Base(actual), resto)
		actual = padre
	}
}

// dentroODebajo indica si p es base o está por debajo de base.
func dentroODebajo(p, base string) bool {
	rel, err := filepath.Rel(base, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// prepararDestino crea dir con su marca (nombre de fichero), o comprueba que
// la lleva; ajeno es el error si dir tiene otro contenido.
func prepararDestino(dir, nombreMarca string, ajeno error, generador string) error {
	marca := filepath.Join(dir, nombreMarca)
	if info, err := os.Lstat(marca); err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%w (%s no es un fichero)", ajeno, marca)
		}
		return nil
	}
	entradas, err := os.ReadDir(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return err
		}
	case err != nil:
		return err
	case len(entradas) > 0:
		return fmt.Errorf("%w (%s)", ajeno, dir)
	}
	return os.WriteFile(marca, []byte("Generado por CorreduCloud ("+generador+"). Se borra y reescribe solo.\n"), 0o600)
}

// listarVisibles devuelve las carpetas y ficheros regulares no ocultos de
// raiz, con rutas relativas en formato "/" y ordenadas.
func listarVisibles(raiz string) (carpetas, ficheros []string, err error) {
	err = filepath.WalkDir(raiz, func(abs string, d fs.DirEntry, err error) error {
		if err != nil {
			if abs != raiz && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if abs == raiz {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(raiz, abs)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case d.IsDir():
			carpetas = append(carpetas, rel)
		case d.Type().IsRegular():
			ficheros = append(ficheros, rel)
		}
		return nil
	})
	return carpetas, ficheros, err
}

// esFichaCliente: Clientes/<carpeta>/<carpeta>.md.
func esFichaCliente(rel string) bool {
	partes := strings.Split(rel, "/")
	return len(partes) == 3 && partes[0] == render.CarpetaClientes && partes[2] == partes[1]+".md"
}

// quitarFicherosEnElCamino borra los ficheros de dir que ocupan el sitio de
// una carpeta de rel (en el vault, lo que era fichero ahora es carpeta).
func quitarFicherosEnElCamino(dir, rel string) error {
	actual := dir
	partes := strings.Split(rel, "/")
	for _, p := range partes[:len(partes)-1] {
		actual = filepath.Join(actual, p)
		info, err := os.Lstat(actual)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return os.Remove(actual)
		}
	}
	return nil
}

// escribirSiCambia escribe datos en abs (fichero temporal oculto + rename)
// si su contenido actual es otro. Crea las carpetas que falten.
func escribirSiCambia(abs string, datos []byte) (bool, error) {
	if actual, err := os.ReadFile(abs); err == nil && bytes.Equal(actual, datos) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
		return false, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(abs), ".correducloud-*.tmp")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // ya renombrado si todo fue bien
	if _, err := tmp.Write(datos); err != nil {
		_ = tmp.Close()
		return false, err
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	if info, err := os.Stat(abs); err == nil && info.IsDir() {
		if err := os.RemoveAll(abs); err != nil { // antes carpeta, ahora fichero
			return false, err
		}
	}
	return true, os.Rename(tmp.Name(), abs)
}

// podarDestino borra de dir los ficheros que no están en salida y las
// carpetas que quedan sin nada que publicar. Respeta los ocultos (la marca).
func podarDestino(dir string, salida map[string]string) (int, error) {
	carpetas, ficheros, err := listarVisibles(dir)
	if err != nil {
		return 0, err
	}
	necesarias := map[string]bool{}
	for rel := range salida {
		for d := path.Dir(rel); d != "."; d = path.Dir(d) {
			necesarias[d] = true
		}
	}
	borrados := 0
	for _, rel := range ficheros {
		if _, ok := salida[rel]; !ok {
			if err := os.Remove(filepath.Join(dir, filepath.FromSlash(rel))); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return borrados, err
			}
			borrados++
		}
	}
	// De las más profundas a las de arriba.
	sort.Sort(sort.Reverse(sort.StringSlice(carpetas)))
	for _, rel := range carpetas {
		if !necesarias[rel] {
			if err := os.RemoveAll(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
				return borrados, err
			}
		}
	}
	return borrados, nil
}

func (e *ExportadorMarkdown) log() *slog.Logger {
	if e.Log != nil {
		return e.Log
	}
	return slog.Default()
}

// indiceNotas resuelve los wikilinks como Obsidian: por nombre de fichero
// (las notas, sin ".md"), sin distinguir mayúsculas si no hay coincidencia
// exacta y, si hay varias, la de la misma carpeta o la primera por ruta.
type indiceNotas struct {
	exacto, minusculas map[string][]string
}

func nuevoIndiceNotas(ficheros []string) *indiceNotas {
	idx := &indiceNotas{exacto: map[string][]string{}, minusculas: map[string][]string{}}
	existentes := map[string]bool{"inicio.md": true}
	for _, rel := range ficheros {
		existentes[strings.ToLower(rel)] = true
	}
	for _, rel := range ficheros {
		if strings.EqualFold(path.Ext(rel), ".base") {
			// [[Panel.base]] lleva a la nota en que se convierte el panel, si
			// se publica (no la hay ya con ese nombre: ver Exportar).
			k := path.Base(rel)
			if existentes[strings.ToLower(render.RutaPanel(rel))] {
				continue
			}
			idx.exacto[k] = append(idx.exacto[k], render.RutaPanel(rel))
			idx.minusculas[strings.ToLower(k)] = append(idx.minusculas[strings.ToLower(k)], render.RutaPanel(rel))
			continue
		}
		base := path.Base(rel)
		claves := []string{base}
		if strings.EqualFold(path.Ext(base), ".md") {
			claves = append(claves, strings.TrimSuffix(base, path.Ext(base)))
		}
		for _, k := range claves {
			idx.exacto[k] = append(idx.exacto[k], rel)
			idx.minusculas[strings.ToLower(k)] = append(idx.minusculas[strings.ToLower(k)], rel)
		}
	}
	return idx
}

func (idx *indiceNotas) resolver(nombre, desde string) (string, bool) {
	clave := path.Base(nombre)
	candidatos := idx.exacto[clave]
	if len(candidatos) == 0 {
		candidatos = idx.minusculas[strings.ToLower(clave)]
	}
	if strings.Contains(nombre, "/") { // [[Carpeta/Nota]]: la ruta debe casar
		var conRuta []string
		for _, c := range candidatos {
			if c == nombre || strings.TrimSuffix(c, ".md") == nombre ||
				strings.HasSuffix(c, "/"+nombre) || strings.HasSuffix(strings.TrimSuffix(c, ".md"), "/"+nombre) {
				conRuta = append(conRuta, c)
			}
		}
		candidatos = conRuta
	}
	if len(candidatos) == 0 {
		return "", false
	}
	for _, c := range candidatos {
		if path.Dir(c) == path.Dir(desde) {
			return c, true
		}
	}
	return candidatos[0], true // ficheros llega ordenado
}
