package v06

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac"
	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

var update = flag.Bool("update", false, "regenera los ficheros .golden.json")

const (
	testdataDir = "../../../../testdata/eiac/v06"
	xsdDir      = "../../../../xsd/v06"
)

func readAll(t *testing.T, r io.Reader) []ports.EIACRecord {
	t.Helper()

	var recs []ports.EIACRecord
	err := NewReader().Read(context.Background(), r, func(rec ports.EIACRecord) error {
		recs = append(recs, rec)
		return nil
	})
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return recs
}

func readFile(t *testing.T, path string) []ports.EIACRecord {
	t.Helper()

	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("abrir %s: %v", path, err)
	}
	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Errorf("cerrar %s: %v", path, err)
		}
	})
	return readAll(t, f)
}

// TestReadGolden compara el resultado de cada fichero sintético con su
// .golden.json. Para regenerarlos: go test ./internal/adapters/eiac/v06 -update
func TestReadGolden(t *testing.T) {
	for _, name := range []string{"polizas_autos", "polizas_hogar", "polizas_vida", "polizas_incidencias"} {
		t.Run(name, func(t *testing.T) {
			recs := readFile(t, filepath.Join(testdataDir, name+".xml"))

			got, err := json.MarshalIndent(recs, "", "  ")
			if err != nil {
				t.Fatalf("serializar resultado: %v", err)
			}
			got = append(got, '\n')

			golden := filepath.Join(testdataDir, name+".golden.json")
			if *update {
				if err := os.WriteFile(golden, got, 0o600); err != nil {
					t.Fatalf("escribir %s: %v", golden, err)
				}
			}

			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("leer %s (¿falta -update?): %v", golden, err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("el resultado no coincide con %s:\n%s", golden, got)
			}
		})
	}
}

func TestReadIncidencias(t *testing.T) {
	recs := readFile(t, filepath.Join(testdataDir, "polizas_incidencias.xml"))
	if len(recs) != 3 {
		t.Fatalf("se esperaban 3 registros, hay %d", len(recs))
	}

	// 1: NIF del tomador inválido → ERROR y registro descartado.
	r1 := recs[0]
	if r1.Poliza != nil || !r1.HasErrors() {
		t.Errorf("registro 1: se esperaba descartado con ERROR, se obtuvo %+v", r1)
	}
	wantInc(t, r1, ports.SeveridadError, codDocumentoInvalido,
		"/ProcesosEIAC/Objetos/Poliza[1]/Tomador/PersonaFisica/IdPersona")

	// 2: póliza válida con avisos por conductor inválido y asegurado sin identificar.
	r2 := recs[1]
	if r2.Poliza == nil || r2.HasErrors() {
		t.Fatalf("registro 2: se esperaba válido, se obtuvo %+v", r2)
	}
	wantInc(t, r2, ports.SeveridadAviso, codDocumentoInvalido,
		"/ProcesosEIAC/Objetos/Poliza[2]/DatosRiesgos/Riesgo[1]/RiesgoAutos/Conductores/Conductor[1]/DatosConductor/IdPersona")
	wantInc(t, r2, ports.SeveridadAviso, codSinIdentificar,
		"/ProcesosEIAC/Objetos/Poliza[2]/Asegurado/PersonaFisica/TipoIdentificacion")
	if n := len(r2.Poliza.Intervinientes); n != 1 {
		t.Errorf("registro 2: se esperaba solo el tomador, hay %d intervinientes", n)
	}

	// 3: póliza en propuesta → AVISO y se omite.
	r3 := recs[2]
	if r3.Poliza != nil || r3.HasErrors() {
		t.Errorf("registro 3: se esperaba omitido sin errores, se obtuvo %+v", r3)
	}
	wantInc(t, r3, ports.SeveridadAviso, codPolizaPropuesta, "/ProcesosEIAC/Objetos/Poliza[3]/SituacionPoliza")
}

func wantInc(t *testing.T, rec ports.EIACRecord, sev, codigo, xpath string) {
	t.Helper()
	for _, inc := range rec.Incidencias {
		if inc.Severidad == sev && inc.Codigo == codigo && inc.XPath == xpath {
			return
		}
	}
	t.Errorf("registro %d: falta la incidencia %s %s en %s; incidencias: %+v",
		rec.Indice, sev, codigo, xpath, rec.Incidencias)
}

func TestReadDatosOrigen(t *testing.T) {
	recs := readFile(t, filepath.Join(testdataDir, "polizas_autos.xml"))

	var origen struct {
		DatosPoliza struct {
			IdPoliza string `json:"idPoliza"`
		} `json:"datosPoliza"`
	}
	if err := json.Unmarshal(recs[0].Poliza.Movimiento.DatosOrigen, &origen); err != nil {
		t.Fatalf("datos de origen no son JSON válido: %v", err)
	}
	if origen.DatosPoliza.IdPoliza != "AUT-0001" {
		t.Errorf("datos de origen: idPoliza = %q", origen.DatosPoliza.IdPoliza)
	}
}

// envolver construye un fichero V06 de pólizas con los objetos indicados.
func envolver(objetos string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<ProcesosEIAC xmlns="http://www.tirea.es/EIAC/ProcesosEIAC">
	<Cabecera>
		<FechaCreacion>2026-11-02T00:00:00</FechaCreacion>
		<Emisor><CodigoInterno>EA01</CodigoInterno><CodigoDGS>C0058</CodigoDGS></Emisor>
		<Receptor><CodigoInterno>ME01</CodigoInterno><CodigoDGS>J9999</CodigoDGS></Receptor>
		<DatosProcesos><DetalleProcesos><DetalleProceso><ClasePoliza>CA</ClasePoliza><Transaccion>OR</Transaccion><Periodo>TR</Periodo></DetalleProceso></DetalleProcesos></DatosProcesos>
		<Version>6.0</Version>
	</Cabecera>
	<Objetos>` + objetos + `</Objetos>
</ProcesosEIAC>`
}

const polizaMinima = `<Poliza>
	<DatosPoliza><IdPoliza>MIN-1</IdPoliza><CodigoEntidad><CodigoDGS>C0058</CodigoDGS></CodigoEntidad><DatosRamo><RamoDGS>241</RamoDGS><DescripcionRamo>Autos</DescripcionRamo></DatosRamo></DatosPoliza>
	<SituacionPoliza>EV</SituacionPoliza><ClasePoliza>CA</ClasePoliza>
	<Fechas><FechaSituacion>2026-01-01T00:00:00</FechaSituacion><FechaEfectoActual>2026-01-01T00:00:00</FechaEfectoActual><FechaVencimiento>2027-01-01T00:00:00</FechaVencimiento></Fechas>
	<FraccionPago>AN</FraccionPago>
	<Tomador><PersonaFisica><TipoIdentificacion>NI</TipoIdentificacion><IdPersona>12345678Z</IdPersona><Nombre>A</Nombre><Apellido1>B</Apellido1></PersonaFisica></Tomador>
</Poliza>`

func TestReadObjetoNoSoportado(t *testing.T) {
	recs := readAll(t, strings.NewReader(envolver(
		`<Recibo><Algo>1</Algo></Recibo>`+polizaMinima+`<Recibo/>`+polizaMinima)))

	if len(recs) != 4 {
		t.Fatalf("se esperaban 4 registros, hay %d", len(recs))
	}
	wantInc(t, recs[0], ports.SeveridadAviso, codObjetoNoSoportado, "/ProcesosEIAC/Objetos/Recibo[1]")
	wantInc(t, recs[2], ports.SeveridadAviso, codObjetoNoSoportado, "/ProcesosEIAC/Objetos/Recibo[2]")

	if recs[3].XPath != "/ProcesosEIAC/Objetos/Poliza[2]" || recs[3].Indice != 4 || recs[3].Poliza == nil {
		t.Errorf("registro 4 = %+v, se esperaba Poliza[2] en la posición 4", recs[3])
	}
}

func TestReadErrores(t *testing.T) {
	ctx := context.Background()
	noop := func(ports.EIACRecord) error { return nil }
	errEmit := errors.New("fallo al persistir")

	cancelado, cancel := context.WithCancel(ctx)
	cancel()

	tests := []struct {
		name    string
		ctx     context.Context
		doc     string
		emit    func(ports.EIACRecord) error
		wantErr error
	}{
		{name: "no es EIAC", doc: "<html/>", wantErr: eiac.ErrNoEIAC},
		{name: "versión 7.1", doc: strings.Replace(envolver(""), "<Version>6.0", "<Version>7.1", 1), wantErr: ErrNoSoportado},
		{name: "mensaje de recibos", doc: strings.ReplaceAll(envolver(""), "ClasePoliza", "ClaseRecibo"), wantErr: ErrNoSoportado},
		{name: "sin Objetos", doc: strings.Replace(envolver(""), "<Objetos></Objetos>", "<Otros/>", 1), wantErr: eiac.ErrNoEIAC},
		{name: "fin tras cabecera", doc: strings.Replace(envolver(""), "<Objetos></Objetos>", "", 1), wantErr: eiac.ErrNoEIAC},
		{name: "truncado en Objetos", doc: strings.Split(envolver(polizaMinima), "</Objetos>")[0]},
		{name: "póliza mal formada", doc: envolver(`<Poliza><DatosPoliza></Poliza>`)},
		{name: "objeto no soportado mal formado", doc: envolver(`<Recibo><A></Recibo>`)},
		{name: "basura al final", doc: envolver("") + "<extra>"},
		{name: "error de emit", doc: envolver(polizaMinima), emit: func(ports.EIACRecord) error { return errEmit }, wantErr: errEmit},
		{name: "contexto cancelado", ctx: cancelado, doc: envolver(polizaMinima), wantErr: context.Canceled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, emit := tt.ctx, tt.emit
			if c == nil {
				c = ctx
			}
			if emit == nil {
				emit = noop
			}

			err := NewReader().Read(c, strings.NewReader(tt.doc), emit)
			if err == nil {
				t.Fatal("se esperaba error")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("error = %v, se esperaba %v", err, tt.wantErr)
			}
		})
	}
}

func TestReaderSupports(t *testing.T) {
	rd := NewReader()
	if rd.Version() != ports.EIACVersionV06 {
		t.Errorf("Version() = %q", rd.Version())
	}

	tests := []struct {
		h    ports.EIACHeader
		want bool
	}{
		{ports.EIACHeader{Version: ports.EIACVersionV06, TipoMensaje: ports.EIACMensajePoliza}, true},
		{ports.EIACHeader{Version: ports.EIACVersionV071, TipoMensaje: ports.EIACMensajePoliza}, false},
		{ports.EIACHeader{Version: ports.EIACVersionV06, TipoMensaje: ports.EIACMensajeRecibo}, false},
		{ports.EIACHeader{Version: ports.EIACVersionV06}, false},
	}
	for _, tt := range tests {
		if got := rd.Supports(tt.h); got != tt.want {
			t.Errorf("Supports(%+v) = %v, se esperaba %v", tt.h, got, tt.want)
		}
	}
}

// TestEjemplosOficiales procesa los ejemplos de CIMA si están en xsd/v06
// (no se redistribuyen). Sus documentos son ficticios y no pasan la
// validación del dígito de control, así que deben producir un ERROR.
func TestEjemplosOficiales(t *testing.T) {
	for _, name := range []string{"EIAC_Ejemplo_polizas_V06.xml", "EIAC_Ejemplo_pol-colectiva_V06.xml"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(xsdDir, name)
			if _, err := os.Stat(path); err != nil {
				t.Skipf("ejemplo oficial no disponible: %v", err)
			}

			recs := readFile(t, path)
			if len(recs) == 0 {
				t.Fatal("el ejemplo no produjo registros")
			}
			for _, rec := range recs {
				if !rec.HasErrors() {
					t.Errorf("registro %s: se esperaba ERROR por documento ficticio, incidencias %+v", rec.XPath, rec.Incidencias)
				}
			}
		})
	}
}

// TestMapperCasos cubre las ramas del mapper que no aparecen en los ficheros.
func TestMapperCasos(t *testing.T) {
	base := func() *xmlPoliza {
		return &xmlPoliza{
			DatosPoliza: xmlDatosPoliza{
				IdPoliza:      "P1",
				CodigoEntidad: xmlCodigoEntidad{CodigoDGS: "C0058"},
				DatosRamo:     xmlRamo{RamoDGS: "241", DescripcionRamo: "Autos", DescripcionModalidad: "Todo riesgo"},
			},
			SituacionPoliza: "EV",
			ClasePoliza:     "NP",
			Fechas: xmlFechas{
				FechaSituacion: "2026-01-01T00:00:00", FechaEfectoActual: "2026-01-01T00:00:00",
				FechaEfectoInicial: "2024-01-01T00:00:00", FechaVencimiento: "2027-01-01T00:00:00",
			},
			FraccionPago: "AN",
			Tomador: xmlPersona{Fisica: &xmlPersonaFisica{
				TipoIdentificacion: "NI", IdPersona: "12345678Z", Nombre: "A", Apellido1: "B",
			}},
		}
	}

	tests := []struct {
		name      string
		mutar     func(*xmlPoliza)
		valida    bool
		sev       string
		codigo    string
		comprobar func(*testing.T, *ports.EIACPoliza)
	}{
		{
			name: "producto desde la modalidad", valida: true,
			comprobar: func(t *testing.T, p *ports.EIACPoliza) {
				if p.Poliza.Producto != "Todo riesgo" {
					t.Errorf("producto = %q", p.Poliza.Producto)
				}
			},
		},
		{
			name: "certificado de colectiva", valida: true,
			mutar: func(x *xmlPoliza) { x.DatosPoliza.IdAplicacion = " CERT-07 " },
			comprobar: func(t *testing.T, p *ports.EIACPoliza) {
				if p.Poliza.Certificado != "CERT-07" {
					t.Errorf("certificado = %q", p.Poliza.Certificado)
				}
			},
		},
		{name: "situación desconocida", mutar: func(x *xmlPoliza) { x.SituacionPoliza = "ZZ" }, sev: ports.SeveridadError, codigo: codSituacionDesconoc},
		{name: "clase desconocida", mutar: func(x *xmlPoliza) { x.ClasePoliza = "ZZ" }, sev: ports.SeveridadError, codigo: codClaseDesconocida},
		{name: "efecto inválido", mutar: func(x *xmlPoliza) { x.Fechas.FechaEfectoActual = "x" }, sev: ports.SeveridadError, codigo: codFechaInvalida},
		{
			name: "efecto inicial y cartera", valida: true,
			comprobar: func(t *testing.T, p *ports.EIACPoliza) {
				if got := p.Poliza.FechaEfectoInicial.Format(time.DateOnly); got != "2024-01-01" {
					t.Errorf("efecto inicial = %s", got)
				}
				if p.Poliza.NuevaProduccion() {
					t.Error("una póliza de 2024 renovada en 2026 no es nueva producción")
				}
			},
		},
		{
			name: "sin efecto inicial", valida: true, sev: ports.SeveridadAviso, codigo: codEfectoInicial,
			mutar: func(x *xmlPoliza) { x.Fechas.FechaEfectoInicial = "" },
			comprobar: func(t *testing.T, p *ports.EIACPoliza) {
				if !p.Poliza.FechaEfectoInicial.Equal(p.Poliza.FechaEfecto) || !p.Poliza.NuevaProduccion() {
					t.Errorf("efecto inicial = %s, se esperaba el efecto actual", p.Poliza.FechaEfectoInicial)
				}
			},
		},
		{name: "efecto inicial inválido", mutar: func(x *xmlPoliza) { x.Fechas.FechaEfectoInicial = "x" }, valida: true, sev: ports.SeveridadAviso, codigo: codFechaInvalida},
		{name: "efecto inicial posterior", mutar: func(x *xmlPoliza) { x.Fechas.FechaEfectoInicial = "2026-06-01" }, valida: true, sev: ports.SeveridadAviso, codigo: codEfectoInicial},
		{
			name: "primer vencimiento ajustado", valida: true,
			mutar: func(x *xmlPoliza) {
				x.Fechas.FechaEfectoInicial = "2025-03-15T00:00:00"
				x.Fechas.FechaPrimerVencimiento = "2026-01-01T00:00:00"
			},
			comprobar: func(t *testing.T, p *ports.EIACPoliza) {
				if p.Poliza.FechaPrimerVencimiento == nil || p.Poliza.NuevaProduccion() {
					t.Errorf("primer vencimiento = %v, nueva producción = %v", p.Poliza.FechaPrimerVencimiento, p.Poliza.NuevaProduccion())
				}
			},
		},
		{name: "primer vencimiento incoherente", mutar: func(x *xmlPoliza) { x.Fechas.FechaPrimerVencimiento = "2023-01-01" }, valida: true, sev: ports.SeveridadAviso, codigo: codPrimerVencimiento},
		{name: "vencimiento anterior", mutar: func(x *xmlPoliza) { x.Fechas.FechaVencimiento = "2025-01-01" }, sev: ports.SeveridadError, codigo: codPolizaInvalida},
		{name: "sin número de póliza", mutar: func(x *xmlPoliza) { x.DatosPoliza.IdPoliza = " " }, sev: ports.SeveridadError, codigo: codPolizaInvalida},
		{name: "prima inválida", mutar: func(x *xmlPoliza) { x.Importes = &xmlImportes{PrimaTotal: "1,5"} }, valida: true, sev: ports.SeveridadAviso, codigo: codImporteInvalido},
		{name: "fracción desconocida", mutar: func(x *xmlPoliza) { x.FraccionPago = "ZZ" }, valida: true, sev: ports.SeveridadAviso, codigo: codFraccionDesconocida},
		{
			name: "fracción EX es irregular", valida: true,
			mutar: func(x *xmlPoliza) { x.FraccionPago = "EX" },
			comprobar: func(t *testing.T, p *ports.EIACPoliza) {
				if p.Poliza.FormaPago != domain.PagoIrregular {
					t.Errorf("forma de pago = %q, se esperaba IRREGULAR", p.Poliza.FormaPago)
				}
			},
		},
		{
			name: "PR anterior al efecto es propuesta", sev: ports.SeveridadAviso, codigo: codPolizaPropuesta,
			mutar: func(x *xmlPoliza) { x.SituacionPoliza, x.Fechas.FechaSituacion = "PR", "2025-12-15" },
		},
		{
			name: "PR sin fecha de situación es propuesta", sev: ports.SeveridadAviso, codigo: codPolizaPropuesta,
			mutar: func(x *xmlPoliza) { x.SituacionPoliza, x.Fechas.FechaSituacion = "PR", "" },
		},
		{
			name: "PR en o tras el efecto es prorrogada", valida: true, sev: ports.SeveridadAviso, codigo: codPolizaProrrogada,
			mutar: func(x *xmlPoliza) { x.SituacionPoliza, x.Fechas.FechaSituacion = "PR", "2026-01-01T00:00:00" },
			comprobar: func(t *testing.T, p *ports.EIACPoliza) {
				if p.Poliza.Estado != domain.PolizaVigente {
					t.Errorf("estado = %q, se esperaba VIGENTE", p.Poliza.Estado)
				}
			},
		},
		{name: "tomador vacío", mutar: func(x *xmlPoliza) { x.Tomador = xmlPersona{} }, sev: ports.SeveridadError, codigo: codPersonaVacia},
		{name: "tomador sin identificar", mutar: func(x *xmlPoliza) { x.Tomador.Fisica.TipoIdentificacion = "NO" }, sev: ports.SeveridadError, codigo: codSinIdentificar},
		{name: "tipo de identificación desconocido", mutar: func(x *xmlPoliza) { x.Tomador.Fisica.TipoIdentificacion = "ZZ" }, sev: ports.SeveridadError, codigo: codTipoIdentificacion},
		{name: "tomador con otro documento", mutar: func(x *xmlPoliza) { x.Tomador.Fisica.TipoIdentificacion, x.Tomador.Fisica.IdPersona = "OT", "#" }, sev: ports.SeveridadError, codigo: codDocumentoInvalido},
		{
			name: "fecha de nacimiento inválida", valida: true, sev: ports.SeveridadAviso, codigo: codFechaInvalida,
			mutar: func(x *xmlPoliza) { x.Tomador.Fisica.FechaNacimiento = "nunca" },
			comprobar: func(t *testing.T, p *ports.EIACPoliza) {
				if p.Intervinientes[0].Cliente.FechaNacimiento != nil {
					t.Error("la fecha de nacimiento inválida debería quedar vacía")
				}
			},
		},
		{
			name: "asegurado de salud y accidentes", valida: true,
			mutar: func(x *xmlPoliza) {
				p := &xmlPersonaFisica{TipoIdentificacion: "NI", IdPersona: "00000000T", Nombre: "C", Apellido1: "D"}
				x.Riesgos = []xmlRiesgo{{AseguradoSalud: p}, {AseguradoAccid: p}}
			},
			comprobar: func(t *testing.T, p *ports.EIACPoliza) {
				if len(p.Intervinientes) != 2 || p.Intervinientes[1].Rol != domain.RolAsegurado {
					t.Errorf("intervinientes = %+v, se esperaba tomador y un único asegurado", p.Intervinientes)
				}
			},
		},
		{
			name: "anulación sin datos de anulación", valida: true,
			mutar: func(x *xmlPoliza) {
				x.ClasePoliza, x.SituacionPoliza = "AN", "AN"
				x.Fechas.FechaSituacion = "2026-06-30"
			},
			comprobar: func(t *testing.T, p *ports.EIACPoliza) {
				if got := p.Movimiento.Fecha.Format("2006-01-02"); got != "2026-06-30" {
					t.Errorf("fecha del movimiento = %s, se esperaba la de situación", got)
				}
			},
		},
		{
			name: "anulación sin fechas utilizables", valida: true,
			mutar: func(x *xmlPoliza) {
				x.ClasePoliza, x.SituacionPoliza = "AN", "AN"
				x.DatosAnulacion = &xmlAnulacion{}
				x.Fechas.FechaSituacion = ""
			},
			comprobar: func(t *testing.T, p *ports.EIACPoliza) {
				if !p.Movimiento.Fecha.Equal(p.Poliza.FechaEfecto) {
					t.Errorf("fecha del movimiento = %v, se esperaba la de efecto", p.Movimiento.Fecha)
				}
			},
		},
		{
			name: "contactos de persona jurídica sin vía", valida: true,
			mutar: func(x *xmlPoliza) {
				x.Tomador = xmlPersona{Juridica: &xmlPersonaJuridica{
					TipoIdentificacion: "CI", IdPersona: "B12345674", RazonSocial: "Empresa",
					Domicilio: &xmlDomicilio{CodigoPostal: "28001", Poblacion: "Madrid"},
					Contacto: &xmlContacto{
						Telefonos: []xmlTelefono{{Numero: "910000000"}, {Numero: "910000000"}, {Numero: " "}},
						Emails:    []xmlEmail{{Direccion: "INFO@EMPRESA.ES"}},
					},
				}}
			},
			comprobar: func(t *testing.T, p *ports.EIACPoliza) {
				// Son contactos del tomador: el primero de cada tipo es el principal.
				want := []domain.Contacto{
					{Tipo: domain.ContactoDireccion, Valor: "28001 Madrid", Principal: true},
					{Tipo: domain.ContactoTelefono, Valor: "910000000", Principal: true},
					{Tipo: domain.ContactoEmail, Valor: "info@empresa.es", Principal: true},
				}
				got := p.Intervinientes[0].Cliente.Contactos
				if len(got) != len(want) {
					t.Fatalf("contactos = %+v, se esperaba %+v", got, want)
				}
				for i := range want {
					if got[i] != want[i] {
						t.Errorf("contacto %d = %+v, se esperaba %+v", i, got[i], want[i])
					}
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			x := base()
			if tt.mutar != nil {
				tt.mutar(x)
			}

			p, incs, err := mapPoliza(x, eiac.RutaObjeto("Poliza", 1))
			if err != nil {
				t.Fatalf("mapPoliza: %v", err)
			}
			if tt.valida != (p != nil) {
				t.Fatalf("póliza válida = %v, se esperaba %v; incidencias %+v", p != nil, tt.valida, incs)
			}
			if tt.codigo != "" {
				wantInc(t, ports.EIACRecord{Incidencias: incs}, tt.sev, tt.codigo, findXPath(incs, tt.codigo))
			} else if len(incs) > 0 {
				t.Errorf("incidencias inesperadas: %+v", incs)
			}
			if tt.comprobar != nil && p != nil {
				tt.comprobar(t, p)
			}
		})
	}
}

func findXPath(incs []ports.EIACRecordError, codigo string) string {
	for _, inc := range incs {
		if inc.Codigo == codigo {
			return inc.XPath
		}
	}
	return "(no encontrada)"
}

// repetidor genera n copias de un fragmento sin reservarlas en memoria.
type repetidor struct {
	chunk []byte
	n     int
	pos   int
}

func (r *repetidor) Read(p []byte) (int, error) {
	if r.n == 0 {
		return 0, io.EOF
	}
	c := copy(p, r.chunk[r.pos:])
	r.pos += c
	if r.pos == len(r.chunk) {
		r.pos, r.n = 0, r.n-1
	}
	return c, nil
}

// TestReadMemoria50MB comprueba que un fichero de 50 MB se procesa con menos
// de 100 MB de memoria: el lector decodifica las pólizas de una en una.
func TestReadMemoria50MB(t *testing.T) {
	if testing.Short() {
		t.Skip("test de memoria omitido con -short")
	}

	src, err := os.ReadFile(filepath.Join(testdataDir, "polizas_autos.xml"))
	if err != nil {
		t.Fatalf("leer plantilla: %v", err)
	}
	ini := bytes.Index(src, []byte("<Poliza>"))
	fin := bytes.LastIndex(src, []byte("</Objetos>"))
	poliza := src[ini:fin]

	const objetivo = 50 << 20
	copias := objetivo/len(poliza) + 1
	r := io.MultiReader(bytes.NewReader(src[:ini]), &repetidor{chunk: poliza, n: copias}, bytes.NewReader(src[fin:]))

	runtime.GC()
	var (
		ms       runtime.MemStats
		maxHeap  uint64
		registro int
	)
	err = NewReader().Read(context.Background(), r, func(ports.EIACRecord) error {
		registro++
		if registro%2000 == 0 {
			runtime.ReadMemStats(&ms)
			maxHeap = max(maxHeap, ms.HeapInuse)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Read: %v", err)
	}

	runtime.ReadMemStats(&ms)
	maxHeap = max(maxHeap, ms.HeapInuse)
	t.Logf("%d registros (%d MB), pico de heap en uso %.1f MB",
		registro, copias*len(poliza)>>20, float64(maxHeap)/(1<<20))

	if registro != copias*2 { // la plantilla tiene 2 pólizas
		t.Errorf("registros = %d, se esperaban %d", registro, copias*2)
	}
	if maxHeap >= 100<<20 {
		t.Errorf("pico de heap %d MB, se esperaba menos de 100 MB", maxHeap>>20)
	}
}

// FuzzEIACDecoder comprueba que ninguna entrada hace entrar en pánico al lector.
func FuzzEIACDecoder(f *testing.F) {
	for _, name := range []string{"polizas_autos", "polizas_hogar", "polizas_vida", "polizas_incidencias"} {
		b, err := os.ReadFile(filepath.Join(testdataDir, name+".xml"))
		if err != nil {
			f.Fatalf("leer semilla %s: %v", name, err)
		}
		f.Add(b)
	}
	f.Add([]byte(envolver(polizaMinima)))
	f.Add([]byte(envolver(`<Recibo/>`)))

	f.Fuzz(func(t *testing.T, data []byte) {
		err := NewReader().Read(context.Background(), bytes.NewReader(data), func(rec ports.EIACRecord) error {
			if rec.Poliza != nil && rec.HasErrors() {
				t.Fatalf("registro %s con póliza y errores", rec.XPath)
			}
			return nil
		})
		_ = err // los errores son esperables; solo se buscan pánicos
	})
}
