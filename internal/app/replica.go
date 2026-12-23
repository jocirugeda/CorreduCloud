package app

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // suma de integridad que entiende Nextcloud (OC-Checksum), no seguridad
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// ErrVaultVacio impide replicar un vault sin notas: el destino se quedaría
// vacío (se borraría todo lo publicado), casi siempre por un VAULT_DIR mal
// configurado o sin montar.
var ErrVaultVacio = errors.New("el vault no tiene ficheros: no se replica para no vaciar el destino")

// ErrNoEsVault impide replicar un directorio que no es un vault (sin
// .obsidian/, que crea bootstrap-vault): con un VAULT_DIR equivocado la
// réplica borraría del destino todo lo publicado.
var ErrNoEsVault = errors.New("el directorio no es un vault ni una versión Markdown generada (ejecuta bootstrap-vault o export-markdown): no se replica")

// ErrBorradoMasivo detiene una réplica que borraría del destino más de la
// mitad de sus ficheros (y más de MinBorradoMasivo): casi siempre es un vault
// incompleto o mal montado. Replicador.Forzar la permite.
var ErrBorradoMasivo = errors.New("la réplica borraría más de la mitad de los ficheros del destino: no se replica sin -forzar")

// MinBorradoMasivo es el número de ficheros a borrar a partir del cual se
// aplica ErrBorradoMasivo.
const MinBorradoMasivo = 20

// Replicador publica el vault en un segundo canal (ADR 0003): deja el destino
// igual que el directorio del vault, sin estado propio.
//
//   - Sube los ficheros que faltan o cuyo SHA-1 no coincide con el del
//     destino; los iguales no se tocan, así que repetir la réplica sin cambios
//     no transfiere nada.
//   - Crea las carpetas que faltan y borra del destino lo que ya no está en el
//     vault (solo por debajo de la carpeta replicada).
//   - Ignora los ficheros y carpetas ocultos (".obsidian/", temporales del
//     publicador "….tmp" ocultos): son configuración o trabajo a medias del
//     puesto, no contenido del vault.
//
// Un fallo en un fichero no detiene el resto: se devuelven todos juntos.
type Replicador struct {
	Dir     string // VAULT_DIR
	Destino ports.DestinoReplica
	Log     *slog.Logger // nil: slog.Default()
	// Forzar permite una réplica que borra más de la mitad del destino
	// (ErrBorradoMasivo).
	Forzar bool
	// Marca es la entrada de Dir que acredita que es lo que se debe
	// replicar: ".obsidian" (por defecto) para el vault, MarcaMarkdownPuro
	// para la versión Markdown.
	Marca string
}

// ResumenReplica cuenta lo hecho en una réplica.
type ResumenReplica struct {
	Ficheros, Subidos, Iguales, Carpetas, Borrados, Fallidos int
	BytesSubidos                                             int64 // ADR 0009
}

type ficheroLocal struct {
	abs  string
	sha1 string
}

// Replicar deja el destino igual que el vault.
func (r *Replicador) Replicar(ctx context.Context) (ResumenReplica, error) {
	var res ResumenReplica
	carpetas, ficheros, err := r.leerVault()
	if err != nil {
		return res, err
	}
	res.Ficheros = len(ficheros)
	// .obsidian debe ser una carpeta; una marca propia, un fichero.
	marca := r.Marca
	if marca == "" {
		marca = ".obsidian"
	}
	carpeta := marca == ".obsidian"
	if info, err := os.Lstat(filepath.Join(r.Dir, marca)); err != nil || info.IsDir() != carpeta ||
		(!carpeta && !info.Mode().IsRegular()) {
		return res, fmt.Errorf("%w (%s sin %s)", ErrNoEsVault, r.Dir, marca)
	}
	if len(ficheros) == 0 {
		return res, fmt.Errorf("%w (%s)", ErrVaultVacio, r.Dir)
	}

	if err := r.Destino.AsegurarRaiz(ctx); err != nil {
		return res, err
	}
	remotas, err := r.Destino.Listar(ctx)
	if err != nil {
		return res, err
	}
	remoto := make(map[string]ports.EntradaRemota, len(remotas))
	for _, e := range remotas {
		remoto[e.Path] = e
	}

	var errs []error
	fallo := func(que string, err error) {
		res.Fallidos++
		errs = append(errs, fmt.Errorf("%s: %w", que, err))
		r.log().WarnContext(ctx, "réplica: fallo", "destino", r.Destino.Nombre(), "que", que, "error", err)
	}

	// 1. Lo que sobra en el destino, o tiene otro tipo (carpeta ↔ fichero).
	//    Se borra lo de más arriba: una carpeta borrada se lleva su contenido.
	var sobran []string
	for p, e := range remoto {
		_, esCarpeta := carpetas[p]
		_, esFichero := ficheros[p]
		if (e.Carpeta && !esCarpeta) || (!e.Carpeta && !esFichero) {
			sobran = append(sobran, p)
		}
	}
	sort.Strings(sobran)
	if !r.Forzar {
		if n, total := ficherosABorrar(remotas, sobran); n > MinBorradoMasivo && 2*n > total {
			return res, fmt.Errorf("%w (%d de %d)", ErrBorradoMasivo, n, total)
		}
	}
	borradas := map[string]bool{}
	for _, p := range sobran {
		if dentroDeAlguna(p, borradas) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return res, err
		}
		if err := r.Destino.Borrar(ctx, p); err != nil {
			fallo("borrar "+p, err)
			continue
		}
		borradas[p] = true
		res.Borrados++
	}
	existe := func(p string) bool {
		_, ok := remoto[p]
		return ok && !borradas[p] && !dentroDeAlguna(p, borradas)
	}

	// 2. Carpetas, de los padres a los hijos.
	nombresCarpetas := make([]string, 0, len(carpetas))
	for p := range carpetas {
		nombresCarpetas = append(nombresCarpetas, p)
	}
	sort.Strings(nombresCarpetas)
	fallidas := map[string]bool{}
	for _, p := range nombresCarpetas {
		if existe(p) {
			continue
		}
		if dentroDeAlguna(p, fallidas) {
			fallidas[p] = true
			continue
		}
		if err := ctx.Err(); err != nil {
			return res, err
		}
		if err := r.Destino.CrearCarpeta(ctx, p); err != nil {
			fallidas[p] = true
			fallo("crear carpeta "+p, err)
			continue
		}
		res.Carpetas++
	}

	// 3. Ficheros nuevos o cambiados.
	nombres := make([]string, 0, len(ficheros))
	for p := range ficheros {
		nombres = append(nombres, p)
	}
	sort.Strings(nombres)
	for _, p := range nombres {
		f := ficheros[p]
		if e, ok := remoto[p]; ok && existe(p) && e.SHA1 == f.sha1 {
			res.Iguales++
			continue
		}
		if dentroDeAlguna(p, fallidas) {
			fallo("subir "+p, errors.New("no se pudo crear su carpeta"))
			continue
		}
		if err := ctx.Err(); err != nil {
			return res, err
		}
		n, err := r.subir(ctx, p, f)
		if err != nil {
			fallo("subir "+p, err)
			continue
		}
		res.Subidos++
		res.BytesSubidos += n
	}

	return res, errors.Join(errs...)
}

// subir lee el fichero entero y sube esos mismos bytes con su SHA-1: si el
// publicador lo ha reescrito desde leerVault, se sube la versión nueva con su
// suma, en lugar de fallar por un tamaño o una suma que ya no casan.
func (r *Replicador) subir(ctx context.Context, rel string, f ficheroLocal) (int64, error) {
	datos, err := os.ReadFile(f.abs)
	if err != nil {
		return 0, err
	}
	suma := sha1.Sum(datos) //nolint:gosec // ver import
	return int64(len(datos)), r.Destino.Subir(ctx, rel, bytes.NewReader(datos), int64(len(datos)), hex.EncodeToString(suma[:]))
}

// ficherosABorrar cuenta los ficheros remotos que se borrarían (los de sobran
// y los que hay dentro de las carpetas de sobran) y el total de ficheros
// remotos.
func ficherosABorrar(remotas []ports.EntradaRemota, sobran []string) (n, total int) {
	carpetas := make(map[string]bool, len(sobran))
	for _, p := range sobran {
		carpetas[p] = true
	}
	for _, e := range remotas {
		if e.Carpeta {
			continue
		}
		total++
		if carpetas[e.Path] || dentroDeAlguna(e.Path, carpetas) {
			n++
		}
	}
	return n, total
}

// leerVault recorre el vault: carpetas y ficheros no ocultos, con su SHA-1.
func (r *Replicador) leerVault() (map[string]struct{}, map[string]ficheroLocal, error) {
	if r.Dir == "" {
		return nil, nil, errors.New("réplica: falta el directorio del vault")
	}
	carpetas := map[string]struct{}{}
	ficheros := map[string]ficheroLocal{}
	err := filepath.WalkDir(r.Dir, func(abs string, d fs.DirEntry, err error) error {
		if err != nil {
			if abs != r.Dir && errors.Is(err, fs.ErrNotExist) {
				return nil // retirado por el publicador mientras se recorría
			}
			return err
		}
		if abs == r.Dir {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(r.Dir, abs)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case d.IsDir():
			carpetas[rel] = struct{}{}
		case d.Type().IsRegular():
			suma, err := sha1Fichero(abs)
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			ficheros[rel] = ficheroLocal{abs: abs, sha1: suma}
		}
		return nil // enlaces simbólicos y otros: no se replican
	})
	if err != nil {
		return nil, nil, fmt.Errorf("leer el vault %s: %w", r.Dir, err)
	}
	return carpetas, ficheros, nil
}

func sha1Fichero(abs string) (string, error) {
	fh, err := os.Open(abs)
	if err != nil {
		return "", err
	}
	defer fh.Close() //nolint:errcheck // solo lectura
	h := sha1.New()  //nolint:gosec // ver import
	if _, err := io.Copy(h, fh); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// dentroDeAlguna indica si p está por debajo de alguna de las carpetas.
func dentroDeAlguna(p string, carpetas map[string]bool) bool {
	for d := path.Dir(p); d != "." && d != "/"; d = path.Dir(d) {
		if carpetas[d] {
			return true
		}
	}
	return false
}

func (r *Replicador) log() *slog.Logger {
	if r.Log != nil {
		return r.Log
	}
	return slog.Default()
}
