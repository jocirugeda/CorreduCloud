package eiac_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac"
	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac/v06"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// mixto construye un fichero MIXTO a partir del fichero de pólizas de autos,
// añadiendo un detalle de recibos y un <Recibo> del ejemplo oficial entre las
// dos pólizas.
func mixto(t *testing.T) (original, mezclado []byte) {
	t.Helper()
	original, err := os.ReadFile("../../../testdata/eiac/v06/polizas_autos.xml")
	if err != nil {
		t.Fatal(err)
	}
	recibos, err := os.ReadFile("../../../xsd/v06/EIAC_Ejemplo_recibos_V06.xml")
	if errors.Is(err, fs.ErrNotExist) {
		// Los ejemplos oficiales de CIMA no se redistribuyen (make fetch-xsd).
		t.Skip("falta el ejemplo oficial xsd/v06/EIAC_Ejemplo_recibos_V06.xml")
	}
	if err != nil {
		t.Fatal(err)
	}
	recibo := regexp.MustCompile(`(?s)<Recibo>.*?</Recibo>`).Find(recibos)
	if recibo == nil {
		t.Fatal("el ejemplo oficial no tiene <Recibo>")
	}

	s := string(original)
	s = strings.Replace(s, "</DetalleProceso></DetalleProcesos>",
		"</DetalleProceso><DetalleProceso><ClaseRecibo>MO</ClaseRecibo><Transaccion>OR</Transaccion><Periodo>TR</Periodo></DetalleProceso></DetalleProcesos>", 1)
	i := strings.Index(s, "</Poliza>") + len("</Poliza>")
	s = s[:i] + "\n\t\t" + string(recibo) + s[i:]
	return original, []byte(s)
}

func split(t *testing.T, src []byte) ([]string, map[string]*bytes.Buffer) {
	t.Helper()
	salidas := map[string]*bytes.Buffer{}
	tipos, err := eiac.SplitPorTipo(bytes.NewReader(src), func(tipo string) (io.Writer, error) {
		b := &bytes.Buffer{}
		salidas[tipo] = b
		return b, nil
	})
	if err != nil {
		t.Fatalf("SplitPorTipo: %v", err)
	}
	return tipos, salidas
}

func leerPolizas(t *testing.T, src []byte) string {
	t.Helper()
	var recs []ports.EIACRecord
	err := v06.NewReader().Read(context.Background(), bytes.NewReader(src), func(r ports.EIACRecord) error {
		recs = append(recs, r)
		return nil
	})
	if err != nil {
		t.Fatalf("leer pólizas: %v", err)
	}
	out, err := json.Marshal(recs)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestSplitPorTipo(t *testing.T) {
	original, mezclado := mixto(t)

	latin1, err := charmap.ISO8859_1.NewEncoder().Bytes(
		bytes.Replace(mezclado, []byte(`encoding="UTF-8"`), []byte(`encoding="ISO-8859-1"`), 1))
	if err != nil {
		t.Fatal(err)
	}

	for name, src := range map[string][]byte{"UTF-8": mezclado, "ISO-8859-1": latin1} {
		t.Run(name, func(t *testing.T) {
			h, err := eiac.DetectHeader(bytes.NewReader(src))
			if err != nil {
				t.Fatal(err)
			}
			if h.TipoMensaje != ports.EIACMensajeMixto {
				t.Fatalf("tipo del fichero de entrada = %q, se esperaba MIXTO", h.TipoMensaje)
			}

			tipos, salidas := split(t, src)
			if strings.Join(tipos, ",") != "POLIZA,RECIBO" {
				t.Fatalf("tipos = %v, se esperaba [POLIZA RECIBO]", tipos)
			}

			for tipo, want := range map[string]struct{ objeto, otro, clase string }{
				ports.EIACMensajePoliza: {"<Poliza>", "<Recibo>", "ClaseRecibo"},
				ports.EIACMensajeRecibo: {"<Recibo>", "<Poliza>", "ClasePoliza"},
			} {
				out := salidas[tipo].Bytes()
				h, err := eiac.DetectHeader(bytes.NewReader(out))
				if err != nil {
					t.Fatalf("cabecera de %s: %v\n%s", tipo, err, out)
				}
				if h.TipoMensaje != tipo || h.EmisorDGS != "C0058" {
					t.Errorf("cabecera de %s = %+v", tipo, h)
				}
				cab, _, _ := bytes.Cut(out, []byte("<Objetos>"))
				if bytes.Contains(cab, []byte(want.clase)) {
					t.Errorf("la cabecera de %s conserva detalles de otro tipo:\n%s", tipo, cab)
				}
				if !bytes.Contains(out, []byte(want.objeto)) || bytes.Contains(out, []byte(want.otro)) {
					t.Errorf("el fichero %s no contiene solo sus objetos:\n%s", tipo, out)
				}
			}

			// El fichero de pólizas resultante se lee igual que el original.
			if got, want := leerPolizas(t, salidas[ports.EIACMensajePoliza].Bytes()), leerPolizas(t, original); got != want {
				t.Errorf("las pólizas del fichero dividido difieren del original:\n%s\n%s", got, want)
			}
		})
	}
}

func TestSplitPorTipoSinDetalleEnCabecera(t *testing.T) {
	_, mezclado := mixto(t)
	// La cabecera solo declara pólizas: el fichero de recibos toma el
	// <DetalleProceso> de su primer objeto.
	sinDetalle := regexp.MustCompile(`<DetalleProceso><ClaseRecibo>.*?</DetalleProceso>`).ReplaceAll(mezclado, nil)

	_, salidas := split(t, sinDetalle)
	out := salidas[ports.EIACMensajeRecibo].Bytes()
	h, err := eiac.DetectHeader(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if h.TipoMensaje != ports.EIACMensajeRecibo {
		t.Errorf("tipo = %q, se esperaba RECIBO", h.TipoMensaje)
	}
	cab, _, _ := bytes.Cut(out, []byte("<Objetos>"))
	if n := bytes.Count(cab, []byte("<DetalleProceso>")); n != 1 {
		t.Errorf("la cabecera tiene %d detalles, se esperaba 1:\n%s", n, cab)
	}
}

func TestSplitPorTipoErrores(t *testing.T) {
	_, mezclado := mixto(t)
	nop := func(string) (io.Writer, error) { return io.Discard, nil }

	if _, err := eiac.SplitPorTipo(bytes.NewReader(mezclado[:len(mezclado)/2]), nop); err == nil {
		t.Error("un fichero truncado debería fallar")
	}
	desconocido := bytes.Replace(mezclado, []byte("<Recibo>"), []byte("<Otro>"), 1)
	desconocido = bytes.Replace(desconocido, []byte("</Recibo>"), []byte("</Otro>"), 1)
	if _, err := eiac.SplitPorTipo(bytes.NewReader(desconocido), nop); err == nil {
		t.Error("un objeto desconocido debería fallar")
	}
}
