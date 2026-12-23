package vault_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/vault"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

func almacen(t *testing.T) vault.Store {
	t.Helper()
	return vault.Store{
		Dir:   t.TempDir(),
		Ahora: func() time.Time { return time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC) },
	}
}

func sha(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func leer(t *testing.T, s vault.Store, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(s.Dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func escribirFichero(t *testing.T, s vault.Store, rel, contenido string) {
	t.Helper()
	p := filepath.Join(s.Dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(contenido), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestEscribirNota(t *testing.T) {
	ctx := context.Background()
	s := almacen(t)
	const rel = "Clientes/A - B/A - B.md"

	res, err := s.EscribirNota(ctx, rel, []byte("v1"), "")
	if err != nil || !res.Escrita || res.SHA256 != sha("v1") || res.CopiaEditada != "" {
		t.Fatalf("primera escritura: %+v, %v", res, err)
	}

	// Mismo contenido: no se toca el fichero ni la carpeta.
	dir := filepath.Join(s.Dir, "Clientes", "A - B")
	antes, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	res, err = s.EscribirNota(ctx, rel, []byte("v1"), sha("v1"))
	if err != nil || res.Escrita {
		t.Fatalf("sin cambios: %+v, %v", res, err)
	}
	if despues, _ := os.Stat(dir); !despues.ModTime().Equal(antes.ModTime()) {
		t.Error("la carpeta cambió sin cambios en la nota")
	}

	// Contenido nuevo sobre la versión publicada: se sobrescribe.
	res, err = s.EscribirNota(ctx, rel, []byte("v2"), sha("v1"))
	if err != nil || !res.Escrita || res.CopiaEditada != "" || leer(t, s, rel) != "v2" {
		t.Fatalf("actualización: %+v, %v", res, err)
	}

	// Editada por un usuario: se conserva su versión.
	escribirFichero(t, s, rel, "v2 con notas del usuario")
	res, err = s.EscribirNota(ctx, rel, []byte("v3"), sha("v2"))
	want := "Clientes/A - B/A - B (editado 2026-12-06).md"
	if err != nil || res.CopiaEditada != want || leer(t, s, rel) != "v3" || leer(t, s, want) != "v2 con notas del usuario" {
		t.Fatalf("editada: %+v, %v", res, err)
	}

	// Otra edición el mismo día: segunda copia.
	escribirFichero(t, s, rel, "otra edición")
	res, err = s.EscribirNota(ctx, rel, []byte("v4"), sha("v3"))
	if err != nil || res.CopiaEditada != "Clientes/A - B/A - B (editado 2026-12-06 2).md" {
		t.Fatalf("segunda copia: %+v, %v", res, err)
	}

	// Un fichero que no generó el publicador (sin versión publicada) se conserva.
	escribirFichero(t, s, "Clientes/C.md", "del usuario")
	res, err = s.EscribirNota(ctx, "Clientes/C.md", []byte("generada"), "")
	if err != nil || res.CopiaEditada == "" {
		t.Fatalf("fichero ajeno: %+v, %v", res, err)
	}
}

func TestEscribirNotaFueraDelVault(t *testing.T) {
	s := almacen(t)
	for _, rel := range []string{"../fuera.md", "/abs.md", "a/../../b.md", "", `a\b.md`, "a//b.md"} {
		_, err := s.EscribirNota(context.Background(), rel, []byte("x"), "")
		if !errors.Is(err, ports.ErrInfraestructura) {
			t.Errorf("%q: error = %v", rel, err)
		}
	}
	if _, err := (vault.Store{}).EscribirNota(context.Background(), "a.md", nil, ""); err == nil {
		t.Error("sin VAULT_DIR debería fallar")
	}
}

func TestRetirarNota(t *testing.T) {
	ctx := context.Background()
	s := almacen(t)
	escribirFichero(t, s, "a.md", "v1")
	if copia, err := s.RetirarNota(ctx, "a.md", sha("v1")); err != nil || copia != "" {
		t.Fatalf("retirar: %q, %v", copia, err)
	}
	if ok, _ := s.Existe(ctx, "a.md"); ok {
		t.Error("la nota sigue existiendo")
	}
	if _, err := s.RetirarNota(ctx, "a.md", sha("v1")); err != nil {
		t.Errorf("retirar una que ya no está: %v", err)
	}

	escribirFichero(t, s, "b.md", "editada")
	copia, err := s.RetirarNota(ctx, "b.md", sha("v1"))
	if err != nil || copia != "b (editado 2026-12-06).md" || leer(t, s, copia) != "editada" {
		t.Fatalf("retirar editada: %q, %v", copia, err)
	}
}

func TestMoverCarpeta(t *testing.T) {
	ctx := context.Background()
	s := almacen(t)
	escribirFichero(t, s, "Clientes/Viejo/Documentación/dni.pdf", "dni")

	movida, err := s.MoverCarpeta(ctx, "Clientes/Viejo", "Clientes/Nuevo")
	if err != nil || !movida || leer(t, s, "Clientes/Nuevo/Documentación/dni.pdf") != "dni" {
		t.Fatalf("mover: %v, %v", movida, err)
	}
	if movida, err := s.MoverCarpeta(ctx, "Clientes/Viejo", "Clientes/Nuevo"); err != nil || movida {
		t.Errorf("mover una que ya no existe: %v, %v", movida, err)
	}

	escribirFichero(t, s, "Clientes/Otro/x.md", "x")
	if _, err := s.MoverCarpeta(ctx, "Clientes/Otro", "Clientes/Nuevo"); !errors.Is(err, ports.ErrInfraestructura) {
		t.Errorf("destino existente: %v", err)
	}
}

func TestBootstrapAuxiliares(t *testing.T) {
	ctx := context.Background()
	s := almacen(t)
	if ok, err := s.EscribirSiNoExiste(ctx, "Paneles/X.base", []byte("1")); err != nil || !ok {
		t.Fatalf("escribir: %v, %v", ok, err)
	}
	if ok, err := s.EscribirSiNoExiste(ctx, "Paneles/X.base", []byte("2")); err != nil || ok || leer(t, s, "Paneles/X.base") != "1" {
		t.Fatalf("no sobrescribir: %v, %v", ok, err)
	}
	if err := s.AsegurarCarpeta(ctx, "Clientes"); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.Existe(ctx, "Clientes"); err != nil || !ok {
		t.Errorf("existe: %v, %v", ok, err)
	}
	if err := s.ComprobarEscritura(ctx); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.Existe(ctx, ".correducloud-prueba"); ok {
		t.Error("queda el fichero de prueba")
	}
}

func TestSustituirSiCoincide(t *testing.T) {
	ctx := context.Background()
	s := almacen(t)
	sha := func(b string) string { h := sha256.Sum256([]byte(b)); return hex.EncodeToString(h[:]) }
	if ok, err := s.SustituirSiCoincide(ctx, "Paneles/X.base", []byte("2"), []string{sha("1")}); err != nil || ok {
		t.Fatalf("sin fichero no escribe: %v, %v", ok, err)
	}
	if _, err := s.EscribirSiNoExiste(ctx, "Paneles/X.base", []byte("1")); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.SustituirSiCoincide(ctx, "Paneles/X.base", []byte("2"), []string{sha("0")}); err != nil || ok || leer(t, s, "Paneles/X.base") != "1" {
		t.Fatalf("editado (otra versión): no se toca: %v, %v", ok, err)
	}
	if ok, err := s.SustituirSiCoincide(ctx, "Paneles/X.base", []byte("2"), []string{sha("0"), sha("1")}); err != nil || !ok || leer(t, s, "Paneles/X.base") != "2" {
		t.Fatalf("versión anterior: se sustituye: %v, %v", ok, err)
	}
}
