package vault

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
	"github.com/jocirugeda/CorreduCloud/internal/render"
)

// Store escribe ficheros en el vault (VAULT_DIR). Los datos de salud van en
// el mismo vault (obsidian-vault.md 6.2).
type Store struct {
	Dir string // VAULT_DIR
	// Ahora da la fecha de las copias "(editado AAAA-MM-DD)"; por defecto
	// time.Now.
	Ahora func() time.Time
}

var (
	_ ports.VaultStore = Store{}
	_ ports.VaultNotas = Store{}
)

// CopiarFichero implementa ports.VaultStore.
func (s Store) CopiarFichero(ctx context.Context, origen string, destino ports.RutaVault) (ports.FicheroVault, error) {
	if err := ctx.Err(); err != nil {
		return ports.FicheroVault{}, err
	}
	raiz := s.Dir
	if raiz == "" {
		return ports.FicheroVault{}, infra(errors.New("vault no configurado (VAULT_DIR)"), "copiar %s", origen)
	}

	rel, err := Ruta(destino.Segmentos...)
	if err != nil {
		return ports.FicheroVault{}, infra(err, "copiar %s", origen)
	}
	final, err := dentro(raiz, rel)
	if err != nil {
		return ports.FicheroVault{}, infra(err, "copiar %s", origen)
	}

	if err := os.MkdirAll(filepath.Dir(final), 0o750); err != nil {
		return ports.FicheroVault{}, infra(err, "crear carpeta de %s", rel)
	}
	sum, err := escribirAtomico(origen, final)
	if err != nil {
		return ports.FicheroVault{}, infra(err, "copiar %s a %s", origen, rel)
	}
	return ports.FicheroVault{Path: rel, SHA256: sum}, nil
}

// Ruta une los segmentos saneados con "/" (formato de documento.vault_path).
func Ruta(segmentos ...string) (string, error) {
	if len(segmentos) == 0 {
		return "", errors.New("ruta vacía")
	}
	limpios := make([]string, len(segmentos))
	for i, seg := range segmentos {
		limpios[i] = render.SanearSegmento(seg)
	}
	return path.Join(limpios...), nil
}

// dentro devuelve la ruta absoluta de rel en raiz y comprueba que no se sale.
func dentro(raiz, rel string) (string, error) {
	abs, err := filepath.Abs(raiz)
	if err != nil {
		return "", fmt.Errorf("raíz del vault %s: %w", raiz, err)
	}
	final := filepath.Join(abs, filepath.FromSlash(rel))
	r, err := filepath.Rel(abs, final)
	if err != nil || r == "." || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("la ruta %q queda fuera del vault", rel)
	}
	return final, nil
}

// escribirAtomico copia origen a final mediante un temporal en la misma
// carpeta y un renombrado, para que Obsidian nunca vea el fichero a medias.
// Si final ya tiene el mismo contenido no lo toca. Devuelve el SHA-256.
func escribirAtomico(origen, final string) (string, error) {
	in, err := os.Open(origen) //nolint:gosec // fichero del buzón, nombre validado por el lector
	if err != nil {
		return "", err
	}
	defer in.Close() //nolint:errcheck // solo lectura
	sum, _, err := escribir(in, final)
	return sum, err
}

// escribir vuelca in en final de forma atómica, salvo que final ya tenga el
// mismo contenido. Devuelve el SHA-256 y si ha escrito.
func escribir(in io.Reader, final string) (string, bool, error) {
	tmp, err := os.CreateTemp(filepath.Dir(final), ".correducloud-*.tmp")
	if err != nil {
		return "", false, err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // no existe ya si se renombró

	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, h), in); err != nil {
		_ = tmp.Close() // ya hay un error que devolver
		return "", false, err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close() // ya hay un error que devolver
		return "", false, err
	}
	if err := tmp.Close(); err != nil {
		return "", false, err
	}
	sum := hex.EncodeToString(h.Sum(nil))

	if actual, err := sha256Fichero(final); err == nil && actual == sum {
		return sum, false, nil // mismo contenido: no se reescribe
	}
	if err := os.Chmod(tmp.Name(), 0o640); err != nil {
		return "", false, err
	}
	if err := os.Rename(tmp.Name(), final); err != nil {
		return "", false, err
	}
	return sum, true, nil
}

func sha256Fichero(p string) (string, error) {
	f, err := os.Open(p) //nolint:gosec // ruta dentro del vault
	if err != nil {
		return "", err
	}
	defer f.Close() //nolint:errcheck // solo lectura
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func infra(err error, format string, args ...any) error {
	return fmt.Errorf("%w: %s: %w", ports.ErrInfraestructura, fmt.Sprintf(format, args...), err)
}
