package vault_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/vault"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

func origen(t *testing.T, contenido string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "origen.pdf")
	if err := os.WriteFile(p, []byte(contenido), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCopiarFichero(t *testing.T) {
	ctx := context.Background()
	s := vault.Store{Dir: t.TempDir()}
	src := origen(t, "contenido")
	destino := ports.RutaVault{Segmentos: []string{"_EIAC", "Adjuntos", "C0058-S1", "2026-11-18 M-1 parte.pdf"}}

	f, err := s.CopiarFichero(ctx, src, destino)
	if err != nil {
		t.Fatal(err)
	}
	if f.Path != "_EIAC/Adjuntos/C0058-S1/2026-11-18 M-1 parte.pdf" || len(f.SHA256) != 64 {
		t.Fatalf("copiado = %+v", f)
	}
	abs := filepath.Join(s.Dir, filepath.FromSlash(f.Path))
	if b, err := os.ReadFile(abs); err != nil || string(b) != "contenido" { //nolint:gosec // test
		t.Fatalf("leer copia: %q, %v", b, err)
	}

	// Mismo contenido: no se reescribe.
	antes := time.Now().Add(-time.Hour)
	if err := os.Chtimes(abs, antes, antes); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CopiarFichero(ctx, src, destino); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(abs); err != nil || !info.ModTime().Equal(antes) {
		t.Errorf("se ha reescrito un fichero sin cambios")
	}

	// Contenido distinto: se sustituye; sin temporales.
	f2, err := s.CopiarFichero(ctx, origen(t, "otro"), destino)
	if err != nil || f2.SHA256 == f.SHA256 {
		t.Fatalf("sustituir: %+v, %v", f2, err)
	}
	entradas, err := os.ReadDir(filepath.Dir(abs))
	if err != nil || len(entradas) != 1 {
		t.Errorf("la carpeta debe tener solo la copia: %v, %v", entradas, err)
	}

}

func TestCopiarFicheroErrores(t *testing.T) {
	ctx := context.Background()
	src := origen(t, "x")

	_, err := vault.Store{}.CopiarFichero(ctx, src, ports.RutaVault{Segmentos: []string{"a.pdf"}})
	if !errors.Is(err, ports.ErrInfraestructura) {
		t.Errorf("sin VAULT_DIR: %v", err)
	}

	s := vault.Store{Dir: t.TempDir()}
	// Los segmentos se sanean: ".." no puede salir del vault.
	f, err := s.CopiarFichero(ctx, src, ports.RutaVault{Segmentos: []string{"..", "..", "fuera.pdf"}})
	if err != nil || f.Path != "_/_/fuera.pdf" {
		t.Errorf("ruta con '..': %+v, %v", f, err)
	}

	_, err = s.CopiarFichero(ctx, filepath.Join(t.TempDir(), "no-existe"), ports.RutaVault{Segmentos: []string{"a.pdf"}})
	if !errors.Is(err, ports.ErrInfraestructura) {
		t.Errorf("origen inexistente: %v", err)
	}
}
