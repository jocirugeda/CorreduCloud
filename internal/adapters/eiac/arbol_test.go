package eiac_test

import (
	"bytes"
	"encoding/xml"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac"
	"github.com/jocirugeda/CorreduCloud/internal/domain"
)

func TestDecodificarObjeto(t *testing.T) {
	const doc = `<Objetos xmlns="http://www.tirea.es/EIAC/ProcesosEIAC">
	<Poliza>
		<DatosPoliza><IdPoliza> P-1 </IdPoliza></DatosPoliza>
		<!-- comentario -->
		<Riesgo><Descripcion>uno</Descripcion></Riesgo>
		<Riesgo><Descripcion>dos &amp; tres</Descripcion><Vacio/></Riesgo>
	</Poliza>
	<Siguiente/>
</Objetos>`
	dec := xml.NewDecoder(bytes.NewReader([]byte(doc)))
	siguienteApertura(t, dec, "Objetos")
	start := siguienteApertura(t, dec, "Poliza")

	// El struct solo recoge una parte: el árbol debe tenerlo todo.
	var x struct {
		IdPoliza string `xml:"DatosPoliza>IdPoliza"`
	}
	arbol, err := eiac.DecodificarObjeto(dec, start, &x)
	if err != nil {
		t.Fatal(err)
	}
	if x.IdPoliza != " P-1 " {
		t.Errorf("IdPoliza decodificado = %q", x.IdPoliza)
	}

	hoja := func(n, v string) domain.NodoEIAC { return domain.NodoEIAC{Nombre: n, Valor: v} }
	want := &domain.NodoEIAC{Nombre: "Poliza", Hijos: []domain.NodoEIAC{
		{Nombre: "DatosPoliza", Hijos: []domain.NodoEIAC{hoja("IdPoliza", "P-1")}},
		{Nombre: "Riesgo", Hijos: []domain.NodoEIAC{hoja("Descripcion", "uno")}},
		{Nombre: "Riesgo", Hijos: []domain.NodoEIAC{hoja("Descripcion", "dos & tres"), hoja("Vacio", "")}},
	}}
	if !reflect.DeepEqual(arbol, want) {
		t.Errorf("árbol =\n%+v\nse esperaba\n%+v", arbol, want)
	}

	// El decodificador queda justo después del objeto.
	siguienteApertura(t, dec, "Siguiente")
}

// TestDecodificarObjetoCompleto comprueba con los ficheros de prueba que el
// árbol de cada objeto tiene todos sus elementos, en el orden del documento.
func TestDecodificarObjetoCompleto(t *testing.T) {
	ficheros, err := filepath.Glob("../../../testdata/eiac/v0*/*.xml")
	if err != nil || len(ficheros) == 0 {
		t.Fatalf("sin ficheros de prueba: %v", err)
	}
	for _, f := range ficheros {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		dec := eiac.NewDecoder(bytes.NewReader(src))
		objetos := 0
		for prof := 0; ; {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			switch t2 := tok.(type) {
			case xml.StartElement:
				prof++
				if prof != 3 { // /ProcesosEIAC/Objetos/<objeto>
					continue
				}
				nombres := nombresElementos(t, src, objetos)
				var nada struct{}
				arbol, err := eiac.DecodificarObjeto(dec, &t2, &nada)
				if err != nil {
					t.Fatalf("%s: %v", f, err)
				}
				prof--
				if got := recorrer(*arbol, nil); !reflect.DeepEqual(got, nombres) {
					t.Errorf("%s, objeto %d: el árbol tiene %d elementos, el documento %d", filepath.Base(f), objetos+1, len(got), len(nombres))
				}
				objetos++
			case xml.EndElement:
				prof--
			}
		}
		if objetos == 0 {
			t.Errorf("%s: ningún objeto", f)
		}
	}
}

// nombresElementos devuelve, en orden, los nombres de todos los elementos del
// n-ésimo objeto (desde 0) de <Objetos>, leídos aparte con el decodificador.
func nombresElementos(t *testing.T, src []byte, n int) []string {
	t.Helper()
	dec := eiac.NewDecoder(bytes.NewReader(src))
	var nombres []string
	objeto, prof := -1, 0
	for {
		tok, err := dec.Token()
		if err != nil {
			return nombres
		}
		switch e := tok.(type) {
		case xml.StartElement:
			prof++
			if prof == 3 {
				objeto++
			}
			if prof >= 3 && objeto == n {
				nombres = append(nombres, e.Name.Local)
			}
		case xml.EndElement:
			prof--
		}
	}
}

func recorrer(n domain.NodoEIAC, acc []string) []string {
	acc = append(acc, n.Nombre)
	for _, h := range n.Hijos {
		acc = recorrer(h, acc)
	}
	return acc
}

func siguienteApertura(t *testing.T, dec *xml.Decoder, nombre string) *xml.StartElement {
	t.Helper()
	for {
		tok, err := dec.Token()
		if err != nil {
			t.Fatalf("buscar <%s>: %v", nombre, err)
		}
		if s, ok := tok.(xml.StartElement); ok {
			if s.Name.Local != nombre {
				t.Fatalf("se esperaba <%s>, llega <%s>", nombre, s.Name.Local)
			}
			return &s
		}
	}
}
