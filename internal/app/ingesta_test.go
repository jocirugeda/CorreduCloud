package app_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac/v06"
	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac/v071"
	"github.com/jocirugeda/CorreduCloud/internal/app"
	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

var dirTestdata = filepath.Join("..", "..", "testdata", "eiac", "v06")

// repoFalso es un ports.Repository en memoria.
type repoFalso struct {
	mu        sync.Mutex
	porSHA    map[string]uuid.UUID
	ficheros  map[uuid.UUID]ports.ResultadoFichero
	nombres   map[uuid.UUID]string
	polizas   int
	recibos   int
	mensajes  int
	copiados  []ports.FicheroVault
	falloLote error // si no es nil, GuardarPoliza falla con él
}

func nuevoRepo() *repoFalso {
	return &repoFalso{
		porSHA:   map[string]uuid.UUID{},
		ficheros: map[uuid.UUID]ports.ResultadoFichero{},
		nombres:  map[uuid.UUID]string{},
	}
}

func (r *repoFalso) RegistrarFichero(_ context.Context, f ports.FicheroEIAC) (ports.FicheroRegistrado, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if id, ok := r.porSHA[f.SHA256]; ok {
		return ports.FicheroRegistrado{ID: id, Duplicado: true, Estado: r.ficheros[id].Estado}, nil
	}
	id := uuid.New()
	r.porSHA[f.SHA256] = id
	r.nombres[id] = f.NombreOriginal
	r.ficheros[id] = ports.ResultadoFichero{Estado: ports.FicheroRecibido}
	return ports.FicheroRegistrado{ID: id, Estado: ports.FicheroRecibido}, nil
}

func (r *repoFalso) ActualizarFichero(_ context.Context, id uuid.UUID, res ports.ResultadoFichero) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ficheros[id] = res
	return nil
}

func (r *repoFalso) GuardarRegistros(_ context.Context, _ uuid.UUID, _ string, fn func(ports.Lote) error) error {
	return fn(r)
}

func (r *repoFalso) GuardarPoliza(_ context.Context, _ ports.EIACPoliza) ([]ports.EIACRecordError, error) {
	if r.falloLote != nil {
		return nil, r.falloLote
	}
	r.polizas++
	return nil, nil
}

func (r *repoFalso) GuardarRecibo(_ context.Context, _ domain.Recibo) ([]ports.EIACRecordError, error) {
	r.recibos++
	return nil, nil
}

func (r *repoFalso) GuardarSiniestro(_ context.Context, _ domain.Siniestro) ([]ports.EIACRecordError, error) {
	return nil, nil
}

// GuardarMensaje simula un siniestro y copia los adjuntos
// como el repositorio real: los no encontrados son un AVISO.
func (r *repoFalso) GuardarMensaje(ctx context.Context, m ports.EIACMensaje, copiar ports.CopiarAdjunto) ([]ports.EIACRecordError, error) {
	r.mensajes++
	s := ports.SiniestroDestino{ID: uuid.New(), CompaniaDGS: m.CompaniaDGS, Numero: m.NumeroSiniestro}
	var incs []ports.EIACRecordError
	for _, a := range m.Adjuntos {
		f, err := copiar(ctx, s, m, a)
		if errors.Is(err, ports.ErrAdjuntoNoEncontrado) {
			incs = append(incs, ports.EIACRecordError{Severidad: ports.SeveridadAviso, Codigo: ports.CodAdjuntoNoEncontrado, XPath: a.XPath})
			continue
		}
		if err != nil {
			return nil, err
		}
		r.copiados = append(r.copiados, f)
	}
	return incs, nil
}

// validadorFalso devuelve siempre el mismo resultado.
type validadorFalso struct {
	errores []ports.EIACRecordError
	err     error
}

func (v validadorFalso) Validate(context.Context, string, string) ([]ports.EIACRecordError, error) {
	return v.errores, v.err
}

func nuevaIngesta(t *testing.T, repo *repoFalso, v validadorFalso) *app.Ingesta {
	t.Helper()
	return &app.Ingesta{
		Repo:      repo,
		Validador: v,
		Lectores:  []ports.EIACReader{v06.NewReader()},
		DirTemp:   t.TempDir(),
	}
}

func copiar(t *testing.T, dir, nombre string, transformar func(string) string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dirTestdata, nombre))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if transformar != nil {
		s = transformar(s)
	}
	path := filepath.Join(dir, nombre)
	if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// mixto añade a polizas_autos un <Recibo> y su detalle de proceso.
func mixto(s string) string {
	s = strings.Replace(s, "</DetalleProceso></DetalleProcesos>",
		"</DetalleProceso><DetalleProceso><ClaseRecibo>MO</ClaseRecibo><Transaccion>OR</Transaccion><Periodo>TR</Periodo></DetalleProceso></DetalleProcesos>", 1)
	i := strings.Index(s, "</Poliza>") + len("</Poliza>")
	return s[:i] + "<Recibo><DatosRecibo><IdRecibo>R1</IdRecibo></DatosRecibo></Recibo>" + s[i:]
}

func TestIngestFileProcesado(t *testing.T) {
	repo := nuevoRepo()
	in := nuevaIngesta(t, repo, validadorFalso{})

	res, err := in.IngestFile(context.Background(), copiar(t, t.TempDir(), "polizas_autos.xml", nil))
	if err != nil {
		t.Fatal(err)
	}
	if res.Estado != ports.FicheroProcesado || res.RegistrosTotal != 2 || res.RegistrosOK != 2 || repo.polizas != 2 {
		t.Errorf("resultado %+v, pólizas guardadas %d", res, repo.polizas)
	}
	if repo.ficheros[res.FicheroID].Estado != ports.FicheroProcesado {
		t.Errorf("estado en el repositorio = %s", repo.ficheros[res.FicheroID].Estado)
	}

	dup, err := in.IngestFile(context.Background(), copiar(t, t.TempDir(), "polizas_autos.xml", nil))
	if err != nil || !dup.Duplicado || dup.FicheroID != res.FicheroID || repo.polizas != 2 {
		t.Errorf("duplicado: %+v, err %v, pólizas %d", dup, err, repo.polizas)
	}
}

func TestIngestFileRechazos(t *testing.T) {
	casos := []struct {
		nombre string
		v      validadorFalso
		max    int64
		codigo string
		xform  func(string) string
	}{
		{"XSD inválido", validadorFalso{errores: []ports.EIACRecordError{{Severidad: ports.SeveridadError, Codigo: ports.CodXSDInvalido}}}, 0, ports.CodXSDInvalido, nil},
		{"sin XSD", validadorFalso{err: fmt.Errorf("%w: V06", ports.ErrXSDNoDisponible)}, 0, ports.CodXSDNoDisponible, nil},
		{"demasiado grande", validadorFalso{}, 10, ports.CodFicheroDemasiadoGrande, nil},
		{"sin lector", validadorFalso{}, 0, ports.CodSinLector, func(s string) string {
			return strings.ReplaceAll(s, "<ClasePoliza>NP</ClasePoliza>", "<ClaseSiniestro>AP</ClaseSiniestro>")
		}},
		{"XML truncado", validadorFalso{}, 0, ports.CodXMLInvalido, func(s string) string {
			return s[:strings.LastIndex(s, "</Poliza>")]
		}},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			repo := nuevoRepo()
			in := nuevaIngesta(t, repo, c.v)
			in.MaxBytes = c.max
			res, err := in.IngestFile(context.Background(), copiar(t, t.TempDir(), "polizas_autos.xml", c.xform))
			if err != nil {
				t.Fatal(err)
			}
			if !res.Rechazado() || len(res.Incidencias) == 0 || res.Incidencias[0].Codigo != c.codigo {
				t.Errorf("se esperaba RECHAZADO con %s: %+v", c.codigo, res)
			}
		})
	}
}

func TestIngestFileFalloDeInfraestructura(t *testing.T) {
	repo := nuevoRepo()
	repo.falloLote = fmt.Errorf("%w: conexión perdida", ports.ErrInfraestructura)
	in := nuevaIngesta(t, repo, validadorFalso{})

	res, err := in.IngestFile(context.Background(), copiar(t, t.TempDir(), "polizas_autos.xml", nil))
	if !errors.Is(err, ports.ErrInfraestructura) {
		t.Fatalf("err = %v, se esperaba ErrInfraestructura", err)
	}
	if res.Rechazado() {
		t.Error("un fallo de infraestructura no debe rechazar el fichero")
	}
	if e := repo.ficheros[res.FicheroID].Estado; e != ports.FicheroValidado {
		t.Errorf("estado = %s, se esperaba VALIDADO (pendiente de reintento)", e)
	}
}

func TestIngestFileNoEIAC(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notas.txt")
	if err := os.WriteFile(path, []byte("hola"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := nuevaIngesta(t, nuevoRepo(), validadorFalso{}).IngestFile(context.Background(), path)
	if !errors.Is(err, app.ErrNoEIAC) {
		t.Errorf("err = %v, se esperaba ErrNoEIAC", err)
	}
}

func TestIngestFileMixto(t *testing.T) {
	repo := nuevoRepo()
	in := nuevaIngesta(t, repo, validadorFalso{})

	res, err := in.IngestFile(context.Background(), copiar(t, t.TempDir(), "polizas_autos.xml", mixto))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Partes) != 2 {
		t.Fatalf("partes = %d, se esperaban 2: %+v", len(res.Partes), res)
	}
	pol, rec := res.Partes[0], res.Partes[1]
	if pol.Nombre != "polizas_autos.xml.POLIZA.xml" || pol.Estado != ports.FicheroProcesado || pol.RegistrosOK != 2 {
		t.Errorf("parte de pólizas: %+v", pol)
	}
	if rec.Nombre != "polizas_autos.xml.RECIBO.xml" || !rec.Rechazado() {
		t.Errorf("parte de recibos (sin lector): %+v", rec)
	}
	if res.Estado != ports.FicheroConAvisos || res.RegistrosOK != 2 || len(res.Incidencias) != 2 {
		t.Errorf("original: %+v", res)
	}
	if len(repo.ficheros) != 3 {
		t.Errorf("ficheros registrados = %d, se esperaban 3 (original y dos partes)", len(repo.ficheros))
	}
}

func TestBuzon(t *testing.T) {
	dir := t.TempDir()
	repo := nuevoRepo()
	ahora := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	b := &app.Buzon{
		Ingesta: nuevaIngesta(t, repo, validadorFalso{}),
		Dir:     dir,
		Ahora:   func() time.Time { return ahora },
	}

	copiar(t, dir, "polizas_autos.xml", nil)
	copiar(t, dir, "polizas_hogar.xml", func(s string) string { return s[:200] }) // ilegible
	if err := os.WriteFile(filepath.Join(dir, "basura.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "adjunto.pdf"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "subiendo.xml.part"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	reciente := copiar(t, dir, "polizas_vida.xml", nil)
	if err := os.Chtimes(reciente, ahora, ahora.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"polizas_autos.xml", "polizas_hogar.xml", "adjunto.pdf", "subiendo.xml.part"} {
		vieja := ahora.Add(-time.Hour)
		if err := os.Chtimes(filepath.Join(dir, f), vieja, vieja); err != nil {
			t.Fatal(err)
		}
	}
	// Un fichero no XML que ningún mensaje adjunta caduca a los 7 días.
	caducado := ahora.Add(-app.EsperaAdjuntosPorDefecto)
	if err := os.Chtimes(filepath.Join(dir, "basura.txt"), caducado, caducado); err != nil {
		t.Fatal(err)
	}

	res, err := b.ProcesarUnaVez(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Procesados != 1 || res.Rechazados != 2 || res.Pendientes != 1 {
		t.Errorf("resumen = %+v", res)
	}

	existe := func(rel string) bool {
		_, err := os.Stat(filepath.Join(dir, rel))
		return err == nil
	}
	for _, rel := range []string{
		"procesados/2026-12/polizas_autos.xml",
		"rechazados/polizas_hogar.xml",
		"rechazados/basura.txt",
		"subiendo.xml.part", // subida en curso: no se toca
		"adjunto.pdf",       // posible adjunto de un mensaje que aún no ha llegado
		"polizas_vida.xml",  // demasiado reciente: siguiente pasada
	} {
		if !existe(rel) {
			t.Errorf("falta %s", rel)
		}
	}

	// El mismo fichero otra vez: duplicado, a rechazados sin pisar el anterior.
	copiar(t, dir, "polizas_autos.xml", nil)
	if err := os.Chtimes(filepath.Join(dir, "polizas_autos.xml"), ahora.Add(-time.Hour), ahora.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rechazados", "polizas_autos.xml"), []byte("otro"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ProcesarUnaVez(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !existe("rechazados/polizas_autos (1).xml") {
		t.Error("el duplicado no se movió a rechazados con un nombre libre")
	}
}

// vaultFalso copia los adjuntos a un directorio con la ruta de RutaAdjunto.
type vaultFalso struct{ dir string }

func (v vaultFalso) CopiarFichero(_ context.Context, origen string, destino ports.RutaVault) (ports.FicheroVault, error) {
	b, err := os.ReadFile(origen) //nolint:gosec // test
	if err != nil {
		return ports.FicheroVault{}, err
	}
	rel := strings.Join(destino.Segmentos, "/")
	final := filepath.Join(v.dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(final), 0o750); err != nil {
		return ports.FicheroVault{}, err
	}
	return ports.FicheroVault{Path: rel, SHA256: "x"}, os.WriteFile(final, b, 0o600)
}

func TestBuzonMensajesConAdjuntos(t *testing.T) {
	dir := t.TempDir()
	repo := nuevoRepo()
	ahora := time.Now().Add(time.Hour) // los ficheros recién copiados ya están listos
	in := nuevaIngesta(t, repo, validadorFalso{})
	in.Lectores = []ports.EIACReader{v071.NewLectorMensajes()}
	in.Vault = vaultFalso{dir: t.TempDir()}
	b := &app.Buzon{Ingesta: in, Dir: dir, Ahora: func() time.Time { return ahora }}

	dirV071 := filepath.Join("..", "..", "testdata", "eiac", "v071")
	for origen, destino := range map[string]string{
		filepath.Join(dirV071, "mensajes.xml"):                            "mensajes.xml",
		filepath.Join(dirV071, "mensajes_adjuntos", "parte_amistoso.pdf"): "parte_amistoso.pdf",
	} {
		datos, err := os.ReadFile(origen) //nolint:gosec // test
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, destino), datos, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	res, err := b.ProcesarUnaVez(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Procesados != 1 || repo.mensajes != 4 || len(repo.copiados) != 1 {
		t.Fatalf("resumen = %+v, mensajes = %d, copiados = %+v", res, repo.mensajes, repo.copiados)
	}
	want := "_EIAC/Adjuntos/C0058-S-AUT-0001-01/2026-11-18 C0058 M-0001 parte_amistoso.pdf"
	if repo.copiados[0].Path != want {
		t.Errorf("ruta del adjunto = %q, want %q", repo.copiados[0].Path, want)
	}
	for _, nombre := range []string{"mensajes.xml", "parte_amistoso.pdf"} {
		rel := filepath.Join(app.DirProcesados, ahora.Format("2006-01"), nombre)
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("falta %s: %v", rel, err)
		}
	}

	var fichero ports.ResultadoFichero
	for _, f := range repo.ficheros {
		fichero = f
	}
	codigos := map[string]int{}
	for _, inc := range fichero.Incidencias {
		codigos[inc.Codigo]++
	}
	if fichero.Estado != ports.FicheroConAvisos || codigos[ports.CodAdjuntoNoEncontrado] != 1 ||
		codigos[v071.CodAdjuntoNombreInvalido] != 1 || codigos[v071.CodAdjuntoSinNombre] != 1 {
		t.Errorf("fichero = %+v", fichero)
	}
}
