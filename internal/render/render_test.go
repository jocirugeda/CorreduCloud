package render_test

import (
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
	"github.com/jocirugeda/CorreduCloud/internal/render"
)

var update = flag.Bool("update", false, "regenera los golden de testdata/vault")

var dirGolden = filepath.Join("..", "..", "testdata", "vault")

func dia(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func ptr[T any](v T) *T { return &v }

func importe(s string) *domain.Importe {
	i, err := domain.ParseImporte(s)
	if err != nil {
		panic(err)
	}
	return &i
}

var (
	marca = time.Date(2026, 12, 6, 9, 15, 0, 0, time.UTC)

	maria = ports.ClienteVault{
		ID:            uuid.MustParse("00000000-0000-0000-0000-00000000c001"),
		TipoDocumento: "NIF", Documento: "12345678Z", TipoPersona: "F",
		Nombre: "María", Apellido1: "García", Apellido2: "López",
		FechaNacimiento: ptr(dia("1980-04-15")),
		Email:           "maria.garcia@example.com", Telefono: "+34600000001",
		Direccion:   "Calle Mayor 1 | 2º B, 28001 Madrid",
		Actualizado: marca,
	}
	pedro = ports.ClienteVault{
		ID:            uuid.MustParse("00000000-0000-0000-0000-00000000c002"),
		TipoDocumento: "NIF", Documento: "87654321X", TipoPersona: "F",
		Nombre: "Pedro", Apellido1: "Ruiz", Actualizado: marca.Add(-time.Hour),
	}
	poliza = ports.PolizaVault{
		ID:          uuid.MustParse("00000000-0000-0000-0000-00000000a001"),
		CompaniaDGS: "C0058", CompaniaNombre: "MAPFRE ESPAÑA", CompaniaEtiqueta: "compania/MAPFRE",
		RamoCodigo: "2101", RamoNombre: "Responsabilidad civil en vehículos terrestres automóviles", RamoEtiqueta: "ramo/auto",
		Numero: "0960123456", Estado: "VIGENTE",
		FechaEfecto: dia("2026-03-01"), FechaEfectoInicial: dia("2026-03-01"), NuevaProduccion: true,
		FechaVencimiento: ptr(dia("2027-03-01")),
		FormaPago:        "ANUAL", PrimaTotal: importe("412.50"), Producto: "Autos Plus",
		DescripcionRiesgo: "Turismo 1234-ABC",
		Actualizado:       marca.Add(-2 * time.Hour),
		Tomador:           maria,
		Intervinientes: []ports.IntervinienteVault{
			{Rol: "TOMADOR", Cliente: maria},
			{Rol: "CONDUCTOR", Cliente: pedro},
		},
	}
	recibo = ports.ReciboVault{
		ID:     uuid.MustParse("00000000-0000-0000-0000-00000000b001"),
		Poliza: poliza, Numero: "R00123", Tipo: "CARTERA", Estado: "PENDIENTE",
		FechaEfecto: dia("2026-03-01"), FechaVencimiento: ptr(dia("2026-06-01")),
		PrimaNeta: importe("350.00"), Impuestos: importe("62.50"), PrimaTotal: *importe("412.50"),
		Comision: importe("41.25"), Retenido: true,
		Actualizado: marca.Add(-3 * time.Hour),
	}
	siniestro = ports.SiniestroVault{
		ID:     uuid.MustParse("00000000-0000-0000-0000-00000000d001"),
		Poliza: poliza, Numero: "2026-0042", Estado: "ABIERTO",
		Descripcion:     "Colisión por alcance en semáforo",
		FechaOcurrencia: dia("2026-11-15"), FechaApertura: ptr(dia("2026-11-16")),
		Reserva:     importe("1500.00"),
		Actualizado: marca.Add(-4 * time.Hour),
		Mensajes: []ports.MensajeVault{
			{
				IDMensaje: "M-0001", Fecha: time.Date(2026, 11, 18, 8, 30, 0, 0, time.UTC),
				TituloEntidad: "Reclamación iniciada",
				Texto:         "Parte firmado por ambos conductores.\n# no es un encabezado",
				Adjuntos: []ports.AdjuntoVault{{
					Path:        "_EIAC/Adjuntos/C0058-2026-0042/2026-11-18 C0058 M-0001 parte_amistoso.pdf",
					Descripcion: "Parte amistoso",
				}},
			},
			{IDMensaje: "M-0002", Fecha: time.Date(2026, 11, 19, 11, 0, 0, 0, time.UTC), Texto: "Perito asignado."},
		},
		Objetos: []ports.ObjetoEIACVault{{
			Fichero: "3_siniestros_C0058.xml", Recibido: time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC),
			Objeto: domain.NodoEIAC{Nombre: "Siniestro", Hijos: []domain.NodoEIAC{
				{Nombre: "IdSiniestro", Valor: "2026-0042"},
				{Nombre: "Situacion", Hijos: []domain.NodoEIAC{{Nombre: "CodigoSituacion", Valor: "AP"}}},
			}},
		}},
	}
	informe = ports.InformeVault{
		ID:             uuid.MustParse("00000000-0000-0000-0000-00000000e001"),
		NombreOriginal: "recibos.xml", SHA256: strings.Repeat("ab", 32),
		VersionEIAC: "V06", TipoMensaje: "RECIBO", CompaniaDGS: "C0058", Estado: "CON_AVISOS",
		RegistrosTotal: ptr(7), RegistrosOK: ptr(6),
		Recibido: marca, Procesado: ptr(marca.Add(time.Second)),
		Incidencias: []ports.EIACRecordError{{
			Severidad: "ERROR", Codigo: "POLIZA_DESCONOCIDA",
			Mensaje: "la póliza AUT-9999 no está en la cartera", XPath: "/ProcesosEIAC/Objetos/Recibo[7]",
		}},
	}
)

func comparar(t *testing.T, nombre string, nota render.Nota, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join(dirGolden, nombre)
	if *update {
		if err := os.WriteFile(golden, nota.Contenido, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("leer %s (¿falta -update?): %v", golden, err)
	}
	if string(nota.Contenido) != string(want) {
		t.Errorf("%s no coincide con el golden; para regenerarlo: go test ./internal/render -update\n--- obtenido:\n%s", nombre, nota.Contenido)
	}
}

// TestNotas compara cada tipo de nota con su golden en testdata/vault.
func TestNotas(t *testing.T) {
	nota, err := render.Cliente(ports.FichaClienteVault{
		Cliente:            maria,
		Polizas:            []ports.PolizaClienteVault{{Poliza: poliza, Roles: []string{"ASEGURADO", "TOMADOR"}}},
		RecibosPendientes:  []ports.ReciboVault{recibo},
		SiniestrosAbiertos: []ports.SiniestroVault{siniestro},
		Contactos: []ports.ContactoVault{
			{Tipo: "MOVIL", Valor: "+34600000001", Principal: true},
			{Tipo: "MOVIL", Valor: "+34611111111"},
			{Tipo: "TEL", Valor: "+34910000001"},
			{Tipo: "EMAIL", Valor: "maria.garcia@example.com", Principal: true},
			{Tipo: "EMAIL", Valor: "maria@trabajo.example.com"},
			{Tipo: "DIRECCION", Valor: "Calle Mayor 1 | 2º B, 28001 Madrid", Principal: true},
		},
		Relacionados: []ports.RelacionadoVault{
			{Cliente: pedro, Vinculos: []ports.VinculoVault{{Poliza: poliza, Roles: []string{"CONDUCTOR"}}}},
		},
	})
	comparar(t, "cliente.md", nota, err)
	if nota.Nombre != "12345678Z - García López, María" {
		t.Errorf("nombre del cliente = %q", nota.Nombre)
	}
	if want := []string{"compania/MAPFRE", "ramo/auto", "tipo_doc/ficha"}; !slices.Equal(nota.Etiquetas, want) {
		t.Errorf("etiquetas del cliente = %v, want %v", nota.Etiquetas, want)
	}

	// Póliza con recibos de dos ejercicios: la nota lleva el pendiente, el
	// último ejercicio y el resumen; cada ejercicio tiene su nota (ADR 0009).
	cobrado := recibo
	cobrado.ID = uuid.MustParse("00000000-0000-0000-0000-00000000b009")
	cobrado.Numero, cobrado.Estado, cobrado.Tipo = "R00042", "COBRADO", "CARTERA"
	cobrado.FechaEfecto, cobrado.FechaVencimiento = dia("2025-03-15"), nil
	np := ports.NotaPolizaVault{
		Poliza: poliza, Recibos: []ports.ReciboVault{recibo, cobrado}, Siniestros: []ports.SiniestroVault{siniestro},
	}
	nota, err = render.Poliza(np)
	comparar(t, "poliza.md", nota, err)
	anuales, err := render.RecibosAnuales(np, "P")
	if err != nil || len(anuales) != 2 {
		t.Fatalf("RecibosAnuales: %d, %v", len(anuales), err)
	}
	if anuales[0].Parte != "recibos/2026" || anuales[0].Ruta != "P/Recibos/2026/Recibos 2026 MAPFRE-0960123456 (auto).md" {
		t.Errorf("recibos de 2026: %s %s", anuales[0].Parte, anuales[0].Ruta)
	}
	comparar(t, "recibos_anio.md", anuales[1].Nota, nil)
	if want := []string{"anio/2025", "compania/MAPFRE", "ramo/auto", "tipo_doc/recibos_ejercicio"}; !slices.Equal(anuales[1].Nota.Etiquetas, want) {
		t.Errorf("etiquetas de los recibos de un ejercicio = %v, want %v", anuales[1].Nota.Etiquetas, want)
	}

	nota, err = render.Recibo(recibo)
	comparar(t, "recibo.md", nota, err)
	if want := []string{"anio/2026", "compania/MAPFRE", "estado/pendiente_cobro", "ramo/auto", "tipo_doc/recibo"}; !slices.Equal(nota.Etiquetas, want) {
		t.Errorf("etiquetas del recibo = %v, want %v", nota.Etiquetas, want)
	}

	nota, err = render.Siniestro(siniestro)
	comparar(t, "siniestro.md", nota, err)
	partes, err := render.PartesSiniestro(siniestro, "S")
	if err != nil || len(partes) != len(siniestro.Objetos)+len(siniestro.Mensajes) {
		t.Fatalf("PartesSiniestro: %d, %v", len(partes), err)
	}
	for _, np := range partes {
		switch {
		case np.Parte == "movimiento/001":
			comparar(t, "siniestro_movimiento.md", np.Nota, nil)
		case np.Parte == "mensaje/M-0001" && strings.HasPrefix(np.Ruta, "S/Tramitación/"):
			comparar(t, "siniestro_mensaje.md", np.Nota, nil)
		}
	}

	nota, err = render.Informe(informe)
	comparar(t, "informe.md", nota, err)

	// Compañía: desglose por ramos (una anulada no suma prima vigente).
	hogar := poliza
	hogar.ID = uuid.MustParse("00000000-0000-0000-0000-00000000a002")
	hogar.RamoCodigo, hogar.RamoNombre, hogar.RamoEtiqueta = "281", "Incendio y elementos naturales", "ramo/hogar"
	hogar.Numero, hogar.PrimaTotal, hogar.Tomador = "HOG-7", importe("300.00"), pedro
	anulada := poliza
	anulada.ID = uuid.MustParse("00000000-0000-0000-0000-00000000a003")
	anulada.Numero, anulada.Estado = "0960999999", "ANULADA"
	nota, err = render.Compania(ports.NotaCompaniaVault{
		Compania: ports.CompaniaVault{ID: uuid.MustParse("00000000-0000-0000-0000-00000000d001"),
			DGS: "C0058", Nombre: "MAPFRE ESPAÑA", Etiqueta: "compania/MAPFRE"},
		Polizas: []ports.PolizaVault{poliza, anulada, hogar},
	})
	comparar(t, "compania.md", nota, err)
	if nota.Nombre != "MAPFRE ESPAÑA (C0058)" {
		t.Errorf("nombre de la compañía = %q", nota.Nombre)
	}
	ramos, err := render.RamosCompania(ports.NotaCompaniaVault{
		Compania: ports.CompaniaVault{ID: uuid.MustParse("00000000-0000-0000-0000-00000000d001"),
			DGS: "C0058", Nombre: "MAPFRE ESPAÑA", Etiqueta: "compania/MAPFRE"},
		Polizas: []ports.PolizaVault{poliza, anulada, hogar},
	})
	if err != nil || len(ramos) != 2 {
		t.Fatalf("RamosCompania: %d, %v", len(ramos), err)
	}
	if ramos[0].Ruta != "Compañías/MAPFRE ESPAÑA (C0058)/MAPFRE ESPAÑA (C0058) - Incendio y elementos naturales (281).md" ||
		ramos[0].Parte != "ramo/281" {
		t.Errorf("ramo: %s %s", ramos[0].Parte, ramos[0].Ruta)
	}
	comparar(t, "compania_ramo.md", ramos[0].Nota, nil)
	if got := render.RutaCompania(ports.CompaniaVault{DGS: "C0058", Nombre: "MAPFRE ESPAÑA"}); got != "Compañías/MAPFRE ESPAÑA (C0058)/MAPFRE ESPAÑA (C0058).md" {
		t.Errorf("nota de la compañía: %q", got)
	}

	sin := ports.SiniestroVault{Poliza: poliza, Numero: "S-1", Estado: "CERRADO", FechaOcurrencia: dia("2025-01-02")}
	nota, err = render.Siniestro(sin)
	if err != nil || !strings.Contains(string(nota.Contenido), "Sin mensajes.") ||
		!slices.Contains(nota.Etiquetas, "estado/siniestro_cerrado") {
		t.Errorf("siniestro sin mensajes: %v\n%s", err, nota.Contenido)
	}
}

func TestNombres(t *testing.T) {
	empresa := ports.ClienteVault{Documento: "B12345674", TipoPersona: "J", Nombre: "Transportes Ejemplo, S.L."}
	if got := render.NombreCliente(empresa); got != "B12345674 - Transportes Ejemplo, S.L" {
		t.Errorf("persona jurídica: %q", got)
	}
	if got := render.CarpetaCliente(maria); got != "Clientes/12345678Z - García López, María" {
		t.Errorf("carpeta del cliente: %q", got)
	}

	colectiva := poliza
	colectiva.Certificado = "0007"
	colectiva.Numero = "AB/12:3"
	carpeta := render.CarpetaPoliza("Clientes/X", colectiva)
	if carpeta != "Clientes/X/Pólizas/MAPFRE-AB-12-3-0007 (auto)" {
		t.Errorf("carpeta de la colectiva: %q", carpeta)
	}
	if got := render.RutaNotaCarpeta(carpeta); got != carpeta+"/MAPFRE-AB-12-3-0007 (auto).md" {
		t.Errorf("nota de carpeta: %q", got)
	}
	if got := render.RutaRecibo("P", recibo); got != "P/Recibos/2026/2026-03 MAPFRE-0960123456 R00123.md" {
		t.Errorf("recibo: %q", got)
	}
	if got := render.CarpetaSiniestro("C", siniestro); got != "C/Siniestros/2026-0042 MAPFRE-0960123456" {
		t.Errorf("siniestro: %q", got)
	}
	if got := render.RutaInforme(informe); got != "_EIAC/Informes/2026-12-06 recibos.xml (abababab).md" {
		t.Errorf("informe: %q", got)
	}

	// Un nombre largo cabe, con .md, en MaxSegmento.
	largo := maria
	largo.Nombre = strings.Repeat("Nombre ", 40)
	n := render.NombreCliente(largo)
	if l := len([]rune(n + ".md")); l > render.MaxSegmento {
		t.Errorf("nombre de %d caracteres con la extensión", l)
	}
}

func TestEstaticos(t *testing.T) {
	fijos, err := render.Estaticos()
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, f := range fijos {
		paths = append(paths, f.Path)
	}
	for _, want := range []string{"Inicio.md", "Paneles/Vencimientos.base", "Paneles/Compañías.base", ".obsidian/core-plugins.json"} {
		if !slices.Contains(paths, want) {
			t.Errorf("falta %s en %v", want, paths)
		}
	}
}
