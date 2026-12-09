package eiac

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
)

// MaxProfundidadObjeto limita el anidamiento de un objeto. El XSD de EIAC no
// pasa de unos 12 niveles y la ingesta valida antes de leer; el tope protege el
// árbol (y la publicación, que lo decodifica de JSON) de un fichero hostil.
const MaxProfundidadObjeto = 64

// DecodificarObjeto lee el objeto que abre start (una <Poliza>, un <Recibo>…)
// y lo devuelve dos veces: decodificado en v, como haría dec.DecodeElement, y
// como árbol completo de elementos, sin perder ningún bloque ni campo aunque
// v no lo recoja. El objeto se lee del documento una sola vez.
func DecodificarObjeto(dec *xml.Decoder, start *xml.StartElement, v any) (*domain.NodoEIAC, error) {
	toks := []xml.Token{start.Copy()}
	for prof := 1; prof > 0; {
		tok, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = io.ErrUnexpectedEOF
			}
			return nil, fmt.Errorf("leer <%s>: %w", start.Name.Local, err)
		}
		switch tok.(type) {
		case xml.StartElement:
			prof++
			if prof > MaxProfundidadObjeto {
				return nil, fmt.Errorf("<%s> anida más de %d niveles", start.Name.Local, MaxProfundidadObjeto)
			}
		case xml.EndElement:
			prof--
		}
		toks = append(toks, xml.CopyToken(tok))
	}

	if err := xml.NewTokenDecoder(&repeticion{toks: toks}).Decode(v); err != nil {
		return nil, err
	}
	return arbol(toks), nil
}

// repeticion devuelve otra vez los tokens ya leídos (xml.TokenReader).
type repeticion struct {
	toks []xml.Token
	i    int
}

func (r *repeticion) Token() (xml.Token, error) {
	if r.i >= len(r.toks) {
		return nil, io.EOF
	}
	r.i++
	return r.toks[r.i-1], nil
}

// arbol construye el árbol de un elemento a partir de sus tokens, que empiezan
// por su apertura y terminan en su cierre. Las hojas guardan su texto sin los
// espacios de los extremos; el espacio entre elementos, los comentarios y las
// instrucciones de proceso se descartan.
func arbol(toks []xml.Token) *domain.NodoEIAC {
	type marco struct {
		nodo  domain.NodoEIAC
		texto strings.Builder
	}
	var pila []*marco
	var raiz *domain.NodoEIAC
	for _, tok := range toks {
		switch t := tok.(type) {
		case xml.StartElement:
			pila = append(pila, &marco{nodo: domain.NodoEIAC{Nombre: t.Name.Local}})
		case xml.CharData:
			if len(pila) > 0 {
				pila[len(pila)-1].texto.Write(t)
			}
		case xml.EndElement:
			m := pila[len(pila)-1]
			pila = pila[:len(pila)-1]
			if m.nodo.EsHoja() {
				m.nodo.Valor = strings.TrimSpace(m.texto.String())
			}
			if len(pila) == 0 {
				raiz = &m.nodo
				continue
			}
			padre := &pila[len(pila)-1].nodo
			padre.Hijos = append(padre.Hijos, m.nodo)
		}
	}
	return raiz
}
