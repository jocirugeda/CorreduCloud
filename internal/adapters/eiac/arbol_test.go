package eiac_test

import (
	"bytes"
	"encoding/xml"
	"os"
	"path/filepath"
	"reflect"
	"strings"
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
// árbol de cada objeto tiene todos sus elementos y valores, en el orden del
// documento.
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
					t.Errorf("%s, objeto %d: el árbol no coincide con el documento:\n%v\n%v", filepath.Base(f), objetos+1, got, nombres)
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

// nombresElementos devuelve, en orden, los elementos del n-ésimo objeto
// (desde 0) de <Objetos>, leídos aparte con el decodificador: el nombre de
// cada bloque y "nombre=valor" de cada campo, con el valor sin los espacios
// de los extremos.
func nombresElementos(t *testing.T, src []byte, n int) []string {
	t.Helper()
	dec := eiac.NewDecoder(bytes.NewReader(src))
	type abierto struct {
		pos   int
		hijos bool
		texto strings.Builder
	}
	var nombres []string
	var pila []*abierto
	objeto, prof := -1, 0
	for {
		tok, err := dec.Token()
		if err != nil {
			return nombres
		}
		dentro := objeto == n && prof >= 3
		switch e := tok.(type) {
		case xml.StartElement:
			prof++
			if prof == 3 {
				objeto++
			}
			if prof >= 3 && objeto == n {
				if len(pila) > 0 {
					pila[len(pila)-1].hijos = true
				}
				nombres = append(nombres, e.Name.Local)
				pila = append(pila, &abierto{pos: len(nombres) - 1})
			}
		case xml.CharData:
			if dentro && len(pila) > 0 {
				pila[len(pila)-1].texto.Write(e)
			}
		case xml.EndElement:
			if dentro && len(pila) > 0 {
				a := pila[len(pila)-1]
				pila = pila[:len(pila)-1]
				if !a.hijos {
					nombres[a.pos] += "=" + strings.TrimSpace(a.texto.String())
				}
			}
			prof--
		}
	}
}

func recorrer(n domain.NodoEIAC, acc []string) []string {
	if n.EsHoja() {
		return append(acc, n.Nombre+"="+n.Valor)
	}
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
