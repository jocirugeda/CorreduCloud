package app_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/jocirugeda/CorreduCloud/internal/app"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

type corpusFalso struct {
	corpus ports.CorpusIA
	err    error
}

func (c *corpusFalso) CorpusIA(context.Context) (ports.CorpusIA, error) { return c.corpus, c.err }

// carteraIA tiene n clientes, cada uno tomador de una póliza.
func carteraIA(n int) ports.CorpusIA {
	var c ports.CorpusIA
	for i := range n {
		cli := uuid.MustParse(fmt.Sprintf("%08x-0000-0000-0000-000000000001", i+1))
		pol := uuid.MustParse(fmt.Sprintf("%08x-0000-0000-0000-000000000002", i+1))
		c.Clientes = append(c.Clientes, ports.PersonaAgenda{Cliente: ports.ClienteVault{
			ID: cli, Documento: fmt.Sprintf("%08dZ", i), TipoPersona: "F", Nombre: fmt.Sprintf("Cliente %d", i),
		}})
		c.Polizas = append(c.Polizas, ports.PolizaIA{
			ID: pol, CompaniaDGS: "C0058", CompaniaNombre: "MAPFRE", RamoCodigo: "281", RamoNombre: "Autos",
			Numero: fmt.Sprintf("P%d", i), Estado: "VIGENTE",
			Intervinientes: []ports.IntervinienteIA{{ClienteID: cli, Rol: "TOMADOR"}},
		})
	}
	return c
}

func TestExportadorIA(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "ia")
	repo := &corpusFalso{corpus: carteraIA(3)}
	e := &app.ExportadorIA{Repo: repo, Dir: dir}

	res, err := e.Exportar(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Escritos != res.Ficheros || res.Clientes != 3 || res.Polizas != 3 {
		t.Errorf("primera generación: %+v", res)
	}
	for _, rel := range []string{app.MarcaIALocal, "AGENTS.md", "INDICE.md", "glosario.md", "resumen/cartera.md",
		"clientes/CLI-00000001.md", "polizas/POL-00000003.md", "companias/C0058.md", "ramos/281.md"} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("falta %s: %v", rel, err)
		}
	}
	if info, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err == nil && info.Mode().Perm() != 0o600 {
		t.Errorf("permisos de AGENTS.md: %v (quiero 0600: lleva datos personales)", info.Mode().Perm())
	}

	// Un temporal de una generación interrumpida se borra.
	tmp := filepath.Join(dir, "clientes", ".correducloud-123.tmp")
	if err := os.WriteFile(tmp, []byte("datos"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Sin cambios no se reescribe nada.
	res, err = e.Exportar(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Escritos != 0 || res.Iguales != res.Ficheros || res.Borrados != 0 {
		t.Errorf("segunda generación: %+v", res)
	}
	if _, err := os.Stat(tmp); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("el temporal sigue: %v", err)
	}

	// Lo que sale de la cartera se borra.
	repo.corpus = carteraIA(2)
	res, err = e.Exportar(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Borrados != 2 { // cliente y póliza 3
		t.Errorf("borrados: %d", res.Borrados)
	}
	if _, err := os.Stat(filepath.Join(dir, "clientes", "CLI-00000003.md")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("la ficha del cliente retirado sigue: %v", err)
	}
}

func TestExportadorIAProtegeElDestino(t *testing.T) {
	ctx := context.Background()
	repo := &corpusFalso{corpus: carteraIA(1)}

	ajeno := t.TempDir()
	if err := os.WriteFile(filepath.Join(ajeno, "mio.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (&app.ExportadorIA{Repo: repo, Dir: ajeno}).Exportar(ctx); !errors.Is(err, app.ErrDestinoAjenoIA) {
		t.Errorf("directorio ajeno: %v", err)
	}

	vault := t.TempDir()
	for _, dir := range []string{vault, filepath.Join(vault, "ia")} {
		_, err := (&app.ExportadorIA{Repo: repo, Dir: dir, Excluir: []string{vault}}).Exportar(ctx)
		if err == nil {
			t.Errorf("IA_LOCAL_DIR %s dentro del vault: sin error", dir)
		}
	}

	if _, err := (&app.ExportadorIA{Repo: &corpusFalso{}, Dir: t.TempDir()}).Exportar(ctx); !errors.Is(err, app.ErrCorpusVacio) {
		t.Errorf("cartera vacía: %v", err)
	}
	if _, err := (&app.ExportadorIA{Repo: repo, Dir: t.TempDir(), Privacidad: "total"}).Exportar(ctx); err == nil {
		t.Error("privacidad desconocida: sin error")
	}
	fallo := errors.New("bd caída")
	if _, err := (&app.ExportadorIA{Repo: &corpusFalso{err: fallo}, Dir: t.TempDir()}).Exportar(ctx); !errors.Is(err, fallo) {
		t.Errorf("error del repositorio: %v", err)
	}
}

func TestExportadorIABorradoMasivo(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	repo := &corpusFalso{corpus: carteraIA(30)}
	e := &app.ExportadorIA{Repo: repo, Dir: dir}
	if _, err := e.Exportar(ctx); err != nil {
		t.Fatal(err)
	}
	repo.corpus = carteraIA(1)
	if _, err := e.Exportar(ctx); !errors.Is(err, app.ErrBorradoMasivo) {
		t.Fatalf("borrado masivo: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "clientes", "CLI-0000001e.md")); err != nil {
		t.Errorf("se borró sin -forzar: %v", err)
	}
	e.Forzar = true
	res, err := e.Exportar(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Borrados != 58 {
		t.Errorf("borrados con -forzar: %d", res.Borrados)
	}
}
