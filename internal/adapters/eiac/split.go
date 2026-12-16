package eiac

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// tipoObjeto traduce el elemento de cada objeto de <Objetos> a su tipo de
// mensaje. CuentaEfectivo pertenece a los procesos de liquidación (500-502).
var tipoObjeto = map[string]string{
	"Poliza":         ports.EIACMensajePoliza,
	"Recibo":         ports.EIACMensajeRecibo,
	"Siniestro":      ports.EIACMensajeSiniestro,
	"Liquidacion":    ports.EIACMensajeLiquidacion,
	"CuentaEfectivo": ports.EIACMensajeLiquidacion,
	"Mensaje":        ports.EIACMensajeMensaje,
}

// tipoClase traduce el elemento de clase de un <DetalleProceso> a su tipo.
var tipoClase = map[string]string{
	"ClasePoliza":      ports.EIACMensajePoliza,
	"ClaseRecibo":      ports.EIACMensajeRecibo,
	"ClaseSiniestro":   ports.EIACMensajeSiniestro,
	"ClaseLiquidacion": ports.EIACMensajeLiquidacion,
	"ClaseMensaje":     ports.EIACMensajeMensaje,
}

const (
	elementoDetalleProceso  = "DetalleProceso"
	elementoDetalleProcesos = "DetalleProcesos"
)

// SplitPorTipo divide un fichero EIAC con objetos de varios tipos (MIXTO) en
// un fichero por tipo. Cada fichero lleva la cabecera original con solo los
// <DetalleProceso> de su tipo, de modo que DetectHeader le asigna ese tipo y
// lo puede procesar el lector correspondiente. Si la cabecera no declara
// ningún detalle del tipo, se copia el <DetalleProceso> del primer objeto,
// para que el fichero siga siendo válido contra el XSD.
//
// create se llama una vez por tipo, la primera vez que aparece un objeto de
// ese tipo; el llamante es responsable de cerrar los writers. La salida va
// siempre en UTF-8. Devuelve los tipos generados, en orden de aparición.
//
// La lectura es en streaming: solo se retienen en memoria la cabecera y el
// primer objeto de cada tipo.
func SplitPorTipo(r io.Reader, create func(tipoMensaje string) (io.Writer, error)) ([]string, error) {
	s := splitter{dec: NewDecoder(r), salidas: map[string]*salida{}}
	if err := s.run(create); err != nil {
		return nil, fmt.Errorf("dividir fichero EIAC por tipo: %w", err)
	}
	return s.tipos, nil
}

// tokenTipado es un token del prólogo; tipo != "" si pertenece a un
// <DetalleProceso> de ese tipo.
type tokenTipado struct {
	tok  xml.Token
	tipo string
}

type splitter struct {
	dec       *xml.Decoder
	prologo   []tokenTipado
	salidas   map[string]*salida
	tipos     []string
	profund   int  // profundidad actual (1 = raíz)
	enObjetos bool // dentro de <Objetos>
}

func (s *splitter) run(create func(string) (io.Writer, error)) error {
	for {
		tok, err := s.next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}

		switch t := tok.(type) {
		case xml.StartElement:
			s.profund++
			switch {
			case s.enObjetos && s.profund == 3:
				if err := s.objeto(t, create); err != nil {
					return err
				}
				continue
			case !s.enObjetos && local(t.Name) == elementoDetalleProceso:
				toks, err := s.subarbol(t)
				if err != nil {
					return err
				}
				tipo := tipoDetalle(toks)
				for _, tk := range toks {
					s.prologo = append(s.prologo, tokenTipado{tok: tk, tipo: tipo})
				}
				continue
			case s.profund == 2 && local(t.Name) == ElementoObjetos:
				s.enObjetos = true
			}
		case xml.EndElement:
			s.profund--
			if s.enObjetos && s.profund == 1 {
				s.enObjetos = false
			}
		case xml.CharData:
			if s.enObjetos && s.profund == 2 {
				continue // espacio entre objetos
			}
		case xml.ProcInst:
			if t.Target == "xml" {
				tok = xml.ProcInst{Target: "xml", Inst: []byte(`version="1.0" encoding="UTF-8"`)}
			}
		}

		if len(s.tipos) == 0 {
			s.prologo = append(s.prologo, tokenTipado{tok: tok})
			continue
		}
		for _, tipo := range s.tipos {
			if err := s.salidas[tipo].token(tok); err != nil {
				return fmt.Errorf("escribir fichero %s: %w", tipo, err)
			}
		}
	}

	if s.profund != 0 {
		return fmt.Errorf("%w: documento truncado", ErrNoEIAC)
	}
	for _, tipo := range s.tipos {
		if err := s.salidas[tipo].enc.Flush(); err != nil {
			return fmt.Errorf("escribir fichero %s: %w", tipo, err)
		}
	}
	return nil
}

// next devuelve el siguiente token sin resolver espacios de nombres.
func (s *splitter) next() (xml.Token, error) {
	tok, err := s.dec.RawToken()
	if err != nil {
		return nil, err
	}
	return plano(xml.CopyToken(tok)), nil
}

// subarbol lee el resto del elemento start y devuelve todos sus tokens,
// incluidos el de apertura y el de cierre.
func (s *splitter) subarbol(start xml.StartElement) ([]xml.Token, error) {
	toks := []xml.Token{start}
	for prof := 1; prof > 0; {
		tok, err := s.next()
		if err != nil {
			return nil, fmt.Errorf("leer <%s>: %w", start.Name.Local, err)
		}
		switch tok.(type) {
		case xml.StartElement:
			prof++
		case xml.EndElement:
			prof--
		}
		toks = append(toks, tok)
	}
	s.profund--
	return toks, nil
}

// objeto copia un objeto de <Objetos> al fichero de su tipo. El primero de
// cada tipo se lee entero para crear el fichero con su cabecera.
func (s *splitter) objeto(start xml.StartElement, create func(string) (io.Writer, error)) error {
	tipo, ok := tipoObjeto[local(start.Name)]
	if !ok {
		return fmt.Errorf("%w: objeto <%s> desconocido", ErrNoEIAC, start.Name.Local)
	}

	if out, ok := s.salidas[tipo]; ok {
		return s.copiar(start, out)
	}

	toks, err := s.subarbol(start)
	if err != nil {
		return err
	}
	w, err := create(tipo)
	if err != nil {
		return fmt.Errorf("crear fichero %s: %w", tipo, err)
	}
	out := &salida{w: w, enc: xml.NewEncoder(w)}
	if err := s.escribirPrologo(out, tipo, detalleObjeto(toks)); err != nil {
		return fmt.Errorf("escribir cabecera %s: %w", tipo, err)
	}
	for _, tok := range toks {
		if err := out.token(tok); err != nil {
			return fmt.Errorf("escribir <%s>: %w", start.Name.Local, err)
		}
	}
	s.salidas[tipo] = out
	s.tipos = append(s.tipos, tipo)
	return nil
}

// copiar escribe el objeto en streaming, token a token.
func (s *splitter) copiar(start xml.StartElement, out *salida) error {
	tok := xml.Token(start)
	for prof := 1; ; {
		if err := out.token(tok); err != nil {
			return fmt.Errorf("escribir <%s>: %w", start.Name.Local, err)
		}
		if prof == 0 {
			break
		}
		next, err := s.next()
		if err != nil {
			return fmt.Errorf("leer <%s>: %w", start.Name.Local, err)
		}
		switch next.(type) {
		case xml.StartElement:
			prof++
		case xml.EndElement:
			prof--
		}
		tok = next
	}
	s.profund--
	return nil
}

// escribirPrologo escribe la cabecera con los detalles del tipo. Si no hay
// ninguno, inserta el detalle del objeto antes de </DetalleProcesos>.
func (s *splitter) escribirPrologo(out *salida, tipo string, detalle []xml.Token) error {
	tiene := false
	for _, p := range s.prologo {
		tiene = tiene || p.tipo == tipo
	}
	for _, p := range s.prologo {
		if p.tipo != "" && p.tipo != tipo {
			continue
		}
		if end, ok := p.tok.(xml.EndElement); ok && !tiene && local(end.Name) == elementoDetalleProcesos {
			for _, tok := range detalle {
				if err := out.token(tok); err != nil {
					return err
				}
			}
		}
		if err := out.token(p.tok); err != nil {
			return err
		}
	}
	return nil
}

// tipoDetalle devuelve el tipo que declara un <DetalleProceso>.
func tipoDetalle(toks []xml.Token) string {
	for _, tok := range toks {
		if t, ok := tok.(xml.StartElement); ok {
			if tipo := tipoClase[local(t.Name)]; tipo != "" {
				return tipo
			}
		}
	}
	return ""
}

// detalleObjeto devuelve los tokens del <DetalleProceso> hijo de un objeto.
func detalleObjeto(toks []xml.Token) []xml.Token {
	ini, prof := -1, 0
	for i, tok := range toks {
		switch t := tok.(type) {
		case xml.StartElement:
			prof++
			if prof == 2 && local(t.Name) == elementoDetalleProceso {
				ini = i
			}
		case xml.EndElement:
			if prof == 2 && ini >= 0 {
				return toks[ini : i+1]
			}
			prof--
		}
	}
	return nil
}

// salida es un fichero de un tipo. xml.Encoder escapa los tabuladores
// (&#x9;); el espacio en blanco entre elementos se escribe tal cual para que
// el fichero resultante conserve el formato del original.
type salida struct {
	w   io.Writer
	enc *xml.Encoder
}

func (o *salida) token(tok xml.Token) error {
	if cd, ok := tok.(xml.CharData); ok && len(bytes.TrimSpace(cd)) == 0 {
		if err := o.enc.Flush(); err != nil {
			return err
		}
		_, err := o.w.Write(cd)
		return err
	}
	return o.enc.EncodeToken(tok)
}

// plano convierte los nombres con prefijo de RawToken (Space = prefijo) en
// nombres literales "prefijo:local", para que xml.Encoder los reescriba tal
// cual sin inventar declaraciones de espacio de nombres.
func plano(tok xml.Token) xml.Token {
	switch t := tok.(type) {
	case xml.StartElement:
		t.Name = nombrePlano(t.Name)
		attrs := make([]xml.Attr, len(t.Attr))
		for i, a := range t.Attr {
			attrs[i] = xml.Attr{Name: nombrePlano(a.Name), Value: a.Value}
		}
		t.Attr = attrs
		return t
	case xml.EndElement:
		t.Name = nombrePlano(t.Name)
		return t
	default:
		return tok
	}
}

func nombrePlano(n xml.Name) xml.Name {
	if n.Space == "" {
		return n
	}
	return xml.Name{Local: n.Space + ":" + n.Local}
}

// local devuelve el nombre sin prefijo de un nombre plano.
func local(n xml.Name) string {
	if i := strings.LastIndexByte(n.Local, ':'); i >= 0 {
		return n.Local[i+1:]
	}
	return n.Local
}
