package eiac

import (
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/charmap"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

func documento(cabecera string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!-- comentario -->
<ProcesosEIAC xmlns="http://www.tirea.es/EIAC/ProcesosEIAC">
	<Cabecera>` + cabecera + `</Cabecera>
	<Objetos/>
</ProcesosEIAC>`
}

func cabecera(version, procesos string) string {
	return `<FechaCreacion>2026-11-02T00:00:00</FechaCreacion>
		<Emisor><CodigoInterno>EA01</CodigoInterno><CodigoDGS>C0058</CodigoDGS></Emisor>
		<Receptor><CodigoInterno>ME01</CodigoInterno><CodigoDGS>J9999</CodigoDGS></Receptor>
		<DatosProcesos>` + procesos + `</DatosProcesos>
		<Version>` + version + `</Version>`
}

func detalle(clases ...string) string {
	var b strings.Builder
	b.WriteString(`<DetalleProcesos>`)
	for _, clase := range clases {
		b.WriteString(`<DetalleProceso><` + clase + `>NP</` + clase + `><Transaccion>OR</Transaccion><Periodo>TR</Periodo></DetalleProceso>`)
	}
	b.WriteString(`</DetalleProcesos>`)
	return b.String()
}

func TestDetectHeader(t *testing.T) {
	tests := []struct {
		name      string
		version   string
		procesos  string
		wantVer   string
		wantTipo  string
		wantCodig string
	}{
		{name: "V06 pólizas", version: "6.0", procesos: detalle("ClasePoliza"), wantVer: ports.EIACVersionV06, wantTipo: ports.EIACMensajePoliza},
		{name: "V07.1 recibos", version: "7.1", procesos: detalle("ClaseRecibo"), wantVer: ports.EIACVersionV071, wantTipo: ports.EIACMensajeRecibo},
		{name: "siniestros", version: "6.0", procesos: detalle("ClaseSiniestro"), wantVer: ports.EIACVersionV06, wantTipo: ports.EIACMensajeSiniestro},
		{name: "liquidaciones", version: "6.0", procesos: detalle("ClaseLiquidacion"), wantVer: ports.EIACVersionV06, wantTipo: ports.EIACMensajeLiquidacion},
		{name: "código 131", version: "6.0", procesos: "<CodigoProceso>131</CodigoProceso>", wantVer: ports.EIACVersionV06, wantTipo: ports.EIACMensajePoliza, wantCodig: "131"},
		{name: "código 261", version: "6.0", procesos: "<CodigoProceso>261</CodigoProceso>", wantVer: ports.EIACVersionV06, wantTipo: ports.EIACMensajeRecibo, wantCodig: "261"},
		{name: "código 722", version: "6.0", procesos: "<CodigoProceso>722</CodigoProceso>", wantVer: ports.EIACVersionV06, wantTipo: ports.EIACMensajeRecibo, wantCodig: "722"},
		{name: "código 311", version: "6.0", procesos: "<CodigoProceso>311</CodigoProceso>", wantVer: ports.EIACVersionV06, wantTipo: ports.EIACMensajeSiniestro, wantCodig: "311"},
		{name: "código 861", version: "6.0", procesos: "<CodigoProceso>861</CodigoProceso>", wantVer: ports.EIACVersionV06, wantTipo: ports.EIACMensajeSiniestro, wantCodig: "861"},
		{name: "V07.1 mensajes", version: "7.1", procesos: detalle("ClaseMensaje"), wantVer: ports.EIACVersionV071, wantTipo: ports.EIACMensajeMensaje},
		{name: "código 601", version: "7.1", procesos: "<CodigoProceso>601</CodigoProceso>", wantVer: ports.EIACVersionV071, wantTipo: ports.EIACMensajeMensaje, wantCodig: "601"},
		{name: "código 500", version: "6.0", procesos: "<CodigoProceso>500</CodigoProceso>", wantVer: ports.EIACVersionV06, wantTipo: ports.EIACMensajeLiquidacion, wantCodig: "500"},
		{name: "código desconocido", version: "6.0", procesos: "<CodigoProceso>999</CodigoProceso>", wantVer: ports.EIACVersionV06, wantCodig: "999"},
		{name: "sin proceso", version: "6.0", wantVer: ports.EIACVersionV06},
		{name: "varios detalles del mismo tipo", version: "6.0", procesos: detalle("ClasePoliza", "ClasePoliza"), wantVer: ports.EIACVersionV06, wantTipo: ports.EIACMensajePoliza},
		{name: "mixto", version: "6.0", procesos: detalle("ClasePoliza", "ClaseRecibo"), wantVer: ports.EIACVersionV06, wantTipo: ports.EIACMensajeMixto},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, err := DetectHeader(strings.NewReader(documento(cabecera(tt.version, tt.procesos))))
			if err != nil {
				t.Fatalf("DetectHeader: %v", err)
			}

			want := ports.EIACHeader{
				Version:       tt.wantVer,
				TipoMensaje:   tt.wantTipo,
				CodigoProceso: tt.wantCodig,
				EmisorDGS:     "C0058",
				ReceptorDGS:   "J9999",
				FechaCreacion: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC),
			}
			if h != want {
				t.Errorf("DetectHeader = %+v, se esperaba %+v", h, want)
			}
		})
	}
}

func TestDetectHeaderErrores(t *testing.T) {
	tests := []struct {
		name    string
		doc     string
		wantErr error
	}{
		{name: "vacío", doc: "", wantErr: ErrNoEIAC},
		{name: "otra raíz", doc: `<Otro xmlns="http://www.tirea.es/EIAC/ProcesosEIAC"/>`, wantErr: ErrNoEIAC},
		{name: "sin namespace", doc: `<ProcesosEIAC><Cabecera/></ProcesosEIAC>`, wantErr: ErrNoEIAC},
		{name: "raíz vacía", doc: `<ProcesosEIAC xmlns="http://www.tirea.es/EIAC/ProcesosEIAC"></ProcesosEIAC>`, wantErr: ErrNoEIAC},
		{name: "sin cabecera", doc: `<ProcesosEIAC xmlns="http://www.tirea.es/EIAC/ProcesosEIAC"><Objetos/></ProcesosEIAC>`, wantErr: ErrNoEIAC},
		{name: "versión 5.0", doc: documento(cabecera("5.0", detalle("ClasePoliza"))), wantErr: ErrVersionNoSoportada},
		{name: "fecha inválida", doc: documento(strings.Replace(cabecera("6.0", ""), "2026-11-02T00:00:00", "ayer", 1)), wantErr: ErrFechaInvalida},
		{name: "XML mal formado", doc: `<ProcesosEIAC xmlns="http://www.tirea.es/EIAC/ProcesosEIAC"><Cabecera><Version>6.0</Cabecera>`},
		{name: "truncado", doc: `<ProcesosEIAC xmlns="http://www.tirea.es/EIAC/ProcesosEIAC">`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := DetectHeader(strings.NewReader(tt.doc))
			if err == nil {
				t.Fatal("se esperaba error")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("error = %v, se esperaba %v", err, tt.wantErr)
			}
		})
	}
}

func TestDetectHeaderLatin1(t *testing.T) {
	doc := strings.Replace(documento(cabecera("6.0", detalle("ClasePoliza"))), "UTF-8", "ISO-8859-1", 1)
	doc = strings.Replace(doc, "comentario", "compañía", 1)

	latin1, err := charmap.ISO8859_1.NewEncoder().String(doc)
	if err != nil {
		t.Fatalf("codificar ISO-8859-1: %v", err)
	}
	if _, err := DetectHeader(strings.NewReader(latin1)); err != nil {
		t.Fatalf("DetectHeader ISO-8859-1: %v", err)
	}

	for _, label := range []string{"windows-1252", "latin1"} {
		d := strings.Replace(doc, "ISO-8859-1", label, 1)
		if _, err := DetectHeader(strings.NewReader(d)); err != nil {
			t.Errorf("DetectHeader %s: %v", label, err)
		}
	}

	ebcdic := strings.Replace(doc, "ISO-8859-1", "EBCDIC", 1)
	if _, err := DetectHeader(strings.NewReader(ebcdic)); err == nil {
		t.Error("codificación no soportada: se esperaba error")
	}
}

func TestParseFecha(t *testing.T) {
	want := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	for _, s := range []string{
		"2026-03-01T00:00:00", " 2026-03-01T10:30:00 ", "2026-03-01T00:00:00.000",
		"2026-03-01T00:00:00Z", "2026-03-01T00:00:00+01:00", "2026-03-01", "2026-03-01Z",
	} {
		got, err := ParseFecha(s)
		if err != nil || !got.Equal(want) {
			t.Errorf("ParseFecha(%q) = %v, %v; se esperaba %v", s, got, err, want)
		}
	}

	for _, s := range []string{"", "01/03/2026", "20260301", "2026-02-30T00:00:00"} {
		if _, err := ParseFecha(s); !errors.Is(err, ErrFechaInvalida) {
			t.Errorf("ParseFecha(%q) error = %v, se esperaba ErrFechaInvalida", s, err)
		}
	}
}

func TestXPath(t *testing.T) {
	got := RutaObjeto("Poliza", 2).Hijo("DatosRiesgos").Indice("Riesgo", 1).Hijo("RiesgoAutos", "Vehiculo")
	want := "/ProcesosEIAC/Objetos/Poliza[2]/DatosRiesgos/Riesgo[1]/RiesgoAutos/Vehiculo"
	if got.String() != want {
		t.Errorf("XPath = %q, se esperaba %q", got, want)
	}
}

func TestParseFechaHora(t *testing.T) {
	for in, want := range map[string]string{
		"2026-11-18T09:30:00":       "2026-11-18T09:30:00+01:00", // invierno
		"2026-07-01T09:30:00":       "2026-07-01T09:30:00+02:00", // verano
		"2026-11-18T09:30:00Z":      "2026-11-18T09:30:00Z",
		"2026-11-18T09:30:00+01:00": "2026-11-18T09:30:00+01:00",
	} {
		got, err := ParseFechaHora(in)
		if err != nil || got.Format(time.RFC3339) != want {
			t.Errorf("ParseFechaHora(%q) = %v, %v; want %s", in, got.Format(time.RFC3339), err, want)
		}
	}
	if _, err := ParseFechaHora("2026-11-18"); err == nil {
		t.Error("una fecha sin hora no es un xs:dateTime")
	}
}
