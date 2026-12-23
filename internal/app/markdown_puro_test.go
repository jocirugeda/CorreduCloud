package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/render"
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
		"Paneles/Vencimientos.base": "filters:\n  and:\n    - tipo == \"cliente\"\nviews:\n  - type: table\n    name: Todos\n    order: [file.name, note.tipo]\n",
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
		"Paneles/Actualización.md",
		"Paneles/Vencimientos.md",
		"_EIAC/Adjuntos/S1/parte.pdf",
		"_EIAC/Informes/2026-12-06 f.xml (ab).md",
	}
	if got := visibles(t, dir); !slices.Equal(got, want) {
		t.Errorf("ficheros = %q\nwant %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(dir, MarcaMarkdownPuro)); err != nil {
		t.Errorf("falta la marca: %v", err)
	}
	if res.Notas != 6 || res.Ficheros != 1 || res.Escritos != 7 || res.Enlaces != 3 || res.SinResolver != 0 ||
		res.Paneles != 1 || res.FilasPaneles != 1 || res.AvisosPaneles != 0 {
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
	if !strings.Contains(inicio, "- [Vencimientos](Paneles/Vencimientos.md)") {
		t.Errorf("Inicio sin el panel:\n%s", inicio)
	}
	if panel := leer(t, dir, "Paneles/Vencimientos.md"); !strings.Contains(panel, "## Todos (1)") ||
		!strings.Contains(panel, "| [A - Uno](../Clientes/A%20-%20Uno/A%20-%20Uno.md) | cliente |") {
		t.Errorf("panel:\n%s", panel)
	}
	if leer(t, dir, "_EIAC/Adjuntos/S1/parte.pdf") != "%PDF" {
		t.Error("los adjuntos se copian tal cual")
	}

	// Sin cambios no escribe nada.
	if res, err := e.Exportar(ctx); err != nil || res.Escritos != 0 || res.Iguales != 7 {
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
	if res, err := (&Replicador{Dir: dir, Destino: d, Marca: MarcaMarkdownPuro}).Replicar(ctx); err != nil || res.Subidos != 6 {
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

func TestExportadorMarkdownBorradoMasivo(t *testing.T) {
	ctx := context.Background()
	vault := t.TempDir()
	ficheros := map[string]string{".obsidian/app.json": "{}", "Inicio.md": "# Inicio"}
	for i := range 2 * MinBorradoMasivo {
		ficheros["Clientes/C"+strings.Repeat("x", i+1)+"/ficha.md"] = "ficha"
	}
	escribir(t, vault, ficheros)
	dir := filepath.Join(t.TempDir(), "md")
	if _, err := (&ExportadorMarkdown{Vault: vault, Dir: dir}).Exportar(ctx); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(vault, "Clientes")); err != nil { // vault a medio montar
		t.Fatal(err)
	}
	if _, err := (&ExportadorMarkdown{Vault: vault, Dir: dir}).Exportar(ctx); !errors.Is(err, ErrBorradoMasivo) {
		t.Fatalf("error = %v, want ErrBorradoMasivo", err)
	}
	if n := len(visibles(t, dir)); n != 2*MinBorradoMasivo+2 { // y Inicio.md y Paneles/Actualización.md
		t.Errorf("no debe borrar nada: quedan %d", n)
	}
	if res, err := (&ExportadorMarkdown{Vault: vault, Dir: dir, Forzar: true}).Exportar(ctx); err != nil || res.Borrados != 2*MinBorradoMasivo {
		t.Errorf("con Forzar: %+v, %v", res, err)
	}
}

func TestExportadorMarkdownEnlacesYMarcas(t *testing.T) {
	ctx := context.Background()
	vault := t.TempDir()
	escribir(t, vault, map[string]string{".obsidian/app.json": "{}", "Inicio.md": "# Inicio"})

	// MARKDOWN_DIR como enlace simbólico a una carpeta del vault.
	enlace := filepath.Join(t.TempDir(), "md")
	if err := os.Symlink(filepath.Join(vault, ".obsidian"), enlace); err != nil {
		t.Fatal(err)
	}
	if _, err := (&ExportadorMarkdown{Vault: vault, Dir: filepath.Join(enlace, "sub")}).Exportar(ctx); err == nil {
		t.Error("un MARKDOWN_DIR que apunta dentro del vault debe rechazarse")
	}

	// Una marca que no es un fichero no vale.
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, MarcaMarkdownPuro), 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := (&ExportadorMarkdown{Vault: vault, Dir: dir}).Exportar(ctx); !errors.Is(err, ErrDestinoAjeno) {
		t.Errorf("marca carpeta: %v", err)
	}

	// Replicador: .obsidian debe ser carpeta y la marca propia, fichero.
	falso := t.TempDir()
	escribir(t, falso, map[string]string{".obsidian": "soy un fichero", "a.md": "a"})
	if _, err := (&Replicador{Dir: falso, Destino: nuevoDestino()}).Replicar(ctx); !errors.Is(err, ErrNoEsVault) {
		t.Errorf(".obsidian fichero: %v", err)
	}
	if _, err := (&Replicador{Dir: vault, Destino: nuevoDestino(), Marca: ".obsidian"}).Replicar(ctx); err != nil {
		t.Errorf("Marca \".obsidian\" explícita con la carpeta: %v", err)
	}
	if _, err := (&Replicador{Dir: dir, Destino: nuevoDestino(), Marca: MarcaMarkdownPuro}).Replicar(ctx); !errors.Is(err, ErrNoEsVault) {
		t.Errorf("marca carpeta en la réplica: %v", err)
	}
}

func TestExportadorMarkdownPanelConNombreOcupado(t *testing.T) {
	ctx := context.Background()
	vault := t.TempDir()
	escribir(t, vault, map[string]string{
		".obsidian/app.json":    "{}",
		"Paneles/Clientes.md":   "# Mis clientes\n",
		"Paneles/Clientes.base": "views:\n  - type: table\n",
		"Paneles/Otro.base":     "views:\n  - type: table\n",
		"Paneles/otro.md":       "# otro (solo cambia la mayúscula)\n",
		"Nota.md":               "[[Clientes.base]] y [[Otro.base]]\n",
	})
	dir := filepath.Join(t.TempDir(), "md")
	res, err := (&ExportadorMarkdown{Vault: vault, Dir: dir}).Exportar(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Paneles != 0 {
		t.Errorf("con el nombre ocupado no se publica el panel: %+v", res)
	}
	if got := leer(t, dir, "Paneles/Clientes.md"); got != "# Mis clientes\n" {
		t.Errorf("la nota gana al panel:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "Paneles/Otro.md")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("colisión sin distinguir mayúsculas: %v", err)
	}
	if nota := leer(t, dir, "Nota.md"); strings.Contains(nota, "](") {
		t.Errorf("[[X.base]] sin panel publicado queda como texto:\n%s", nota)
	}
}

// Paneles partidos (ADR 0009): un índice y un fichero por mes o compañía; un
// cambio solo reescribe su parte y el índice, y la fecha solo cambia
// Paneles/Actualización.md. Los DGSFP sin año son un índice de ejercicios.
func TestExportadorMarkdownPanelesPartidos(t *testing.T) {
	ctx := context.Background()
	vault := t.TempDir()
	fijos, err := render.Estaticos()
	if err != nil {
		t.Fatal(err)
	}
	ficheros := map[string]string{".obsidian/app.json": "{}", "Inicio.md": "# Inicio"}
	for _, f := range fijos {
		if f.Path == "Paneles/Recibos pendientes.base" || f.Path == "Paneles/DGSFP/Volumen por entidad.base" {
			ficheros[f.Path] = string(f.Contenido)
		}
	}
	anual, err := render.PanelesDGSFPAnio(2025)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range anual {
		if strings.HasSuffix(f.Path, "Volumen por entidad 2025.base") {
			ficheros[f.Path] = string(f.Contenido)
		}
	}
	recibo := func(numero, cia, estado, efecto string) string {
		return "---\ntipo: recibo\nnumero_recibo: \"" + numero + "\"\ncompania: \"" + cia + "\"\nestado: " + estado +
			"\nfecha_efecto: " + efecto + "\nprima_total: 100.00\ncomision: 10.00\n---\n\n# " + numero + "\n"
	}
	ficheros["Clientes/A/Pólizas/P/Recibos/2026/R1.md"] = recibo("R1", "MAPFRE", "PENDIENTE", "2026-01-10")
	ficheros["Clientes/A/Pólizas/P/Recibos/2026/R2.md"] = recibo("R2", "MAPFRE", "PENDIENTE", "2026-02-10")
	ficheros["Clientes/A/Pólizas/P/Recibos/2026/R3.md"] = recibo("R3", "AXA", "DEVUELTO", "2026-02-15")
	ficheros["Clientes/A/Pólizas/P/Recibos/2026/R4.md"] = recibo("R4", "AXA", "COBRADO", "2026-02-20")
	escribir(t, vault, ficheros)

	hoy := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	dir := filepath.Join(t.TempDir(), "md")
	e := &ExportadorMarkdown{Vault: vault, Dir: dir, Ahora: func() time.Time { return hoy }}
	res, err := e.Exportar(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"Paneles/Recibos pendientes.md",
		"Paneles/Recibos pendientes/2026-01.md",
		"Paneles/Recibos pendientes/2026-02.md",
		"Paneles/Recibos devueltos/2026-02.md",
		"Paneles/Recibos pendientes por compañía/MAPFRE.md",
		"Paneles/Recibos pendientes por compañía/AXA.md",
		"Paneles/DGSFP/Volumen por entidad.md",
		"Paneles/DGSFP/2025/Volumen por entidad 2025.md",
		"Paneles/Actualización.md",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("falta %s: %v", rel, err)
		}
	}
	if res.PartesPaneles != 5 || res.BytesEscritos == 0 {
		t.Errorf("resumen = %+v", res)
	}
	indice := leer(t, dir, "Paneles/Recibos pendientes.md")
	if strings.Contains(indice, "2026-12-23") || !strings.Contains(indice, "[2026-02](Recibos%20pendientes/2026-02.md) | 1 |") ||
		!strings.Contains(indice, "[MAPFRE](Recibos%20pendientes%20por%20compa%C3%B1%C3%ADa/MAPFRE.md) | 2 |") {
		t.Errorf("índice:\n%s", indice)
	}
	if parte := leer(t, dir, "Paneles/Recibos pendientes por compañía/MAPFRE.md"); !strings.Contains(parte, "[R1](../../Clientes/A/P%C3%B3lizas/P/Recibos/2026/R1.md)") ||
		!strings.Contains(parte, "Suma: 200.00") || !strings.Contains(parte, "[Recibos pendientes](../Recibos%20pendientes.md)") {
		t.Errorf("parte de MAPFRE:\n%s", parte)
	}
	if dgsfp := leer(t, dir, "Paneles/DGSFP/Volumen por entidad.md"); !strings.Contains(dgsfp, "[Volumen por entidad 2025](2025/Volumen%20por%20entidad%202025.md)") {
		t.Errorf("índice DGSFP:\n%s", dgsfp)
	}
	if !strings.Contains(leer(t, dir, "Paneles/Actualización.md"), "2026-12-23") {
		t.Error("Actualización.md sin la fecha")
	}

	// Otro día, sin cambios: solo Actualización.md.
	hoy = hoy.AddDate(0, 0, 1)
	if res, err := e.Exportar(ctx); err != nil || res.Escritos != 1 {
		t.Errorf("otro día sin cambios: %+v, %v", res, err)
	}

	// Se cobra R1: su mes desaparece y cambian el índice y la parte de MAPFRE
	// (la nota de R1, sin propiedades en Markdown puro, no cambia).
	escribir(t, vault, map[string]string{"Clientes/A/Pólizas/P/Recibos/2026/R1.md": recibo("R1", "MAPFRE", "COBRADO", "2026-01-10")})
	res, err = e.Exportar(ctx)
	if err != nil || res.Escritos != 2 || res.Borrados != 1 {
		t.Errorf("tras cobrar R1: %+v, %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Paneles/Recibos pendientes/2026-01.md")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("el mes sin pendientes debe borrarse: %v", err)
	}
}
