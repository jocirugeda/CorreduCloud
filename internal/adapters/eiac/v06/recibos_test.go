package v06

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

func leerRecibos(t *testing.T, contenido string) []ports.EIACRecord {
	t.Helper()
	var recs []ports.EIACRecord
	err := NewLectorRecibos().Read(context.Background(), strings.NewReader(contenido), func(r ports.EIACRecord) error {
		recs = append(recs, r)
		return nil
	})
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return recs
}

func ficheroRecibos(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(testdataDir, "recibos.xml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestRecibosGolden compara los registros de recibos.xml con su golden.
// Para regenerarlo: go test ./internal/adapters/eiac/v06 -update
func TestRecibosGolden(t *testing.T) {
	got, err := json.MarshalIndent(leerRecibos(t, ficheroRecibos(t)), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join(testdataDir, "recibos.golden.json")
	if *update {
		if err := os.WriteFile(golden, append(got, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("leer %s (¿falta -update?): %v", golden, err)
	}
	if strings.TrimSpace(string(got)) != strings.TrimSpace(string(want)) {
		t.Errorf("el resultado no coincide con %s:\n%s", golden, got)
	}
}

func TestRecibos(t *testing.T) {
	recs := leerRecibos(t, ficheroRecibos(t))
	if len(recs) != 7 {
		t.Fatalf("registros = %d, want 7", len(recs))
	}
	porNumero := map[string]*domain.Recibo{}
	for _, r := range recs {
		if r.HasErrors() || r.Recibo == nil {
			t.Fatalf("registro %s: %+v", r.XPath, r.Incidencias)
		}
		porNumero[r.Recibo.NumeroRecibo] = r.Recibo
	}

	cobrado := porNumero["R-0001"]
	if cobrado.Estado != domain.ReciboCobrado || cobrado.Tipo != domain.ReciboNuevaProduccion ||
		cobrado.CompaniaDGS != "C0058" || cobrado.NumeroPoliza != "AUT-0001" ||
		cobrado.PrimaTotal != 41250 || *cobrado.PrimaNeta != 37500 || *cobrado.Impuestos != 3750 || *cobrado.Comision != 4125 {
		t.Errorf("R-0001 = %+v", cobrado)
	}

	// LI: cobrado para el cliente y liquidado con la compañía en FechaSituacion.
	liq := porNumero["R-0002"]
	if liq.Estado != domain.ReciboCobrado || !liq.Liquidado || liq.FechaLiquidacion == nil ||
		liq.FechaLiquidacion.Format("2006-01-02") != "2026-04-30" || liq.Retenido {
		t.Errorf("R-0002 (LI) = %+v", liq)
	}

	// RE: pendiente y retenido.
	if ret := porNumero["R-0003"]; ret.Estado != domain.ReciboPendiente || !ret.Retenido || ret.Liquidado {
		t.Errorf("R-0003 (RE) = %+v", ret)
	}

	if dev := porNumero["R-0004"]; dev.Estado != domain.ReciboDevuelto || dev.Tipo != domain.ReciboMovimientos ||
		dev.PrimaNeta != nil || dev.Impuestos != nil {
		t.Errorf("R-0004 (DE, sin prima neta) = %+v", dev)
	}
	if ext := porNumero["R-0005"]; ext.Tipo != domain.ReciboExtorno || ext.PrimaTotal != -6000 {
		t.Errorf("R-0005 (extorno) = %+v", ext)
	}
	if an := porNumero["R-0006"]; an.Estado != domain.ReciboAnulado || an.Tipo != domain.ReciboAportacionExtraordinaria {
		t.Errorf("R-0006 = %+v", an)
	}
}

func TestReciboErrores(t *testing.T) {
	contenido := strings.NewReplacer(
		"<SituacionRecibo>CO</SituacionRecibo>", "<SituacionRecibo>XX</SituacionRecibo>",
		"<ClaseRecibo>CA</ClaseRecibo>\n\t\t\t\t<Fechas>\n\t\t\t\t\t<FechaSituacion>2026-04-30", "<ClaseRecibo>ZZ</ClaseRecibo>\n\t\t\t\t<Fechas>\n\t\t\t\t\t<FechaSituacion>2026-04-30",
		"<PrimaTotal>50.00</PrimaTotal>", "<PrimaTotal>cincuenta</PrimaTotal>",
		"<PrimaTotal>200.00</PrimaTotal>", "<PrimaTotal>-200.00</PrimaTotal>",
	).Replace(ficheroRecibos(t))

	codigos := map[string]string{}
	for _, r := range leerRecibos(t, contenido) {
		if !r.HasErrors() {
			continue
		}
		if r.Recibo != nil {
			t.Errorf("%s: un registro con ERROR no lleva recibo", r.XPath)
		}
		codigos[r.XPath] = r.Incidencias[0].Codigo
	}
	want := map[string]string{
		"/ProcesosEIAC/Objetos/Recibo[1]": codSituacionReciboDesconoc,
		"/ProcesosEIAC/Objetos/Recibo[2]": codClaseReciboDesconocida,
		"/ProcesosEIAC/Objetos/Recibo[4]": codImporteInvalido,
		"/ProcesosEIAC/Objetos/Recibo[6]": codReciboInvalido, // negativo sin ser extorno
	}
	for xpath, cod := range want {
		if codigos[xpath] != cod {
			t.Errorf("%s: %q, want %q", xpath, codigos[xpath], cod)
		}
	}
	if len(codigos) != len(want) {
		t.Errorf("registros con ERROR = %v", codigos)
	}
}

func TestLectorRecibosSupports(t *testing.T) {
	l := NewLectorRecibos()
	if !l.Supports(ports.EIACHeader{Version: ports.EIACVersionV06, TipoMensaje: ports.EIACMensajeRecibo}) {
		t.Error("debe soportar recibos V06")
	}
	if l.Supports(ports.EIACHeader{Version: ports.EIACVersionV071, TipoMensaje: ports.EIACMensajeRecibo}) ||
		l.Supports(ports.EIACHeader{Version: ports.EIACVersionV06, TipoMensaje: ports.EIACMensajePoliza}) {
		t.Error("solo recibos V06")
	}

	f, err := os.Open(filepath.Join(testdataDir, "polizas_autos.xml"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // solo lectura
	err = l.Read(context.Background(), f, func(ports.EIACRecord) error { return nil })
	if !errors.Is(err, ErrRecibosNoSoportado) {
		t.Errorf("leer pólizas con el lector de recibos: %v", err)
	}
}

// TestReciboEjemploOficial lee el ejemplo de CIMA si está en xsd/v06.
func TestReciboEjemploOficial(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(xsdDir, "EIAC_Ejemplo_recibos_V06.xml"))
	if err != nil {
		t.Skipf("sin ejemplo oficial: %v", err)
	}
	recs := leerRecibos(t, string(b))
	if len(recs) == 0 {
		t.Fatal("sin registros")
	}
	for _, r := range recs {
		if r.HasErrors() || r.Recibo == nil {
			t.Errorf("%s: %+v", r.XPath, r.Incidencias)
		}
	}
	if r := recs[0].Recibo; r.NumeroRecibo != "0000000001" || r.Estado != domain.ReciboCobrado || r.Tipo != domain.ReciboMovimientos ||
		r.PrimaTotal != 100000 || *r.Impuestos != 10000 || *r.Comision != 1000 {
		t.Errorf("recibo 1 = %+v", r)
	}
}
