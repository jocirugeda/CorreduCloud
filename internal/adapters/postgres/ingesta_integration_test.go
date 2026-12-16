package postgres_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac/v06"
	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac/v071"
	"github.com/jocirugeda/CorreduCloud/internal/adapters/postgres"
	"github.com/jocirugeda/CorreduCloud/internal/adapters/vault"
	"github.com/jocirugeda/CorreduCloud/internal/adapters/xsd"
	"github.com/jocirugeda/CorreduCloud/internal/app"
	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

var (
	dirTestdata = filepath.Join("..", "..", "..", "testdata", "eiac", "v06")
	dirXSD      = filepath.Join("..", "..", "..", "xsd")
)

// ingesta monta el caso de uso con el repositorio sobre la transacción del
// test, el validador XSD real y el lector V06.
func ingesta(t *testing.T, tx pgx.Tx) *app.Ingesta {
	t.Helper()
	if _, err := exec.LookPath("xmllint"); err != nil {
		t.Skip("xmllint no está instalado")
	}
	if m, _ := filepath.Glob(filepath.Join(dirXSD, "v06", "ProcesosEIAC*.xsd")); len(m) == 0 {
		t.Skip("faltan los XSD oficiales V06 en xsd/v06")
	}
	return &app.Ingesta{
		Repo:      postgres.NewRepository(tx),
		Validador: xsd.Validator{Dir: dirXSD},
		Lectores:  []ports.EIACReader{v06.NewReader(), v071.NewReader()},
		DirTemp:   t.TempDir(),
	}
}

// copia escribe en un directorio temporal el fichero de testdata con los
// reemplazos indicados (pares antes, después).
func copia(t *testing.T, nombre string, reemplazos ...string) string {
	t.Helper()
	return copiaDe(t, dirTestdata, nombre, reemplazos...)
}

func copiaDe(t *testing.T, dir, nombre string, reemplazos ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, nombre))
	if err != nil {
		t.Fatal(err)
	}
	s := strings.NewReplacer(reemplazos...).Replace(string(b))
	path := filepath.Join(t.TempDir(), nombre)
	if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func contar(t *testing.T, ctx context.Context, tx pgx.Tx, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := tx.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func ingerir(t *testing.T, ctx context.Context, in *app.Ingesta, path string) app.ResultadoIngesta {
	t.Helper()
	res, err := in.IngestFile(ctx, path)
	if err != nil {
		t.Fatalf("ingerir %s: %v", filepath.Base(path), err)
	}
	return res
}

func TestIngestaFicherosDePrueba(t *testing.T) {
	ctx, tx := beginTx(t)
	in := ingesta(t, tx)

	casos := []struct {
		fichero        string
		estado         string
		total, ok      int
		conIncidencias bool
	}{
		{"polizas_autos.xml", ports.FicheroProcesado, 2, 2, false},
		{"polizas_hogar.xml", ports.FicheroProcesado, 1, 1, false},
		{"polizas_vida.xml", ports.FicheroProcesado, 1, 1, false},
		{"polizas_incidencias.xml", ports.FicheroConAvisos, 3, 1, true},
	}
	for _, c := range casos {
		res := ingerir(t, ctx, in, copia(t, c.fichero))
		if res.Estado != c.estado || res.RegistrosTotal != c.total || res.RegistrosOK != c.ok ||
			(len(res.Incidencias) > 0) != c.conIncidencias {
			t.Errorf("%s: estado %s, %d/%d registros, incidencias %v; se esperaba %s, %d/%d",
				c.fichero, res.Estado, res.RegistrosOK, res.RegistrosTotal, res.Incidencias, c.estado, c.ok, c.total)
		}

		var estado string
		var total, ok, incs int
		err := tx.QueryRow(ctx, `SELECT estado, registros_total, registros_ok,
			(SELECT count(*) FROM incidencia_ingesta WHERE fichero_id = f.id)
			FROM fichero_eiac f WHERE id = $1`, res.FicheroID).Scan(&estado, &total, &ok, &incs)
		if err != nil {
			t.Fatal(err)
		}
		if estado != c.estado || total != c.total || ok != c.ok || incs != len(res.Incidencias) {
			t.Errorf("%s en BD: %s %d/%d, %d incidencias", c.fichero, estado, ok, total, incs)
		}
	}

	// Cliente unificado con la póliza, intervinientes, contacto principal y outbox.
	if n := contar(t, ctx, tx, `SELECT count(*) FROM poliza_interviniente pi
		JOIN cliente c ON c.id = pi.cliente_id WHERE c.documento = '12345678Z'`); n == 0 {
		t.Error("el cliente 12345678Z no interviene en ninguna póliza")
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM outbox WHERE publicado_en IS NULL AND agregado <> 'FICHERO'`); n == 0 {
		t.Error("no se han encolado eventos de publicación")
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM movimiento_poliza m
		JOIN fichero_eiac f ON f.id = m.fichero_id WHERE f.nombre_original = 'polizas_autos.xml'`); n != 2 {
		t.Errorf("movimientos de polizas_autos = %d, se esperaban 2", n)
	}
	// AUT-0001 es de este año (NP); AUT-0002, de 2023 renovada (CA).
	if n := contar(t, ctx, tx, `SELECT count(*) FROM poliza
		WHERE (numero_poliza = 'AUT-0001' AND nueva_produccion AND fecha_efecto_inicial = '2026-03-01')
		   OR (numero_poliza = 'AUT-0002' AND NOT nueva_produccion AND fecha_efecto_inicial = '2023-11-01')`); n != 2 {
		t.Errorf("nueva producción y efecto inicial de AUT-0001/AUT-0002: %d pólizas correctas, se esperaban 2", n)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM auditoria WHERE autor = 'ingesta:polizas_autos.xml'`); n == 0 {
		t.Error("la auditoría no registra el autor de la ingesta")
	}
}

func TestIngestaIdempotente(t *testing.T) {
	ctx, tx := beginTx(t)
	in := ingesta(t, tx)

	primero := ingerir(t, ctx, in, copia(t, "polizas_autos.xml"))
	if primero.Estado != ports.FicheroProcesado {
		t.Fatalf("estado = %s: %v", primero.Estado, primero.Incidencias)
	}

	// El mismo fichero: duplicado, no se toca nada.
	dup := ingerir(t, ctx, in, copia(t, "polizas_autos.xml"))
	if !dup.Duplicado || dup.FicheroID != primero.FicheroID || !dup.Rechazado() {
		t.Errorf("se esperaba duplicado del fichero %s: %+v", primero.FicheroID, dup)
	}

	// Mismos datos en otro fichero (distinto SHA-256): solo el movimiento.
	auditoria := contar(t, ctx, tx, `SELECT count(*) FROM auditoria`)
	// Los informes de ingesta (FICHERO) se encolan siempre, uno por fichero.
	outbox := contar(t, ctx, tx, `SELECT count(*) FROM outbox WHERE agregado <> 'FICHERO'`)
	otro := ingerir(t, ctx, in, copia(t, "polizas_autos.xml", "SINTÉTICO", "SINTÉTICO (copia)"))
	if otro.Duplicado || otro.Estado != ports.FicheroProcesado {
		t.Fatalf("reingesta: %+v", otro)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM auditoria`); n != auditoria {
		t.Errorf("la reingesta sin cambios deja %d filas de auditoría", n-auditoria)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM outbox WHERE agregado <> 'FICHERO'`); n != outbox {
		t.Errorf("la reingesta sin cambios encola %d eventos", n-outbox)
	}
}

func TestIngestaNombreDiscrepante(t *testing.T) {
	ctx, tx := beginTx(t)
	in := ingesta(t, tx)

	ingerir(t, ctx, in, copia(t, "polizas_autos.xml"))
	res := ingerir(t, ctx, in, copia(t, "polizas_autos.xml",
		"<Nombre>María</Nombre>", "<Nombre>Tomasa</Nombre>",
		"<Apellido1>García</Apellido1>", "<Apellido1>Fernández</Apellido1>",
		"<Apellido2>López</Apellido2>", "<Apellido2>Pérez</Apellido2>"))

	if res.Estado != ports.FicheroConAvisos || res.RegistrosOK != 2 {
		t.Fatalf("estado %s, %d ok: %v", res.Estado, res.RegistrosOK, res.Incidencias)
	}
	hay := false
	for _, inc := range res.Incidencias {
		if inc.Codigo == domain.CodigoNombreDiscrepante && inc.Severidad == ports.SeveridadAviso && inc.XPath != "" {
			hay = true
		}
	}
	if !hay {
		t.Errorf("falta el aviso %s con XPath: %v", domain.CodigoNombreDiscrepante, res.Incidencias)
	}

	var nombre string
	if err := tx.QueryRow(ctx, `SELECT nombre FROM cliente WHERE documento = '12345678Z'`).Scan(&nombre); err != nil {
		t.Fatal(err)
	}
	if nombre != "María" {
		t.Errorf("nombre = %q: se debía conservar el guardado", nombre)
	}
}

func TestIngestaRegistroRechazadoNoAbortaElFichero(t *testing.T) {
	ctx, tx := beginTx(t)
	in := ingesta(t, tx)

	// La primera póliza de autos con una compañía fuera del catálogo: ERROR en
	// ese registro, la segunda se guarda.
	path := copia(t, "polizas_autos.xml")
	b, err := os.ReadFile(path) //nolint:gosec // fichero temporal del test
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	i := strings.Index(s, "<Poliza>")
	j := strings.Index(s[i:], "<CodigoDGS>C0058</CodigoDGS>") + i
	s = s[:j] + "<CodigoDGS>C9999</CodigoDGS>" + s[j+len("<CodigoDGS>C0058</CodigoDGS>"):]
	if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}

	res := ingerir(t, ctx, in, path)
	if res.Estado != ports.FicheroConAvisos || res.RegistrosTotal != 2 || res.RegistrosOK != 1 {
		t.Fatalf("estado %s, %d/%d: %v", res.Estado, res.RegistrosOK, res.RegistrosTotal, res.Incidencias)
	}
	if len(res.Incidencias) != 1 || res.Incidencias[0].Codigo != ports.CodCompaniaDesconocida ||
		res.Incidencias[0].XPath != "/ProcesosEIAC/Objetos/Poliza[1]" {
		t.Errorf("incidencias = %v", res.Incidencias)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM movimiento_poliza WHERE fichero_id = $1`, res.FicheroID); n != 1 {
		t.Errorf("movimientos = %d, se esperaba 1 (el registro rechazado no deja rastro)", n)
	}
}

func TestIngestaXSDInvalido(t *testing.T) {
	ctx, tx := beginTx(t)
	in := ingesta(t, tx)

	res := ingerir(t, ctx, in, copia(t, "polizas_autos.xml", "<ClaseVia>Calle</ClaseVia>", "<ClaseVia>Calle</ClaseVia><Inventado/>"))
	if res.Estado != ports.FicheroRechazado || !res.Rechazado() || len(res.Incidencias) == 0 ||
		res.Incidencias[0].Codigo != ports.CodXSDInvalido {
		t.Fatalf("se esperaba RECHAZADO por XSD: %+v", res)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM movimiento_poliza WHERE fichero_id = $1`, res.FicheroID); n != 0 {
		t.Errorf("un fichero rechazado guarda %d movimientos", n)
	}
}

func TestIngestaFicheroDemasiadoGrande(t *testing.T) {
	ctx, tx := beginTx(t)
	in := ingesta(t, tx)
	in.MaxBytes = 100

	res := ingerir(t, ctx, in, copia(t, "polizas_vida.xml"))
	if res.Estado != ports.FicheroRechazado || len(res.Incidencias) != 1 ||
		res.Incidencias[0].Codigo != ports.CodFicheroDemasiadoGrande {
		t.Fatalf("se esperaba RECHAZADO por tamaño: %+v", res)
	}
}

// TestIngestaV071 ingiere un fichero V07.1 y después el mismo contenido en
// V06: la póliza y sus clientes se unifican y la segunda ingesta no cambia nada.
func TestIngestaV071(t *testing.T) {
	ctx, tx := beginTx(t)
	in := ingesta(t, tx)
	if m, _ := filepath.Glob(filepath.Join(dirXSD, "v07_1", "ProcesosEIAC*.xsd")); len(m) == 0 {
		t.Skip("faltan los XSD oficiales V07.1 en xsd/v07_1")
	}

	res := ingerir(t, ctx, in, copiaDe(t, filepath.Join(dirTestdata, "..", "v071"), "polizas_autos.xml"))
	if res.Estado != ports.FicheroProcesado || res.RegistrosOK != 2 {
		t.Fatalf("V07.1: %+v", res)
	}
	var version string
	if err := tx.QueryRow(ctx, `SELECT version_eiac FROM fichero_eiac WHERE id = $1`, res.FicheroID).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != ports.EIACVersionV071 {
		t.Errorf("version_eiac = %s", version)
	}

	auditoria := contar(t, ctx, tx, `SELECT count(*) FROM auditoria`)
	clientes := contar(t, ctx, tx, `SELECT count(*) FROM outbox WHERE agregado = 'CLIENTE'`)
	polizas := contar(t, ctx, tx, `SELECT count(*) FROM outbox WHERE agregado = 'POLIZA'`)
	v6 := ingerir(t, ctx, in, copia(t, "polizas_autos.xml"))
	if v6.Estado != ports.FicheroProcesado {
		t.Fatalf("V06: %+v", v6)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM auditoria`); n != auditoria {
		t.Errorf("el mismo contenido en V06 deja %d filas de auditoría", n-auditoria)
	}
	// Los datos son los mismos, pero el objeto EIAC no (CodigoEntidad y el
	// teléfono cambian de forma entre versiones): solo se republican las
	// notas de las pólizas, que lo vuelcan, y no las fichas de los clientes.
	if n := contar(t, ctx, tx, `SELECT count(*) FROM outbox WHERE agregado = 'CLIENTE'`); n != clientes {
		t.Errorf("el mismo contenido en V06 encola %d fichas de cliente", n-clientes)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM outbox WHERE agregado = 'POLIZA'`); n != polizas+2 {
		t.Errorf("el objeto V06 encola %d pólizas, se esperaban 2", n-polizas)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM objeto_eiac WHERE agregado = 'POLIZA'`); n != 4 {
		t.Errorf("objetos EIAC de póliza = %d, se esperaban 4 (V07.1 y V06 de cada una)", n)
	}
}

// TestIngestaMensajes: los mensajes V07.1 se guardan como notas del siniestro
// y sus adjuntos se copian al vault y se registran como documentos.
func TestIngestaMensajes(t *testing.T) {
	ctx, tx := beginTx(t)
	in := ingesta(t, tx)
	if m, _ := filepath.Glob(filepath.Join(dirXSD, "v07_1", "ProcesosEIAC*.xsd")); len(m) == 0 {
		t.Skip("faltan los XSD oficiales V07.1 en xsd/v07_1")
	}
	dirVault := t.TempDir()
	in.Lectores = append(in.Lectores, v071.NewLectorMensajes())
	in.Vault = vault.Store{Dir: dirVault}
	dirV071 := filepath.Join(dirTestdata, "..", "v071")

	if res := ingerir(t, ctx, in, copiaDe(t, dirV071, "polizas_autos.xml")); res.Estado != ports.FicheroProcesado {
		t.Fatalf("pólizas: %+v", res)
	}
	var siniestroID string
	err := tx.QueryRow(ctx, `
		INSERT INTO siniestro (poliza_id, numero_siniestro, fecha_ocurrencia, estado)
		SELECT id, 'S-AUT-0001-01', DATE '2026-11-15', 'ABIERTO' FROM poliza WHERE numero_poliza = 'AUT-0001'
		RETURNING id::text`).Scan(&siniestroID)
	if err != nil {
		t.Fatal(err)
	}

	// El XML y su adjunto llegan juntos al buzón.
	xml := copiaDe(t, dirV071, "mensajes.xml")
	pdf, err := os.ReadFile(filepath.Join(dirV071, "mensajes_adjuntos", "parte_amistoso.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(xml), "parte_amistoso.pdf"), pdf, 0o600); err != nil {
		t.Fatal(err)
	}

	res := ingerir(t, ctx, in, xml)
	if res.Estado != ports.FicheroConAvisos || res.RegistrosTotal != 4 || res.RegistrosOK != 3 || len(res.Adjuntos) != 1 {
		t.Fatalf("mensajes: %+v", res)
	}
	codigos := map[string]int{}
	for _, inc := range res.Incidencias {
		codigos[inc.Codigo]++
	}
	if codigos[ports.CodSiniestroDesconocido] != 1 || codigos[ports.CodAdjuntoNoEncontrado] != 1 {
		t.Errorf("incidencias = %+v", res.Incidencias)
	}

	if n := contar(t, ctx, tx, `SELECT count(*) FROM nota_siniestro WHERE siniestro_id = $1 AND origen = 'EIAC'`, siniestroID); n != 3 {
		t.Errorf("notas = %d, want 3", n)
	}
	var sistema bool
	var fecha string
	err = tx.QueryRow(ctx, `SELECT sistema, to_char(fecha AT TIME ZONE 'Europe/Madrid', 'YYYY-MM-DD HH24:MI')
		FROM nota_siniestro WHERE id_mensaje = 'M-0002'`).Scan(&sistema, &fecha)
	if err != nil || !sistema || fecha != "2026-11-19 12:00" {
		t.Errorf("nota M-0002: sistema=%v fecha=%s err=%v", sistema, fecha, err)
	}

	var tipo, clase, vaultPath, sha string
	err = tx.QueryRow(ctx, `
		SELECT d.tipo, d.clase_eiac, d.vault_path, d.sha256
		FROM documento d JOIN nota_siniestro n ON n.id = d.nota_siniestro_id
		WHERE d.siniestro_id = $1 AND n.id_mensaje = 'M-0001'`, siniestroID).Scan(&tipo, &clase, &vaultPath, &sha)
	if err != nil {
		t.Fatal(err)
	}
	want := "_EIAC/Adjuntos/C0058-S-AUT-0001-01/2026-11-18 C0058 M-0001 parte_amistoso.pdf"
	if tipo != "PARTE" || clase != "SIN-03" || vaultPath != want || len(sha) != 64 {
		t.Errorf("documento = %s %s %q %s", tipo, clase, vaultPath, sha)
	}
	if b, err := os.ReadFile(filepath.Join(dirVault, filepath.FromSlash(vaultPath))); err != nil || string(b) != string(pdf) { //nolint:gosec // test
		t.Errorf("adjunto en el vault: %v", err)
	}
	// Tres mensajes del mismo siniestro: un solo evento.
	if n := contar(t, ctx, tx, `SELECT count(*) FROM outbox WHERE agregado = 'SINIESTRO' AND agregado_id = $1`, siniestroID); n != 1 {
		t.Errorf("eventos del siniestro = %d, want 1", n)
	}

	// Los mismos mensajes en otro fichero: nada cambia.
	otro := copiaDe(t, dirV071, "mensajes.xml", "Datos ficticios.", "Datos ficticios (reenvío).")
	if err := os.WriteFile(filepath.Join(filepath.Dir(otro), "parte_amistoso.pdf"), pdf, 0o600); err != nil {
		t.Fatal(err)
	}
	if r := ingerir(t, ctx, in, otro); r.Duplicado || r.RegistrosOK != 3 {
		t.Fatalf("reenvío: %+v", r)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM nota_siniestro WHERE siniestro_id = $1`, siniestroID); n != 3 {
		t.Errorf("notas tras el reenvío = %d", n)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM outbox WHERE agregado = 'SINIESTRO'`); n != 1 {
		t.Errorf("el reenvío encola %d eventos más", n-1)
	}
}

// TestIngestaRecibos: recibos V06 y V07.1 de una póliza cargada, con las
// reglas de LI (liquidado) y RE (retenido) de PENDIENTES 1.8.
func TestIngestaRecibos(t *testing.T) {
	ctx, tx := beginTx(t)
	in := ingesta(t, tx)
	in.Lectores = append(in.Lectores, v06.NewLectorRecibos(), v071.NewLectorRecibos())
	if m, _ := filepath.Glob(filepath.Join(dirXSD, "v07_1", "ProcesosEIAC*.xsd")); len(m) == 0 {
		t.Skip("faltan los XSD oficiales V07.1 en xsd/v07_1")
	}

	if res := ingerir(t, ctx, in, copia(t, "polizas_autos.xml")); res.Estado != ports.FicheroProcesado {
		t.Fatalf("pólizas: %+v", res)
	}
	res := ingerir(t, ctx, in, copia(t, "recibos.xml"))
	if res.Estado != ports.FicheroConAvisos || res.RegistrosTotal != 7 || res.RegistrosOK != 6 ||
		len(res.Incidencias) != 1 || res.Incidencias[0].Codigo != ports.CodPolizaDesconocida {
		t.Fatalf("recibos: %+v", res)
	}

	type fila struct {
		estado, tipo            string
		liquidado, retenido     bool
		fechaLiquidacion        *string
		total, impuestos, comis string
	}
	leer := func(numero string) fila {
		t.Helper()
		var f fila
		err := tx.QueryRow(ctx, `
			SELECT estado, tipo, liquidado_cia, retenido_cia, to_char(fecha_liquidacion, 'YYYY-MM-DD'),
			       prima_total::text, coalesce(impuestos::text, ''), coalesce(comision::text, '')
			FROM recibo WHERE numero_recibo = $1`, numero).
			Scan(&f.estado, &f.tipo, &f.liquidado, &f.retenido, &f.fechaLiquidacion, &f.total, &f.impuestos, &f.comis)
		if err != nil {
			t.Fatalf("recibo %s: %v", numero, err)
		}
		return f
	}
	if f := leer("R-0001"); f.estado != "COBRADO" || f.tipo != "NUEVA_PRODUCCION" || f.total != "412.50" || f.impuestos != "37.50" || f.comis != "41.25" {
		t.Errorf("R-0001 = %+v", f)
	}
	if f := leer("R-0002"); f.estado != "COBRADO" || !f.liquidado || f.fechaLiquidacion == nil || *f.fechaLiquidacion != "2026-04-30" {
		t.Errorf("R-0002 (LI) = %+v", f)
	}
	if f := leer("R-0003"); f.estado != "PENDIENTE" || !f.retenido {
		t.Errorf("R-0003 (RE) = %+v", f)
	}
	if f := leer("R-0005"); f.tipo != "EXTORNO" || f.total != "-60.00" {
		t.Errorf("R-0005 = %+v", f)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM outbox WHERE agregado = 'RECIBO'`); n != 6 {
		t.Errorf("eventos de recibo = %d, want 6", n)
	}

	// Los mismos recibos en V07.1: los datos no cambian, pero el objeto EIAC
	// sí (CodigoEntidad cambia de forma), así que las notas se republican.
	auditoria := contar(t, ctx, tx, `SELECT count(*) FROM auditoria`)
	if r := ingerir(t, ctx, in, copiaDe(t, filepath.Join(dirTestdata, "..", "v071"), "recibos.xml")); r.RegistrosOK != 6 {
		t.Fatalf("V07.1: %+v", r)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM auditoria`); n != auditoria {
		t.Errorf("la reingesta deja %d filas de auditoría", n-auditoria)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM outbox WHERE agregado = 'RECIBO'`); n != 12 {
		t.Errorf("la reingesta V07.1 encola %d eventos, se esperaban 6", n-6)
	}
	// Otra vez V07.1 con otro SHA-256: el objeto es idéntico al último.
	if r := ingerir(t, ctx, in, copiaDe(t, filepath.Join(dirTestdata, "..", "v071"), "recibos.xml", "SINTÉTICO", "SINTÉTICO (copia)")); r.RegistrosOK != 6 {
		t.Fatalf("V07.1 copia: %+v", r)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM outbox WHERE agregado = 'RECIBO'`); n != 12 {
		t.Errorf("el mismo objeto encola %d eventos", n-12)
	}
	auditoria = contar(t, ctx, tx, `SELECT max(id) FROM auditoria`)

	// R-0004 (DEVUELTO) llega retenido: sigue DEVUELTO. R-0002 llega CO: sigue liquidado.
	cambiado := copia(t, "recibos.xml",
		"<IdRecibo>R-0004</IdRecibo>\n\t\t\t\t<SituacionRecibo>DE</SituacionRecibo>", "<IdRecibo>R-0004</IdRecibo>\n\t\t\t\t<SituacionRecibo>RE</SituacionRecibo>",
		"<IdRecibo>R-0002</IdRecibo>\n\t\t\t\t<SituacionRecibo>LI</SituacionRecibo>", "<IdRecibo>R-0002</IdRecibo>\n\t\t\t\t<SituacionRecibo>CO</SituacionRecibo>",
	)
	if r := ingerir(t, ctx, in, cambiado); r.RegistrosOK != 6 {
		t.Fatalf("cambiado: %+v", r)
	}
	if f := leer("R-0004"); f.estado != "DEVUELTO" || !f.retenido {
		t.Errorf("R-0004 (DE y luego RE) = %+v", f)
	}
	if f := leer("R-0002"); f.estado != "COBRADO" || !f.liquidado || f.fechaLiquidacion == nil {
		t.Errorf("R-0002 (LI y luego CO) = %+v", f)
	}
	// En el modelo solo cambia R-0004; las notas, todas, porque vuelven a
	// llegar los objetos en V06 (el último era V07.1).
	if n := contar(t, ctx, tx, `SELECT count(DISTINCT a.registro_id) FROM auditoria a
		JOIN recibo r ON r.id::text = a.registro_id
		WHERE a.tabla = 'recibo' AND a.id > $1 AND r.numero_recibo <> 'R-0004'`, auditoria); n != 0 {
		t.Errorf("el cambio modifica %d recibos además de R-0004", n)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM outbox WHERE agregado = 'RECIBO'`); n != 18 {
		t.Errorf("eventos tras el cambio = %d, want 18", n)
	}
	// El último objeto de R-0002 es el que llega CO; el de R-0001, el V06 del
	// principio, que vuelve a ser el último sin duplicarse.
	if n := contar(t, ctx, tx, `SELECT count(*) FROM objeto_eiac o JOIN recibo r ON r.id = o.agregado_id
		WHERE r.numero_recibo = 'R-0001'`); n != 2 {
		t.Errorf("objetos de R-0001 = %d, want 2 (V06 y V07.1)", n)
	}
	var situacion string
	if err := tx.QueryRow(ctx, `SELECT o.datos::text FROM objeto_eiac o JOIN recibo r ON r.id = o.agregado_id
		WHERE r.numero_recibo = 'R-0002' ORDER BY o.recibido_en DESC, o.id DESC LIMIT 1`).Scan(&situacion); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(situacion, `{"n": "SituacionRecibo", "v": "CO"}`) {
		t.Errorf("último objeto de R-0002 = %s", situacion)
	}
}

// TestIngestaSiniestros: siniestros V06 y V07.1 de pólizas cargadas, con las
// situaciones de PENDIENTES 1.9 (AP y RA son ABIERTO), y mensajes V07.1 sobre
// un siniestro cargado por EIAC.
func TestIngestaSiniestros(t *testing.T) {
	ctx, tx := beginTx(t)
	in := ingesta(t, tx)
	in.Lectores = append(in.Lectores, v06.NewLectorSiniestros(), v071.NewLectorSiniestros(), v071.NewLectorMensajes())
	in.Vault = vault.Store{Dir: t.TempDir()}
	if m, _ := filepath.Glob(filepath.Join(dirXSD, "v07_1", "ProcesosEIAC*.xsd")); len(m) == 0 {
		t.Skip("faltan los XSD oficiales V07.1 en xsd/v07_1")
	}
	dirV071 := filepath.Join(dirTestdata, "..", "v071")

	if res := ingerir(t, ctx, in, copia(t, "polizas_autos.xml")); res.Estado != ports.FicheroProcesado {
		t.Fatalf("pólizas: %+v", res)
	}
	res := ingerir(t, ctx, in, copia(t, "siniestros.xml"))
	if res.Estado != ports.FicheroConAvisos || res.RegistrosTotal != 5 || res.RegistrosOK != 4 ||
		len(res.Incidencias) != 1 || res.Incidencias[0].Codigo != ports.CodPolizaDesconocida {
		t.Fatalf("siniestros: %+v", res)
	}

	leer := func(numero string) (estado string, cierre *string, pagado *string) {
		t.Helper()
		err := tx.QueryRow(ctx, `SELECT estado, to_char(fecha_cierre, 'YYYY-MM-DD'), importe_pagado::text
			FROM siniestro WHERE numero_siniestro = $1`, numero).Scan(&estado, &cierre, &pagado)
		if err != nil {
			t.Fatalf("siniestro %s: %v", numero, err)
		}
		return estado, cierre, pagado
	}
	if e, c, _ := leer("S-AUT-0001-01"); e != "ABIERTO" || c != nil {
		t.Errorf("S-AUT-0001-01 = %s %v", e, c)
	}
	if e, c, p := leer("S-AUT-0001-02"); e != "CERRADO" || c == nil || *c != "2026-06-30" || p == nil || *p != "370.50" {
		t.Errorf("S-AUT-0001-02 = %s %v %v", e, c, p)
	}
	if e, c, _ := leer("S-AUT-0002-01"); e != "ABIERTO" || c != nil {
		t.Errorf("S-AUT-0002-01 (RA) = %s %v", e, c)
	}
	if e, _, _ := leer("S-AUT-0002-02"); e != "RECHAZADO" {
		t.Errorf("S-AUT-0002-02 = %s", e)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM outbox WHERE agregado = 'SINIESTRO'`); n != 4 {
		t.Errorf("eventos de siniestro = %d, want 4", n)
	}

	// Los mismos siniestros en V07.1: los datos no cambian; la nota sí, porque
	// vuelca también el objeto V07.1.
	auditoria := contar(t, ctx, tx, `SELECT count(*) FROM auditoria`)
	if r := ingerir(t, ctx, in, copiaDe(t, dirV071, "siniestros.xml")); r.RegistrosOK != 4 {
		t.Fatalf("V07.1: %+v", r)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM auditoria`); n != auditoria {
		t.Errorf("la reingesta deja %d filas de auditoría", n-auditoria)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM outbox WHERE agregado = 'SINIESTRO'`); n != 8 {
		t.Errorf("la reingesta V07.1 encola %d eventos, se esperaban 4", n-4)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM objeto_eiac o JOIN siniestro s ON s.id = o.agregado_id
		WHERE o.agregado = 'SINIESTRO' AND s.numero_siniestro = 'S-AUT-0001-02'`); n != 2 {
		t.Errorf("objetos de S-AUT-0001-02 = %d, want 2 (V06 y V07.1)", n)
	}

	// Los mensajes de S-AUT-0001-01 ya encuentran su siniestro.
	r := ingerir(t, ctx, in, copiaDe(t, dirV071, "mensajes.xml"))
	if r.RegistrosOK != 3 {
		t.Errorf("mensajes: %+v", r)
	}
	if n := contar(t, ctx, tx, `SELECT count(*) FROM nota_siniestro n JOIN siniestro s ON s.id = n.siniestro_id
		WHERE s.numero_siniestro = 'S-AUT-0001-01'`); n != 3 {
		t.Errorf("notas = %d, want 3", n)
	}
	// Los mensajes se vuelcan con el siniestro: sus objetos van al siniestro.
	if n := contar(t, ctx, tx, `SELECT count(*) FROM objeto_eiac o JOIN siniestro s ON s.id = o.agregado_id
		WHERE o.elemento = 'Mensaje' AND s.numero_siniestro = 'S-AUT-0001-01'`); n != 3 {
		t.Errorf("objetos <Mensaje> de S-AUT-0001-01 = %d, want 3", n)
	}
}
