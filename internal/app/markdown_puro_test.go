package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func leer(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func visibles(t *testing.T, dir string) []string {
	t.Helper()
	_, fs, err := listarVisibles(dir)
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

func TestExportadorMarkdown(t *testing.T) {
	ctx := context.Background()
	vault := t.TempDir()
	escribir(t, vault, map[string]string{
		".obsidian/app.json":        "{}",
		"Inicio.md":                 "# Inicio\n\n- [[Vencimientos.base|Vencimientos]]\n",
		"Paneles/Vencimientos.base": "filters: {}",
		"Clientes/A - Uno/A - Uno.md": "---\ntipo: cliente\ntags:\n  - x/y\n---\n\n# A - Uno\n\n" +
			"> [!warning] No editar.\n\n| Póliza | [[P1 (auto)]] |\n",
		"Clientes/A - Uno/Pólizas/P1 (auto)/P1 (auto).md": "# P1\n\nTomador: [[A - Uno]]\n",
		"Clientes/A - Uno/.nota.md.tmp":                   "a medias",
		"_EIAC/Informes/2026-12-06 f.xml (ab).md":         "# Informe\n",
		"_EIAC/Adjuntos/S1/parte.pdf":                     "%PDF",
	})
	dir := filepath.Join(t.TempDir(), "md") // no existe todavía
	e := &ExportadorMarkdown{Vault: vault, Dir: dir}

	res, err := e.Exportar(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Clientes/A - Uno/A - Uno.md",
		"Clientes/A - Uno/Pólizas/P1 (auto)/P1 (auto).md",
		"Inicio.md",
		"_EIAC/Adjuntos/S1/parte.pdf",
		"_EIAC/Informes/2026-12-06 f.xml (ab).md",
	}
	if got := visibles(t, dir); !slices.Equal(got, want) {
		t.Errorf("ficheros = %q\nwant %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(dir, MarcaMarkdownPuro)); err != nil {
		t.Errorf("falta la marca: %v", err)
	}
	if res.Notas != 4 || res.Ficheros != 1 || res.Escritos != 5 || res.Enlaces != 2 || res.SinResolver != 0 {
		t.Errorf("resumen = %+v", res)
	}
	ficha := leer(t, dir, "Clientes/A - Uno/A - Uno.md")
	if strings.Contains(ficha, "tags:") || strings.Contains(ficha, "[[") || strings.Contains(ficha, "[!warning]") ||
		!strings.Contains(ficha, "| Póliza | [P1 (auto)](P%C3%B3lizas/P1%20%28auto%29/P1%20%28auto%29.md) |") {
		t.Errorf("ficha:\n%s", ficha)
	}
	if p := leer(t, dir, "Clientes/A - Uno/Pólizas/P1 (auto)/P1 (auto).md"); !strings.Contains(p, "[A - Uno](../../A%20-%20Uno.md)") {
		t.Errorf("póliza:\n%s", p)
	}
	inicio := leer(t, dir, "Inicio.md")
	if !strings.Contains(inicio, "- [A - Uno](Clientes/A%20-%20Uno/A%20-%20Uno.md)") ||
		!strings.Contains(inicio, "_EIAC/Informes/2026-12-06%20f.xml%20%28ab%29.md") || strings.Contains(inicio, ".base") {
		t.Errorf("Inicio:\n%s", inicio)
	}
	if leer(t, dir, "_EIAC/Adjuntos/S1/parte.pdf") != "%PDF" {
		t.Error("los adjuntos se copian tal cual")
	}

	// Sin cambios no escribe nada.
	if res, err := e.Exportar(ctx); err != nil || res.Escritos != 0 || res.Iguales != 5 {
		t.Errorf("segunda exportación: %+v, %v", res, err)
	}

	// Se retira la póliza: desaparece con su carpeta y su enlace queda como texto.
	if err := os.RemoveAll(filepath.Join(vault, "Clientes/A - Uno/Pólizas")); err != nil {
		t.Fatal(err)
	}
	res, err = e.Exportar(ctx)
	if err != nil || res.Borrados != 1 || res.SinResolver != 1 {
		t.Errorf("tras retirar: %+v, %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Clientes/A - Uno/Pólizas")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("la carpeta vacía debe borrarse: %v", err)
	}
	if ficha := leer(t, dir, "Clientes/A - Uno/A - Uno.md"); !strings.Contains(ficha, "| Póliza | P1 (auto) |") {
		t.Errorf("ficha:\n%s", ficha)
	}

	// Un fichero que pasa a ser carpeta.
	if err := os.Remove(filepath.Join(vault, "_EIAC/Adjuntos/S1/parte.pdf")); err != nil {
		t.Fatal(err)
	}
	escribir(t, vault, map[string]string{"_EIAC/Adjuntos/S1/parte.pdf/dentro.pdf": "x"})
	if _, err := e.Exportar(ctx); err != nil {
		t.Fatal(err)
	}
	if leer(t, dir, "_EIAC/Adjuntos/S1/parte.pdf/dentro.pdf") != "x" {
		t.Error("el fichero convertido en carpeta debe reemplazarse")
	}

	// Y se puede replicar con su marca.
	d := nuevoDestino()
	if res, err := (&Replicador{Dir: dir, Destino: d, Marca: MarcaMarkdownPuro}).Replicar(ctx); err != nil || res.Subidos != 4 {
		t.Errorf("réplica: %+v, %v", res, err)
	}
	if _, ok := d.ficheros[MarcaMarkdownPuro]; ok {
		t.Error("la marca no se replica")
	}
	if _, err := (&Replicador{Dir: dir, Destino: d}).Replicar(ctx); !errors.Is(err, ErrNoEsVault) {
		t.Errorf("sin Marca exige .obsidian/: %v", err)
	}
}

func TestExportadorMarkdownProtegeElDestino(t *testing.T) {
	ctx := context.Background()
	vault := t.TempDir()
	escribir(t, vault, map[string]string{".obsidian/app.json": "{}", "Inicio.md": "# Inicio"})

	ajeno := t.TempDir()
	escribir(t, ajeno, map[string]string{"importante.txt": "no borrar"})
	if _, err := (&ExportadorMarkdown{Vault: vault, Dir: ajeno}).Exportar(ctx); !errors.Is(err, ErrDestinoAjeno) {
		t.Errorf("directorio ajeno: %v", err)
	}
	if leer(t, ajeno, "importante.txt") != "no borrar" {
		t.Error("no debe tocar un directorio ajeno")
	}

	for _, dir := range []string{vault, filepath.Join(vault, "md"), filepath.Dir(vault)} {
		if _, err := (&ExportadorMarkdown{Vault: vault, Dir: dir}).Exportar(ctx); err == nil {
			t.Errorf("MARKDOWN_DIR %s dentro del vault o al revés: debe fallar", dir)
		}
	}

	sinObsidian := t.TempDir()
	escribir(t, sinObsidian, map[string]string{"a.md": "a"})
	if _, err := (&ExportadorMarkdown{Vault: sinObsidian, Dir: t.TempDir()}).Exportar(ctx); !errors.Is(err, ErrNoEsVault) {
		t.Errorf("sin .obsidian: %v", err)
	}
}
