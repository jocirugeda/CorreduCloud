package vault

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// raiz devuelve VAULT_DIR o un error si no está configurado.
func (s Store) raiz() (string, error) {
	if s.Dir == "" {
		return "", errors.New("vault no configurado (VAULT_DIR)")
	}
	return s.Dir, nil
}

// abs comprueba que rel queda dentro del vault y devuelve su ruta absoluta.
func (s Store) abs(rel string) (string, error) {
	raiz, err := s.raiz()
	if err != nil {
		return "", err
	}
	if rel == "" || path.IsAbs(rel) || strings.Contains(rel, `\`) {
		return "", fmt.Errorf("ruta del vault no válida: %q", rel)
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("ruta del vault no válida: %q", rel)
		}
	}
	return dentro(raiz, rel)
}

func (s Store) hoy() string {
	ahora := time.Now
	if s.Ahora != nil {
		ahora = s.Ahora
	}
	return ahora().Format(time.DateOnly)
}

// EscribirNota implementa ports.VaultNotas.
func (s Store) EscribirNota(ctx context.Context, rel string, contenido []byte, shaPublicado string) (ports.NotaEscrita, error) {
	if err := ctx.Err(); err != nil {
		return ports.NotaEscrita{}, err
	}
	final, err := s.abs(rel)
	if err != nil {
		return ports.NotaEscrita{}, infra(err, "escribir %s", rel)
	}
	if err := os.MkdirAll(filepath.Dir(final), 0o750); err != nil {
		return ports.NotaEscrita{}, infra(err, "crear carpeta de %s", rel)
	}

	res := ports.NotaEscrita{Path: rel, SHA256: sha256Bytes(contenido)}
	actual, err := sha256Fichero(final)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return ports.NotaEscrita{}, infra(err, "leer %s", rel)
	case actual == res.SHA256:
		return res, nil // mismo contenido: ni temporal ni renombrado
	case actual != shaPublicado:
		// Editada por un usuario (o no generada por el publicador).
		copia, err := s.conservar(final, rel)
		if err != nil {
			return ports.NotaEscrita{}, infra(err, "conservar la versión editada de %s", rel)
		}
		res.CopiaEditada = copia
	}

	sum, escrita, err := escribir(bytes.NewReader(contenido), final)
	if err != nil {
		return ports.NotaEscrita{}, infra(err, "escribir %s", rel)
	}
	res.SHA256, res.Escrita = sum, escrita
	return res, nil
}

// RetirarNota implementa ports.VaultNotas.
func (s Store) RetirarNota(ctx context.Context, rel, shaPublicado string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	final, err := s.abs(rel)
	if err != nil {
		return "", infra(err, "retirar %s", rel)
	}
	actual, err := sha256Fichero(final)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", nil
	case err != nil:
		return "", infra(err, "leer %s", rel)
	case actual != shaPublicado:
		copia, err := s.conservar(final, rel)
		if err != nil {
			return "", infra(err, "conservar la versión editada de %s", rel)
		}
		return copia, nil
	}
	if err := os.Remove(final); err != nil {
		return "", infra(err, "borrar %s", rel)
	}
	return "", nil
}

// conservar renombra la nota a "<nombre> (editado AAAA-MM-DD).md", con un
// número detrás si ya hay otra copia de ese día. Devuelve la ruta relativa.
func (s Store) conservar(final, rel string) (string, error) {
	ext := path.Ext(rel)
	base := strings.TrimSuffix(rel, ext) + " (editado " + s.hoy()
	for n := 1; ; n++ {
		candidato := base + ")" + ext
		if n > 1 {
			candidato = base + " " + strconv.Itoa(n) + ")" + ext
		}
		destino, err := s.abs(candidato)
		if err != nil {
			return "", err
		}
		if _, err := os.Lstat(destino); errors.Is(err, fs.ErrNotExist) {
			if err := os.Rename(final, destino); err != nil {
				return "", err
			}
			return candidato, nil
		} else if err != nil {
			return "", err
		}
	}
}

// MoverCarpeta implementa ports.VaultNotas.
func (s Store) MoverCarpeta(ctx context.Context, anterior, nueva string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	origen, err := s.abs(anterior)
	if err != nil {
		return false, infra(err, "mover %s", anterior)
	}
	destino, err := s.abs(nueva)
	if err != nil {
		return false, infra(err, "mover %s", anterior)
	}
	if _, err := os.Lstat(origen); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, infra(err, "mover %s", anterior)
	}
	if _, err := os.Lstat(destino); err == nil {
		return false, infra(fs.ErrExist, "mover %s a %s", anterior, nueva)
	}
	if err := os.MkdirAll(filepath.Dir(destino), 0o750); err != nil {
		return false, infra(err, "crear carpeta de %s", nueva)
	}
	if err := os.Rename(origen, destino); err != nil {
		return false, infra(err, "mover %s a %s", anterior, nueva)
	}
	return true, nil
}

// AsegurarCarpeta implementa ports.VaultNotas.
func (s Store) AsegurarCarpeta(ctx context.Context, rel string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir, err := s.abs(rel)
	if err != nil {
		return infra(err, "crear carpeta %s", rel)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return infra(err, "crear carpeta %s", rel)
	}
	return nil
}

// Existe implementa ports.VaultNotas.
func (s Store) Existe(ctx context.Context, rel string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	p, err := s.abs(rel)
	if err != nil {
		return false, infra(err, "comprobar %s", rel)
	}
	_, err = os.Lstat(p)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	}
	return false, infra(err, "comprobar %s", rel)
}

// EscribirSiNoExiste implementa ports.VaultNotas.
func (s Store) EscribirSiNoExiste(ctx context.Context, rel string, contenido []byte) (bool, error) {
	existe, err := s.Existe(ctx, rel)
	if err != nil || existe {
		return false, err
	}
	final, err := s.abs(rel)
	if err != nil {
		return false, infra(err, "escribir %s", rel)
	}
	if err := os.MkdirAll(filepath.Dir(final), 0o750); err != nil {
		return false, infra(err, "crear carpeta de %s", rel)
	}
	if _, _, err := escribir(bytes.NewReader(contenido), final); err != nil {
		return false, infra(err, "escribir %s", rel)
	}
	return true, nil
}

// SustituirSiCoincide implementa ports.VaultNotas.
func (s Store) SustituirSiCoincide(ctx context.Context, rel string, contenido []byte, anteriores []string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	final, err := s.abs(rel)
	if err != nil {
		return false, infra(err, "sustituir %s", rel)
	}
	actual, err := sha256Fichero(final)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, infra(err, "leer %s", rel)
	}
	if !slices.Contains(anteriores, actual) {
		return false, nil // editado o ya al día
	}
	if _, _, err := escribir(bytes.NewReader(contenido), final); err != nil {
		return false, infra(err, "sustituir %s", rel)
	}
	return true, nil
}

// ComprobarEscritura implementa ports.VaultNotas: escribe, renombra y borra
// un fichero de prueba en la raíz del vault.
func (s Store) ComprobarEscritura(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	raiz, err := s.raiz()
	if err != nil {
		return infra(err, "comprobar el vault")
	}
	if err := os.MkdirAll(raiz, 0o750); err != nil {
		return infra(err, "crear %s", raiz)
	}
	final := filepath.Join(raiz, ".correducloud-prueba")
	if _, _, err := escribir(strings.NewReader("prueba"), final); err != nil {
		return infra(err, "escribir y renombrar en %s", raiz)
	}
	if err := os.Remove(final); err != nil {
		return infra(err, "borrar %s", final)
	}
	return nil
}

func sha256Bytes(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
