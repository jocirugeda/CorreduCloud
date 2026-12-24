package app_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/vault"
	"github.com/jocirugeda/CorreduCloud/internal/app"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

type clavePub struct {
	agregado string
	id       uuid.UUID
	parte    string
}

// pubFalso es un PublicacionRepo en memoria: clientes, una póliza con sus
// recibos y la outbox.
type pubFalso struct {
	clientes  map[uuid.UUID]*ports.ClienteVault
	poliza    *ports.PolizaVault
	roles     map[uuid.UUID]string // cliente → rol en la póliza
	recibos   []*ports.ReciboVault
	cola      []ports.EventoOutbox
	notas     map[clavePub]ports.NotaPublicada
	guardadas []ports.NotaAGuardar
	fallidos  map[int64]string
	publicado map[int64]bool
	fallar    map[uuid.UUID]error
}

func (r *pubFalso) encolar(agregado string, id uuid.UUID) {
	r.cola = append(r.cola, ports.EventoOutbox{
		ID: int64(len(r.cola) + 1), Agregado: agregado, AgregadoID: id, Evento: ports.EventoUpsert,
	})
}

func (r *pubFalso) ReservarEventos(_ context.Context, max int, _ time.Duration) ([]ports.EventoOutbox, error) {
	var out []ports.EventoOutbox
	for _, e := range r.cola {
		if !r.publicado[e.ID] && r.fallidos[e.ID] == "" && len(out) < max {
			out = append(out, e)
		}
	}
	for _, e := range out {
		r.publicado[e.ID] = true // reservado; MarcarFallido lo deshace
	}
	return out, nil
}

func (r *pubFalso) MarcarPublicado(_ context.Context, id int64) error {
	r.publicado[id] = true
	return nil
}

func (r *pubFalso) MarcarFallido(_ context.Context, id int64, causa string) error {
	r.publicado[id] = false
	r.fallidos[id] = causa
	return nil
}

func (r *pubFalso) polizaActual() ports.PolizaVault {
	p := *r.poliza
	p.Intervinientes = nil
	for id, rol := range r.roles {
		c := *r.clientes[id]
		p.Intervinientes = append(p.Intervinientes, ports.IntervinienteVault{Rol: rol, Cliente: c})
		if rol == "TOMADOR" {
			p.Tomador = c
		}
	}
	slices.SortFunc(p.Intervinientes, func(a, b ports.IntervinienteVault) int {
		return strings.Compare(a.Cliente.Documento, b.Cliente.Documento)
	})
	return p
}

func (r *pubFalso) FichaCliente(_ context.Context, id uuid.UUID) (ports.FichaClienteVault, error) {
	if err := r.fallar[id]; err != nil {
		return ports.FichaClienteVault{}, err
	}
	c, ok := r.clientes[id]
	if !ok {
		return ports.FichaClienteVault{}, ports.ErrNoEncontrado
	}
	f := ports.FichaClienteVault{Cliente: *c}
	if rol, ok := r.roles[id]; ok {
		pol := r.polizaActual()
		f.Polizas = []ports.PolizaClienteVault{{Poliza: pol, Roles: []string{rol}}}
		for otro, rolOtro := range r.roles {
			if otro != id {
				f.Relacionados = append(f.Relacionados, ports.RelacionadoVault{Cliente: *r.clientes[otro],
					Vinculos: []ports.VinculoVault{{Poliza: pol, Roles: []string{rolOtro}}}})
			}
		}
	}
	return f, nil
}

func (r *pubFalso) Poliza(_ context.Context, id uuid.UUID) (ports.NotaPolizaVault, error) {
	if r.poliza == nil || r.poliza.ID != id {
		return ports.NotaPolizaVault{}, ports.ErrNoEncontrado
	}
	n := ports.NotaPolizaVault{Poliza: r.polizaActual()}
	for _, rec := range r.recibos {
		rv := *rec
		rv.Poliza = n.Poliza
		n.Recibos = append(n.Recibos, rv)
	}
	return n, nil
}

func (r *pubFalso) Recibo(_ context.Context, id uuid.UUID) (ports.ReciboVault, error) {
	for _, rec := range r.recibos {
		if rec.ID == id {
			rv := *rec
			rv.Poliza = r.polizaActual()
			return rv, nil
		}
	}
	return ports.ReciboVault{}, ports.ErrNoEncontrado
}

func (r *pubFalso) Siniestro(context.Context, uuid.UUID) (ports.SiniestroVault, error) {
	return ports.SiniestroVault{}, ports.ErrNoEncontrado
}

func (r *pubFalso) Compania(_ context.Context, id uuid.UUID) (ports.NotaCompaniaVault, error) {
	if r.poliza == nil || r.poliza.CompaniaID != id {
		return ports.NotaCompaniaVault{}, ports.ErrNoEncontrado
	}
	return ports.NotaCompaniaVault{
		Compania: ports.CompaniaVault{ID: id, DGS: r.poliza.CompaniaDGS, Nombre: r.poliza.CompaniaNombre, Etiqueta: r.poliza.CompaniaEtiqueta},
		Polizas:  []ports.PolizaVault{r.polizaActual()},
	}, nil
}

func (r *pubFalso) Informe(context.Context, uuid.UUID) (ports.InformeVault, error) {
	return ports.InformeVault{}, ports.ErrNoEncontrado
}

func (r *pubFalso) NotaPublicada(_ context.Context, agregado string, id uuid.UUID, parte string) (ports.NotaPublicada, bool, error) {
	n, ok := r.notas[clavePub{agregado, id, parte}]
	return n, ok, nil
}

func (r *pubFalso) PartesPublicadas(_ context.Context, agregado string, id uuid.UUID) (map[string]ports.NotaPublicada, error) {
	out := map[string]ports.NotaPublicada{}
	for k, n := range r.notas {
		if k.agregado == agregado && k.id == id && k.parte != "" {
			out[k.parte] = n
		}
	}
	return out, nil
}

func (r *pubFalso) GuardarNota(_ context.Context, n ports.NotaAGuardar) error {
	r.notas[clavePub{n.Agregado, n.AgregadoID, n.Parte}] = ports.NotaPublicada{Path: n.Path, SHA256: n.SHA256}
	r.guardadas = append(r.guardadas, n)
	return nil
}

func (r *pubFalso) BorrarNota(_ context.Context, agregado string, id uuid.UUID, parte string) error {
	delete(r.notas, clavePub{agregado, id, parte})
	return nil
}

func (r *pubFalso) FijarCarpeta(_ context.Context, agregado string, id uuid.UUID, anterior, nueva string) error {
	mover := func(p string) string {
		if anterior != "" && strings.HasPrefix(p, anterior+"/") {
			return nueva + strings.TrimPrefix(p, anterior)
		}
		return p
	}
	switch agregado {
	case ports.AgregadoCliente:
		r.clientes[id].VaultCarpeta = nueva
	case ports.AgregadoPoliza:
		r.poliza.VaultCarpeta = nueva
	}
	if anterior == "" {
		return nil
	}
	r.poliza.VaultCarpeta = mover(r.poliza.VaultCarpeta)
	for k, n := range r.notas {
		n.Path = mover(n.Path)
		r.notas[k] = n
	}
	if agregado == ports.AgregadoCliente {
		r.encolar(ports.AgregadoPoliza, r.poliza.ID)
		for _, rec := range r.recibos {
			r.encolar(ports.AgregadoRecibo, rec.ID)
		}
	}
	return nil
}

func dia(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func nuevoPub() *pubFalso {
	maria := &ports.ClienteVault{ID: uuid.New(), TipoDocumento: "NIF", Documento: "12345678Z", TipoPersona: "F",
		Nombre: "María", Apellido1: "García", Apellido2: "López"}
	pedro := &ports.ClienteVault{ID: uuid.New(), TipoDocumento: "NIF", Documento: "87654321X", TipoPersona: "F",
		Nombre: "Pedro", Apellido1: "Ruiz"}
	r := &pubFalso{
		clientes: map[uuid.UUID]*ports.ClienteVault{maria.ID: maria, pedro.ID: pedro},
		poliza: &ports.PolizaVault{ID: uuid.New(), CompaniaID: uuid.New(), CompaniaDGS: "C0058", CompaniaNombre: "MAPFRE ESPAÑA",
			CompaniaEtiqueta: "compania/MAPFRE", RamoEtiqueta: "ramo/auto", Numero: "AUT-1",
			Estado: "VIGENTE", FechaEfecto: dia("2026-03-01")},
		roles:     map[uuid.UUID]string{maria.ID: "TOMADOR", pedro.ID: "CONDUCTOR"},
		notas:     map[clavePub]ports.NotaPublicada{},
		fallidos:  map[int64]string{},
		publicado: map[int64]bool{},
		fallar:    map[uuid.UUID]error{},
	}
	r.recibos = []*ports.ReciboVault{{ID: uuid.New(), Numero: "R-1", Estado: "PENDIENTE",
		FechaEfecto: dia("2026-03-01"), PrimaTotal: 41250}}
	return r
}

func (r *pubFalso) maria() *ports.ClienteVault {
	for _, c := range r.clientes {
		if c.Documento == "12345678Z" {
			return c
		}
	}
	return nil
}

func existe(t *testing.T, dir, rel string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
	return err == nil
}

const (
	carpetaMaria = "Clientes/12345678Z - García López, María"
	carpetaPol   = carpetaMaria + "/Pólizas/MAPFRE-AUT-1 (auto)"
)

func TestPublicadorReciboRegeneraPolizaYFichas(t *testing.T) {
	ctx := context.Background()
	repo := nuevoPub()
	dir := t.TempDir()
	pub := &app.Publicador{Repo: repo, Vault: vault.Store{Dir: dir}}

	repo.encolar(ports.AgregadoRecibo, repo.recibos[0].ID)
	repo.encolar(ports.AgregadoCliente, repo.maria().ID) // ya regenerada por el recibo
	res, err := pub.Vaciar(ctx)
	if err != nil || res.Eventos != 2 || res.Publicados != 2 || res.Fallidos != 0 {
		t.Fatalf("Vaciar: %+v, %v", res, err)
	}

	for _, rel := range []string{
		carpetaMaria + "/12345678Z - García López, María.md",
		carpetaMaria + "/Documentación",
		carpetaPol + "/MAPFRE-AUT-1 (auto).md",
		carpetaPol + "/Documentos",
		carpetaPol + "/Recibos/2026/2026-03 MAPFRE-AUT-1 R-1.md",
		carpetaPol + "/Recibos/2026/Recibos 2026 MAPFRE-AUT-1 (auto).md",
		"Clientes/87654321X - Ruiz, Pedro/87654321X - Ruiz, Pedro.md",
		"Compañías/MAPFRE ESPAÑA (C0058)/MAPFRE ESPAÑA (C0058).md",
		"Compañías/MAPFRE ESPAÑA (C0058)/MAPFRE ESPAÑA (C0058) - sin ramo.md",
	} {
		if !existe(t, dir, rel) {
			t.Errorf("falta %s", rel)
		}
	}
	// Recibo, póliza y sus recibos de 2026, compañía y su ramo, y dos fichas:
	// cada nota una sola vez.
	if len(repo.guardadas) != 7 {
		t.Errorf("notas guardadas: %d", len(repo.guardadas))
	}

	// Paneles DGSFP del ejercicio del recibo (2026), con su índice; no se
	// registran como notas publicadas y no se sobrescriben si se editan.
	for _, rel := range []string{
		"Paneles/DGSFP/2026/DGSFP 2026.md",
		"Paneles/DGSFP/2026/Volumen por entidad 2026.base",
		"Paneles/DGSFP/2026/Pólizas colectivas 2026.base",
	} {
		if !existe(t, dir, rel) {
			t.Errorf("falta %s", rel)
		}
	}
	if existe(t, dir, "Paneles/DGSFP/2025") {
		t.Error("sin recibos de 2025 no hay paneles de 2025")
	}
	editado := filepath.Join(dir, "Paneles/DGSFP/2026/Volumen por entidad 2026.base")
	if err := os.WriteFile(editado, []byte("editado"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Republicar sin cambios no escribe ni registra nada.
	repo.guardadas = nil
	repo.encolar(ports.AgregadoRecibo, repo.recibos[0].ID)
	if _, err := pub.Vaciar(ctx); err != nil || len(repo.guardadas) != 0 {
		t.Errorf("republicar: %d notas guardadas, %v", len(repo.guardadas), err)
	}
	if b, err := os.ReadFile(editado); err != nil || string(b) != "editado" {
		t.Errorf("el panel editado se conserva: %q, %v", b, err)
	}
}

func TestPublicadorClienteRegeneraRelacionados(t *testing.T) {
	ctx := context.Background()
	repo := nuevoPub()
	dir := t.TempDir()
	pub := &app.Publicador{Repo: repo, Vault: vault.Store{Dir: dir}}

	repo.encolar(ports.AgregadoCliente, repo.maria().ID)
	if res, err := pub.Vaciar(ctx); err != nil || res.Publicados != 1 {
		t.Fatalf("Vaciar: %+v, %v", res, err)
	}
	pedro := "Clientes/87654321X - Ruiz, Pedro/87654321X - Ruiz, Pedro.md"
	if !existe(t, dir, pedro) {
		t.Fatalf("falta la ficha de la persona relacionada %s", pedro)
	}
	b, err := os.ReadFile(filepath.Join(dir, carpetaMaria, "12345678Z - García López, María.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "[[87654321X - Ruiz, Pedro]]") {
		t.Errorf("la ficha de María no enlaza a Pedro:\n%s", b)
	}
	// Cada ficha una sola vez, aunque ambas se relacionen entre sí.
	if len(repo.guardadas) != 2 {
		t.Errorf("notas guardadas: %d", len(repo.guardadas))
	}
}

func TestPublicadorRenombraCliente(t *testing.T) {
	ctx := context.Background()
	repo := nuevoPub()
	dir := t.TempDir()
	pub := &app.Publicador{Repo: repo, Vault: vault.Store{Dir: dir}}

	repo.encolar(ports.AgregadoPoliza, repo.poliza.ID)
	repo.encolar(ports.AgregadoRecibo, repo.recibos[0].ID)
	if _, err := pub.Vaciar(ctx); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, carpetaMaria, "Documentación", "dni.pdf"), []byte("dni"), 0o600); err != nil {
		t.Fatal(err)
	}

	repo.maria().Apellido2 = "Lopez"
	repo.encolar(ports.AgregadoCliente, repo.maria().ID)
	res, err := pub.Vaciar(ctx)
	// El cliente, y la póliza y el recibo que encola el renombrado.
	if err != nil || res.Publicados != 3 || res.Fallidos != 0 {
		t.Fatalf("renombrar: %+v, %v", res, err)
	}

	nueva := "Clientes/12345678Z - García Lopez, María"
	for _, rel := range []string{
		nueva + "/12345678Z - García Lopez, María.md",
		nueva + "/Documentación/dni.pdf",
		nueva + "/Pólizas/MAPFRE-AUT-1 (auto)/Recibos/2026/2026-03 MAPFRE-AUT-1 R-1.md",
	} {
		if !existe(t, dir, rel) {
			t.Errorf("falta %s", rel)
		}
	}
	if existe(t, dir, carpetaMaria) || existe(t, dir, nueva+"/12345678Z - García López, María.md") {
		t.Error("quedan la carpeta o la ficha con el nombre anterior")
	}
	b, err := os.ReadFile(filepath.Join(dir, nueva, "Pólizas", "MAPFRE-AUT-1 (auto)", "MAPFRE-AUT-1 (auto).md"))
	if err != nil || !strings.Contains(string(b), "[[12345678Z - García Lopez, María]]") {
		t.Errorf("la póliza no enlaza al nombre nuevo: %v", err)
	}
}

func TestPublicadorEventoFallidoYRetirada(t *testing.T) {
	ctx := context.Background()
	repo := nuevoPub()
	dir := t.TempDir()
	pub := &app.Publicador{Repo: repo, Vault: vault.Store{Dir: dir}}

	pedro := uuid.Nil
	for id, c := range repo.clientes {
		if c.Documento == "87654321X" {
			pedro = id
		}
	}
	repo.fallar[pedro] = errors.New("base de datos caída")
	repo.encolar(ports.AgregadoCliente, pedro)
	repo.encolar(ports.AgregadoCliente, repo.maria().ID)
	res, err := pub.Vaciar(ctx)
	// El de María también falla: su persona relacionada (Pedro) no se puede
	// refrescar, y se reintentará.
	if err != nil || res.Publicados != 0 || res.Fallidos != 2 || !strings.Contains(repo.fallidos[1], "caída") ||
		!strings.Contains(repo.fallidos[2], "persona relacionada") {
		t.Fatalf("evento fallido: %+v, %v, %v", res, err, repo.fallidos)
	}

	// El cliente desaparece: se retira su ficha.
	delete(repo.fallar, pedro)
	ficha := carpetaMaria + "/12345678Z - García López, María.md"
	if !existe(t, dir, ficha) {
		t.Fatal("falta la ficha")
	}
	delete(repo.clientes, repo.maria().ID)
	for id := range repo.notas {
		repo.encolar(id.agregado, id.id)
	}
	if _, err := pub.Vaciar(ctx); err != nil {
		t.Fatal(err)
	}
	if existe(t, dir, ficha) || len(repo.notas) != 0 {
		t.Errorf("la ficha no se ha retirado: %v", repo.notas)
	}
}

func TestBootstrapVault(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	v := vault.Store{Dir: dir}
	escritos, err := app.BootstrapVault(ctx, v)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Inicio.md", "Paneles/Vencimientos.base", ".obsidian/core-plugins.json"} {
		if !slices.Contains(escritos, want) {
			t.Errorf("no se ha escrito %s: %v", want, escritos)
		}
	}
	for _, c := range []string{"Clientes", "_EIAC/Informes", "_EIAC/Adjuntos"} {
		if !existe(t, dir, c) {
			t.Errorf("falta la carpeta %s", c)
		}
	}
	if escritos, err := app.BootstrapVault(ctx, v); err != nil || len(escritos) != 0 {
		t.Errorf("segunda vez: %v, %v", escritos, err)
	}

	// Con una configuración de Obsidian propia no se añade nada a .obsidian.
	otro := t.TempDir()
	if err := os.MkdirAll(filepath.Join(otro, ".obsidian"), 0o750); err != nil {
		t.Fatal(err)
	}
	escritos, err = app.BootstrapVault(ctx, vault.Store{Dir: otro})
	if err != nil || slices.ContainsFunc(escritos, func(p string) bool { return strings.HasPrefix(p, ".obsidian/") }) {
		t.Errorf("con .obsidian existente: %v, %v", escritos, err)
	}
}

// vigilarDurante ejecuta Vigilar con un intervalo corto durante d y devuelve
// cuántas veces llamó a TrasPublicar. Todo corre en el goroutine de la prueba,
// así que tras puede tocar el repositorio falso sin carreras.
func vigilarDurante(t *testing.T, pub *app.Publicador, d time.Duration, tras func(n int) error) int {
	t.Helper()
	n := 0
	pub.TrasPublicar = func(context.Context) error { n++; return tras(n) }
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	if err := pub.Vigilar(ctx, 5*time.Millisecond); err != nil {
		t.Fatalf("Vigilar: %v", err)
	}
	return n
}

func TestVigilarReplicaAlArrancarYSoloSiHayCambios(t *testing.T) {
	repo := nuevoPub()
	pub := &app.Publicador{Repo: repo, Vault: vault.Store{Dir: t.TempDir()}}
	if n := vigilarDurante(t, pub, 150*time.Millisecond, func(int) error { return nil }); n != 1 {
		t.Errorf("sin eventos: TrasPublicar llamado %d veces, quiero 1 (al arrancar)", n)
	}
}

func TestVigilarReplicaTrasPublicarYEspaciaLosReintentos(t *testing.T) {
	repo := nuevoPub()
	pub := &app.Publicador{Repo: repo, Vault: vault.Store{Dir: t.TempDir()}}
	// 3 s: holgura para publicar el recibo en una CI lenta con -race; el
	// reintento (ReintentoReplica, 1 min) sigue quedando fuera de la prueba.
	n := vigilarDurante(t, pub, 3*time.Second, func(n int) error {
		if n == 1 {
			repo.encolar(ports.AgregadoRecibo, repo.recibos[0].ID) // la siguiente pasada publica
			return nil
		}
		return errors.New("nextcloud caído")
	})
	// 1: al arrancar; 2: tras publicar el recibo (falla); el reintento espera
	// ReintentoReplica, mucho más que la duración de la prueba.
	if n != 2 {
		t.Errorf("TrasPublicar llamado %d veces, quiero 2", n)
	}
	if len(repo.guardadas) == 0 {
		t.Error("el recibo encolado no se publicó")
	}
}

// vaultSinPaneles falla al escribir los paneles fijos (EscribirSiNoExiste).
type vaultSinPaneles struct{ vault.Store }

func (vaultSinPaneles) EscribirSiNoExiste(context.Context, string, []byte) (bool, error) {
	return false, errors.New("disco lleno")
}

func TestPublicadorPanelesDGSFPNoBloquean(t *testing.T) {
	ctx := context.Background()
	repo := nuevoPub()
	dir := t.TempDir()
	pub := &app.Publicador{Repo: repo, Vault: vaultSinPaneles{vault.Store{Dir: dir}}}
	repo.encolar(ports.AgregadoRecibo, repo.recibos[0].ID)
	res, err := pub.Vaciar(ctx)
	if err != nil || res.Publicados != 1 || res.Fallidos != 0 {
		t.Fatalf("un fallo en los paneles no debe impedir publicar el recibo: %+v, %v", res, err)
	}
	if !existe(t, dir, carpetaPol+"/MAPFRE-AUT-1 (auto).md") {
		t.Error("la póliza se regenera aunque fallen los paneles")
	}

	// Una fecha de efecto fuera de rango (errata) no crea carpetas.
	repo2 := nuevoPub()
	repo2.recibos[0].FechaEfecto = dia("2204-03-01")
	dir2 := t.TempDir()
	pub2 := &app.Publicador{Repo: repo2, Vault: vault.Store{Dir: dir2}}
	repo2.encolar(ports.AgregadoRecibo, repo2.recibos[0].ID)
	if _, err := pub2.Vaciar(ctx); err != nil {
		t.Fatal(err)
	}
	if existe(t, dir2, "Paneles/DGSFP/2204") {
		t.Error("ejercicio fuera de rango: sin paneles")
	}
}

// Un ejercicio que se queda sin recibos retira su nota (ADR 0009), y retirar
// la póliza retira también las notas de sus ejercicios.
func TestPublicadorRetiraPartesObsoletas(t *testing.T) {
	ctx := context.Background()
	repo := nuevoPub()
	dir := t.TempDir()
	pub := &app.Publicador{Repo: repo, Vault: vault.Store{Dir: dir}}
	repo.encolar(ports.AgregadoRecibo, repo.recibos[0].ID)
	if _, err := pub.Vaciar(ctx); err != nil {
		t.Fatal(err)
	}
	anio2026 := carpetaPol + "/Recibos/2026/Recibos 2026 MAPFRE-AUT-1 (auto).md"
	if !existe(t, dir, anio2026) {
		t.Fatalf("falta %s", anio2026)
	}

	repo.recibos[0].FechaEfecto = dia("2025-03-01")
	repo.encolar(ports.AgregadoRecibo, repo.recibos[0].ID)
	if _, err := pub.Vaciar(ctx); err != nil {
		t.Fatal(err)
	}
	if existe(t, dir, anio2026) || existe(t, dir, carpetaPol+"/Recibos/2026/2026-03 MAPFRE-AUT-1 R-1.md") {
		t.Error("quedan la nota del ejercicio 2026 o el recibo en su carpeta anterior")
	}
	if !existe(t, dir, carpetaPol+"/Recibos/2025/Recibos 2025 MAPFRE-AUT-1 (auto).md") {
		t.Error("falta la nota del ejercicio 2025")
	}

	repo.cola = append(repo.cola, ports.EventoOutbox{
		ID: int64(len(repo.cola) + 1), Agregado: ports.AgregadoPoliza, AgregadoID: repo.poliza.ID, Evento: ports.EventoDelete,
	})
	if _, err := pub.Vaciar(ctx); err != nil {
		t.Fatal(err)
	}
	if existe(t, dir, carpetaPol+"/Recibos/2025/Recibos 2025 MAPFRE-AUT-1 (auto).md") {
		t.Error("retirar la póliza debe retirar las notas de sus ejercicios")
	}
	for k := range repo.notas {
		if k.agregado == ports.AgregadoPoliza {
			t.Errorf("queda registrada la nota %+v", k)
		}
	}
}
