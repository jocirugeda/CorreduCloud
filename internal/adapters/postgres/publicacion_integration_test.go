package postgres_test

import (
	"context"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac/v06"
	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac/v071"
	"github.com/jocirugeda/CorreduCloud/internal/adapters/postgres"
	"github.com/jocirugeda/CorreduCloud/internal/adapters/vault"
	"github.com/jocirugeda/CorreduCloud/internal/app"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
	"github.com/jocirugeda/CorreduCloud/internal/render"
)

var updateVault = flag.Bool("update", false, "regenera testdata/vault/integracion.golden")

var (
	reUUID        = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	reActualizado = regexp.MustCompile(`(?m)^actualizado: .*$`)
	// Hora a la que llegó cada objeto EIAC (sección "Datos EIAC").
	reRecibidoEIAC = regexp.MustCompile(`( recibido en .* el )\d{4}-\d{2}-\d{2} \d{2}:\d{2}\.`)
	reInforme      = regexp.MustCompile(`_EIAC/Informes/\d{4}-\d{2}-\d{2} `)
	reEnlace       = regexp.MustCompile(`\[\[([^\]|#\\]+)`) // el alias de las tablas va tras «\|»
	// Notas de movimiento de un siniestro: llevan la fecha y la hora de
	// llegada del objeto EIAC (la de la ingesta del test).
	reNombreMovimiento = regexp.MustCompile(`\d{4}-\d{2}-\d{2}( [^\n/\[\]|]+? \d{3} (?:Siniestro|Mensaje))`)
	reRecibidoProp     = regexp.MustCompile(`(?m)^recibido: .*$`)
	reHoraMovimiento   = regexp.MustCompile(`(\| \d+ \| |\((?:Siniestro|Mensaje), )\d{4}-\d{2}-\d{2} \d{2}:\d{2}`)
)

// enlacesRotos devuelve los wikilinks de las notas del vault que no
// resuelven a ninguna nota (por nombre, sin .md) ni fichero (por nombre).
func enlacesRotos(t *testing.T, dir string) []string {
	t.Helper()
	destinos := map[string]bool{}
	var notas []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		destinos[d.Name()] = true
		destinos[strings.TrimSuffix(d.Name(), ".md")] = true
		if strings.HasSuffix(p, ".md") {
			notas = append(notas, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var rotos []string
	for _, n := range notas {
		b, err := os.ReadFile(n) //nolint:gosec // vault temporal del test
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range reEnlace.FindAllStringSubmatch(string(b), -1) {
			if !destinos[m[1]] {
				rotos = append(rotos, filepath.Base(n)+" → "+m[1])
			}
		}
	}
	return rotos
}

// volcarVault lista el vault (sin .obsidian) y vuelca las notas generadas,
// salvo los informes de ingesta (llevan la fecha del día), con los UUID y
// la propiedad actualizado normalizados.
func volcarVault(t *testing.T, dir string) string {
	t.Helper()
	var arbol, notas []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil || rel == "." {
			return err
		}
		rel = filepath.ToSlash(rel)
		arbol = append(arbol, reNombreMovimiento.ReplaceAllString(reInforme.ReplaceAllString(rel, "_EIAC/Informes/<fecha> "), "<fecha>$1"))
		if d.IsDir() || !strings.HasSuffix(rel, ".md") || strings.HasPrefix(rel, "_EIAC/") {
			return nil
		}
		b, err := os.ReadFile(p) //nolint:gosec // vault temporal del test
		if err != nil {
			return err
		}
		s := reUUID.ReplaceAllString(string(b), "<uuid>")
		s = reActualizado.ReplaceAllString(s, "actualizado: <hora>")
		s = reRecibidoEIAC.ReplaceAllString(s, "${1}<hora>.")
		s = reNombreMovimiento.ReplaceAllString(s, "<fecha>$1")
		s = reRecibidoProp.ReplaceAllString(s, "recibido: <hora>")
		s = reHoraMovimiento.ReplaceAllString(s, "${1}<hora>")
		notas = append(notas, "==> "+reNombreMovimiento.ReplaceAllString(rel, "<fecha>$1")+" <==\n"+s)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(arbol)
	sort.Strings(notas)
	return strings.Join(arbol, "\n") + "\n\n" + strings.Join(notas, "\n")
}

func mtimes(t *testing.T, dir string) map[string]time.Time {
	t.Helper()
	out := map[string]time.Time{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out[p] = info.ModTime()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func republicarTodo(t *testing.T, ctx context.Context, tx pgx.Tx) {
	t.Helper()
	if _, err := tx.Exec(ctx, `UPDATE outbox SET publicado_en = NULL, siguiente_intento_en = now()`); err != nil {
		t.Fatal(err)
	}
}

// TestPublicacionVault ingiere los ficheros de prueba, publica la outbox en
// un vault temporal y compara el resultado con testdata/vault/integracion.golden
// (regenerar: go test ./internal/adapters/postgres -run TestPublicacionVault -update).
// Después comprueba que republicar sin cambios no toca nada y el renombrado
// de un cliente.
// reIndiceDGSFP: la nota índice de los paneles DGSFP de un ejercicio.
var reIndiceDGSFP = regexp.MustCompile(`^` + render.CarpetaDGSFP + `/(\d{4})/DGSFP (\d{4})\.md$`)

func TestPublicacionVault(t *testing.T) {
	ctx, tx := beginTx(t)
	in := ingesta(t, tx)
	if m, _ := filepath.Glob(filepath.Join(dirXSD, "v07_1", "ProcesosEIAC*.xsd")); len(m) == 0 {
		t.Skip("faltan los XSD oficiales V07.1 en xsd/v07_1")
	}
	dirVault := t.TempDir()
	in.Lectores = append(in.Lectores, v06.NewLectorRecibos(), v06.NewLectorSiniestros(), v071.NewLectorMensajes())
	in.Vault = vault.Store{Dir: dirVault}

	for _, f := range []string{"polizas_autos.xml", "polizas_hogar.xml", "polizas_vida.xml", "recibos.xml", "siniestros.xml"} {
		if res := ingerir(t, ctx, in, copia(t, f)); res.Estado == ports.FicheroRechazado {
			t.Fatalf("%s: %+v", f, res)
		}
	}
	dirV071 := filepath.Join(dirTestdata, "..", "v071")
	xml := copiaDe(t, dirV071, "mensajes.xml")
	pdf, err := os.ReadFile(filepath.Join(dirV071, "mensajes_adjuntos", "parte_amistoso.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(xml), "parte_amistoso.pdf"), pdf, 0o600); err != nil {
		t.Fatal(err)
	}
	if res := ingerir(t, ctx, in, xml); len(res.Adjuntos) != 1 {
		t.Fatalf("mensajes: %+v", res)
	}

	if _, err := app.BootstrapVault(ctx, vault.Store{Dir: dirVault}); err != nil {
		t.Fatal(err)
	}
	pub := &app.Publicador{Repo: postgres.NewRepository(tx), Vault: vault.Store{Dir: dirVault}}
	res, err := pub.Vaciar(ctx)
	if err != nil || res.Fallidos != 0 || res.Publicados == 0 {
		t.Fatalf("publicar: %+v, %v", res, err)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM outbox WHERE publicado_en IS NULL`); n != 0 {
		t.Errorf("quedan %d eventos sin publicar", n)
	}

	got := volcarVault(t, dirVault)
	golden := filepath.Join("..", "..", "..", "testdata", "vault", "integracion.golden")
	if *updateVault {
		if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("leer %s (¿falta -update?): %v", golden, err)
	}
	if got != string(want) {
		t.Errorf("el vault no coincide con %s (regenerar con -update):\n%s", golden, got)
	}

	// Agenda de contactos (F6): las mismas personas que las fichas, con sus
	// contactos e intervenciones.
	agenda, err := postgres.NewRepository(tx).Agenda(ctx)
	if err != nil || len(agenda) == 0 {
		t.Fatalf("agenda: %d personas, %v", len(agenda), err)
	}
	if n := contar(t, ctx, tx, `SELECT count(DISTINCT cliente_id) FROM poliza_interviniente`); n != len(agenda) {
		t.Errorf("agenda: %d personas, %d intervinientes", len(agenda), n)
	}
	tomadora := false
	for _, p := range agenda {
		if p.Cliente.Documento != "12345678Z" {
			continue
		}
		for _, iv := range p.Intervenciones {
			tomadora = tomadora || iv.Rol == "TOMADOR"
		}
		if len(p.Contactos) == 0 || p.Cliente.Email == "" {
			t.Errorf("agenda: María sin contactos: %+v", p)
		}
	}
	if !tomadora {
		t.Error("agenda: María no es tomadora")
	}
	if ts := render.TarjetasAgenda(agenda); len(ts) != len(agenda) {
		t.Errorf("tarjetas: %d", len(ts))
	}

	// Canal IA_LOCAL: toda la cartera, y ningún documento completo de una
	// persona física en la wiki.
	corpus, err := postgres.NewRepository(tx).CorpusIA(ctx)
	if err != nil {
		t.Fatalf("corpus IA: %v", err)
	}
	if len(corpus.Clientes) != len(agenda) {
		t.Errorf("corpus IA: %d clientes, %d en la agenda", len(corpus.Clientes), len(agenda))
	}
	recibos, siniestros := 0, 0
	for _, p := range corpus.Polizas {
		recibos += len(p.Recibos)
		siniestros += len(p.Siniestros)
	}
	for que, n := range map[string]int{
		`SELECT count(*) FROM poliza`: len(corpus.Polizas), `SELECT count(*) FROM recibo`: recibos,
		`SELECT count(*) FROM siniestro`: siniestros,
	} {
		if want := contar(t, ctx, tx, que); n != want {
			t.Errorf("corpus IA: %s = %d, leídos %d", que, want, n)
		}
	}
	wiki, _ := render.WikiIA(corpus, render.PrivacidadMinimizada)
	for _, p := range corpus.Clientes {
		if p.Cliente.TipoPersona == "J" {
			continue
		}
		for rel, datos := range wiki {
			if strings.Contains(string(datos), p.Cliente.Documento) {
				t.Errorf("wiki IA: %s contiene el documento completo de una persona física", rel)
			}
		}
	}

	if rotos := enlacesRotos(t, dirVault); len(rotos) > 0 {
		t.Errorf("wikilinks sin destino: %v", rotos)
	}

	// Cada nota generada consta en documento, con sus etiquetas.
	notas := contar(t, ctx, tx, `SELECT count(*) FROM documento WHERE agregado IS NOT NULL`)
	arbol, _, _ := strings.Cut(got, "\n\n")
	md := 0
	for _, l := range strings.Split(arbol, "\n") {
		// Inicio y los índices de los paneles DGSFP por ejercicio son fijos,
		// no notas de un agregado.
		if strings.HasSuffix(l, ".md") && l != "Inicio.md" && !reIndiceDGSFP.MatchString(l) {
			md++
		}
	}
	if notas != md {
		t.Errorf("%d notas registradas, %d en el vault", notas, md)
	}
	if n := contar(t, ctx, tx, `
		SELECT count(*) FROM documento_etiqueta de JOIN documento d ON d.id = de.documento_id
		JOIN etiqueta e ON e.id = de.etiqueta_id
		WHERE d.agregado = 'CLIENTE' AND e.nombre = 'compania/MAPFRE'`); n == 0 {
		t.Error("las fichas no tienen la etiqueta compania/MAPFRE")
	}

	// Republicar sin cambios: ningún fichero ni fila cambia.
	antes := mtimes(t, dirVault)
	auditoria := contar(t, ctx, tx, `SELECT count(*) FROM auditoria`)
	republicarTodo(t, ctx, tx)
	if res, err := pub.Vaciar(ctx); err != nil || res.Fallidos != 0 {
		t.Fatalf("republicar: %+v, %v", res, err)
	}
	for p, m := range mtimes(t, dirVault) {
		if !antes[p].Equal(m) {
			t.Errorf("%s ha cambiado al republicar sin cambios", p)
		}
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM auditoria`); n != auditoria {
		t.Errorf("republicar sin cambios añade %d filas de auditoría", n-auditoria)
	}

	// Cambia el nombre de la tomadora: se renombra su carpeta (con sus
	// documentos) y se regeneran las notas que la enlazan.
	carpetaAntes := filepath.Join(dirVault, "Clientes", "12345678Z - García López, María")
	if err := os.WriteFile(filepath.Join(carpetaAntes, "Documentación", "dni.pdf"), []byte("dni"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE cliente SET apellido2 = 'Lopez' WHERE documento = '12345678Z';
		INSERT INTO outbox (agregado, agregado_id, evento)
		SELECT 'CLIENTE', id, 'UPSERT' FROM cliente WHERE documento = '12345678Z'`); err != nil {
		t.Fatal(err)
	}
	if res, err := pub.Vaciar(ctx); err != nil || res.Fallidos != 0 {
		t.Fatalf("renombrar: %+v, %v", res, err)
	}
	carpeta := filepath.Join(dirVault, "Clientes", "12345678Z - García Lopez, María")
	if _, err := os.Stat(filepath.Join(carpeta, "Documentación", "dni.pdf")); err != nil {
		t.Errorf("el documento del usuario no se ha movido: %v", err)
	}
	if _, err := os.Stat(carpetaAntes); err == nil {
		t.Error("sigue la carpeta con el nombre anterior")
	}
	if rotos := enlacesRotos(t, dirVault); len(rotos) > 0 {
		t.Errorf("wikilinks sin destino tras renombrar: %v", rotos)
	}
	despues := volcarVault(t, dirVault)
	if strings.Contains(despues, "García López") {
		t.Error("quedan notas que enlazan al nombre anterior")
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM documento WHERE vault_path LIKE '%García López%'`); n != 0 {
		t.Errorf("%d documentos con la ruta anterior", n)
	}
}
