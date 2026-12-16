package app

import (
	"context"
	"crypto/sha1" //nolint:gosec // ver replica.go
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// destinoMemoria es un ports.DestinoReplica en memoria con las reglas de
// WebDAV: crear una carpeta o subir un fichero exige que exista el padre.
type destinoMemoria struct {
	carpetas map[string]bool
	ficheros map[string]string // ruta → contenido
	sumas    map[string]string // ruta → SHA-1 guardado
	ops      []string
	fallar   map[string]bool // "PUT ruta", "MKCOL ruta"…
	raiz     bool
}

func nuevoDestino() *destinoMemoria {
	return &destinoMemoria{carpetas: map[string]bool{}, ficheros: map[string]string{}, sumas: map[string]string{}, fallar: map[string]bool{}}
}

func (d *destinoMemoria) Nombre() string { return "memoria" }

func (d *destinoMemoria) AsegurarRaiz(context.Context) error { d.raiz = true; return nil }

func (d *destinoMemoria) Listar(context.Context) ([]ports.EntradaRemota, error) {
	var out []ports.EntradaRemota
	for p := range d.carpetas {
		out = append(out, ports.EntradaRemota{Path: p, Carpeta: true})
	}
	for p := range d.ficheros {
		out = append(out, ports.EntradaRemota{Path: p, SHA1: d.sumas[p]})
	}
	return out, nil
}

func (d *destinoMemoria) padre(p string) error {
	if dir := path.Dir(p); dir != "." && !d.carpetas[dir] {
		return errors.New("409: no existe " + dir)
	}
	return nil
}

func (d *destinoMemoria) CrearCarpeta(_ context.Context, p string) error {
	d.ops = append(d.ops, "MKCOL "+p)
	if d.fallar["MKCOL "+p] {
		return errors.New("fallo simulado")
	}
	if err := d.padre(p); err != nil {
		return err
	}
	d.carpetas[p] = true
	return nil
}

func (d *destinoMemoria) Subir(_ context.Context, p string, r io.Reader, tam int64, suma string) error {
	d.ops = append(d.ops, "PUT "+p)
	if d.fallar["PUT "+p] {
		return errors.New("fallo simulado")
	}
	if err := d.padre(p); err != nil {
		return err
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	if int64(len(b)) != tam || sha(string(b)) != suma {
		return errors.New("tamaño o suma incorrectos")
	}
	d.ficheros[p], d.sumas[p] = string(b), suma
	return nil
}

func (d *destinoMemoria) Borrar(_ context.Context, p string) error {
	d.ops = append(d.ops, "DELETE "+p)
	for k := range d.carpetas {
		if k == p || strings.HasPrefix(k, p+"/") {
			delete(d.carpetas, k)
		}
	}
	for k := range d.ficheros {
		if k == p || strings.HasPrefix(k, p+"/") {
			delete(d.ficheros, k)
			delete(d.sumas, k)
		}
	}
	return nil
}

func sha(s string) string {
	h := sha1.Sum([]byte(s)) //nolint:gosec // ver replica.go
	return hex.EncodeToString(h[:])
}

func escribir(t *testing.T, dir string, ficheros map[string]string) {
	t.Helper()
	for rel, contenido := range ficheros {
		abs := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(contenido), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func claves(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestReplicador(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	escribir(t, dir, map[string]string{
		"Inicio.md":                            "# Inicio",
		"Clientes/García (1)/Ficha.md":         "ficha",
		"Clientes/García (1)/Pólizas/P1/P1.md": "póliza",
		"Paneles/Vencimientos.base":            "filters: {}",
		".obsidian/app.json":                   "{}",
		"Clientes/García (1)/.nota.md.tmp":     "a medias",
		"_EIAC/Adjuntos/S1/parte amistoso.pdf": "%PDF",
	})
	d := nuevoDestino()
	r := &Replicador{Dir: dir, Destino: d}

	res, err := r.Replicar(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Clientes/García (1)/Ficha.md", "Clientes/García (1)/Pólizas/P1/P1.md", "Inicio.md",
		"Paneles/Vencimientos.base", "_EIAC/Adjuntos/S1/parte amistoso.pdf"}
	if got := claves(d.ficheros); !reflect.DeepEqual(got, want) {
		t.Errorf("ficheros replicados = %v, want %v (sin ocultos)", got, want)
	}
	if !d.raiz || res.Ficheros != 5 || res.Subidos != 5 || res.Iguales != 0 || res.Carpetas != 8 || res.Borrados != 0 {
		t.Errorf("primera réplica = %+v", res)
	}

	// Sin cambios: no se transfiere nada.
	d.ops = nil
	if res, err = r.Replicar(ctx); err != nil || res.Subidos != 0 || res.Iguales != 5 || len(d.ops) != 0 {
		t.Errorf("réplica sin cambios = %+v, %v, ops %v", res, err, d.ops)
	}

	// Cambia una nota, se borra una carpeta entera y una nota pasa a carpeta.
	escribir(t, dir, map[string]string{"Inicio.md": "# Inicio v2"})
	if err := os.RemoveAll(filepath.Join(dir, "Clientes", "García (1)", "Pólizas")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "Paneles", "Vencimientos.base")); err != nil {
		t.Fatal(err)
	}
	escribir(t, dir, map[string]string{"Paneles/Vencimientos.base/dentro.md": "ahora es carpeta"})
	d.ops = nil
	res, err = r.Replicar(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wantOps := []string{
		"DELETE Clientes/García (1)/Pólizas", // solo la carpeta de más arriba
		"DELETE Paneles/Vencimientos.base",
		"MKCOL Paneles/Vencimientos.base",
		"PUT Inicio.md",
		"PUT Paneles/Vencimientos.base/dentro.md",
	}
	if !reflect.DeepEqual(d.ops, wantOps) {
		t.Errorf("operaciones = %v\nwant %v", d.ops, wantOps)
	}
	if d.ficheros["Inicio.md"] != "# Inicio v2" || res.Borrados != 2 || res.Subidos != 2 {
		t.Errorf("tras los cambios: %+v, Inicio = %q", res, d.ficheros["Inicio.md"])
	}
}

func TestReplicadorSigueTrasUnFallo(t *testing.T) {
	dir := t.TempDir()
	escribir(t, dir, map[string]string{"a.md": "a", "b/c.md": "c", "d.md": "d", ".obsidian/app.json": "{}"})
	d := nuevoDestino()
	d.fallar["PUT a.md"] = true
	d.fallar["MKCOL b"] = true

	res, err := (&Replicador{Dir: dir, Destino: d}).Replicar(context.Background())
	if err == nil || !strings.Contains(err.Error(), "a.md") || !strings.Contains(err.Error(), "b/c.md") {
		t.Errorf("error = %v; debe nombrar a.md y b/c.md", err)
	}
	if res.Fallidos != 3 || res.Subidos != 1 || d.ficheros["d.md"] != "d" {
		t.Errorf("resumen = %+v; d.md debe subirse igualmente", res)
	}
	for _, op := range d.ops {
		if op == "PUT b/c.md" {
			t.Error("no debe intentar subir un fichero cuya carpeta no se pudo crear")
		}
	}
}

func TestReplicadorNoVaciaElDestino(t *testing.T) {
	d := nuevoDestino()
	d.carpetas["Clientes"] = true
	d.ficheros["Clientes/x.md"] = "x"
	dir := t.TempDir()
	escribir(t, dir, map[string]string{".obsidian/app.json": "{}"}) // solo ocultos

	_, err := (&Replicador{Dir: dir, Destino: d}).Replicar(context.Background())
	if !errors.Is(err, ErrVaultVacio) {
		t.Fatalf("error = %v, want ErrVaultVacio", err)
	}
	if len(d.ops) != 0 || d.ficheros["Clientes/x.md"] != "x" {
		t.Errorf("no debe tocar el destino: %v", d.ops)
	}

	if _, err := (&Replicador{Dir: filepath.Join(dir, "no-existe"), Destino: d}).Replicar(context.Background()); err == nil {
		t.Error("un VAULT_DIR inexistente debe ser un error")
	}
}

func TestReplicadorExigeUnVault(t *testing.T) {
	dir := t.TempDir()
	escribir(t, dir, map[string]string{"go.mod": "module x", "main.go": "package main"}) // sin .obsidian/
	d := nuevoDestino()
	d.ficheros["Inicio.md"] = "publicado"

	_, err := (&Replicador{Dir: dir, Destino: d}).Replicar(context.Background())
	if !errors.Is(err, ErrNoEsVault) {
		t.Fatalf("error = %v, want ErrNoEsVault", err)
	}
	if len(d.ops) != 0 || d.raiz {
		t.Errorf("no debe tocar el destino: %v", d.ops)
	}
}

func TestReplicadorBorradoMasivo(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	vault := map[string]string{".obsidian/app.json": "{}", "Inicio.md": "# Inicio"}
	for i := range 2 * MinBorradoMasivo {
		vault[fmt.Sprintf("Clientes/C%02d/ficha.md", i)] = "ficha"
	}
	escribir(t, dir, vault)
	d := nuevoDestino()
	if _, err := (&Replicador{Dir: dir, Destino: d}).Replicar(ctx); err != nil {
		t.Fatal(err)
	}

	// Vault a medio montar: solo queda Inicio.md.
	if err := os.RemoveAll(filepath.Join(dir, "Clientes")); err != nil {
		t.Fatal(err)
	}
	d.ops = nil
	_, err := (&Replicador{Dir: dir, Destino: d}).Replicar(ctx)
	if !errors.Is(err, ErrBorradoMasivo) {
		t.Fatalf("error = %v, want ErrBorradoMasivo", err)
	}
	if len(d.ops) != 0 {
		t.Errorf("no debe borrar nada: %v", d.ops)
	}

	res, err := (&Replicador{Dir: dir, Destino: d, Forzar: true}).Replicar(ctx)
	if err != nil || res.Borrados != 1 || len(d.ficheros) != 1 {
		t.Errorf("con Forzar: %+v, %v, quedan %v", res, err, claves(d.ficheros))
	}
}
