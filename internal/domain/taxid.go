package domain

import (
	"errors"
	"fmt"
	"strings"
)

// TipoDocumento es el tipo de documento identificativo de un cliente.
type TipoDocumento string

// Tipos de documento. Coinciden con cliente.tipo_documento en la base de datos.
const (
	DocNIF   TipoDocumento = "NIF"
	DocNIE   TipoDocumento = "NIE"
	DocCIF   TipoDocumento = "CIF"
	DocPAS   TipoDocumento = "PAS"
	DocOtros TipoDocumento = "OTR"
)

// ErrDocumentoInvalido indica un documento con formato o dígito de control incorrecto.
var ErrDocumentoInvalido = errors.New("documento identificativo inválido")

// maxLongitudDocumento es el límite de cliente.documento.
const maxLongitudDocumento = 20

// TaxID es un documento identificativo normalizado: mayúsculas, sin espacios,
// guiones, puntos ni barras. Es la clave de unificación de clientes.
type TaxID struct {
	Tipo   TipoDocumento `json:"tipo"`
	Numero string        `json:"numero"`
}

func (t TaxID) String() string { return t.Numero }

const (
	letrasNIF      = "TRWAGMYFPDXBNJZSQVHLCKE"
	letrasCIF      = "JABCDEFGHI"
	orgCIF         = "ABCDEFGHJNPQRSUVW"
	cifSoloLetra   = "NPQRSW"
	cifSoloDigito  = "ABEH"
	prefijosNIE    = "XYZ"
	prefijosNIFEsp = "KLM" // NIF de españoles sin DNI (menores, residentes en el extranjero)
)

// NormalizeTaxID normaliza un NIF, NIE o CIF, detecta su tipo por el formato
// y valida el dígito o letra de control.
func NormalizeTaxID(raw string) (TaxID, error) {
	numero := limpiarDocumento(raw)

	switch {
	case len(numero) != 9:
		return TaxID{}, fmt.Errorf("%w: %q debe tener 9 caracteres", ErrDocumentoInvalido, raw)
	case esDigitos(numero[:8]):
		return validarNIF(DocNIF, numero, numero[:8], raw)
	case strings.IndexByte(prefijosNIE, numero[0]) >= 0 && esDigitos(numero[1:8]):
		cuerpo := string(rune('0'+strings.IndexByte(prefijosNIE, numero[0]))) + numero[1:8]
		return validarNIF(DocNIE, numero, cuerpo, raw)
	case strings.IndexByte(prefijosNIFEsp, numero[0]) >= 0 && esDigitos(numero[1:8]):
		return validarNIF(DocNIF, numero, numero[1:8], raw)
	case strings.IndexByte(orgCIF, numero[0]) >= 0 && esDigitos(numero[1:8]):
		return validarCIF(numero, raw)
	default:
		return TaxID{}, fmt.Errorf("%w: %q no es un NIF, NIE ni CIF", ErrDocumentoInvalido, raw)
	}
}

// NormalizeOtherID normaliza un documento sin dígito de control (pasaporte u
// otros): solo se limpia y se comprueba que sea alfanumérico.
func NormalizeOtherID(tipo TipoDocumento, raw string) (TaxID, error) {
	if tipo != DocPAS && tipo != DocOtros {
		return TaxID{}, fmt.Errorf("tipo %q no admitido: usa NormalizeTaxID", tipo)
	}

	numero := limpiarDocumento(raw)
	if numero == "" || len(numero) > maxLongitudDocumento {
		return TaxID{}, fmt.Errorf("%w: %q vacío o de más de %d caracteres",
			ErrDocumentoInvalido, raw, maxLongitudDocumento)
	}
	for i := range len(numero) {
		if !esDigito(numero[i]) && (numero[i] < 'A' || numero[i] > 'Z') {
			return TaxID{}, fmt.Errorf("%w: %q contiene caracteres no alfanuméricos", ErrDocumentoInvalido, raw)
		}
	}

	return TaxID{Tipo: tipo, Numero: numero}, nil
}

func validarNIF(tipo TipoDocumento, numero, cuerpo, raw string) (TaxID, error) {
	n := 0
	for i := range len(cuerpo) {
		n = n*10 + int(cuerpo[i]-'0')
	}

	if esperada := letrasNIF[n%23]; numero[8] != esperada {
		return TaxID{}, fmt.Errorf("%w: %q tiene letra de control %c, se esperaba %c",
			ErrDocumentoInvalido, raw, numero[8], esperada)
	}
	return TaxID{Tipo: tipo, Numero: numero}, nil
}

func validarCIF(numero, raw string) (TaxID, error) {
	suma := 0
	for i := range 7 {
		d := int(numero[1+i] - '0')
		if i%2 == 0 { // posiciones impares (1ª, 3ª, 5ª y 7ª): se dobla y se suman sus cifras
			d *= 2
			d = d/10 + d%10
		}
		suma += d
	}
	control := (10 - suma%10) % 10
	digito, letra := byte('0'+control), letrasCIF[control]

	got, org := numero[8], numero[0]
	valido := got == digito || got == letra
	switch {
	case strings.IndexByte(cifSoloLetra, org) >= 0:
		valido = got == letra
	case strings.IndexByte(cifSoloDigito, org) >= 0:
		valido = got == digito
	}

	if !valido {
		return TaxID{}, fmt.Errorf("%w: %q tiene control %c, se esperaba %c o %c",
			ErrDocumentoInvalido, raw, got, digito, letra)
	}
	return TaxID{Tipo: DocCIF, Numero: numero}, nil
}

func limpiarDocumento(raw string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '-', '.', '/':
			return -1
		}
		if r >= 'a' && r <= 'z' {
			return r - 'a' + 'A'
		}
		return r
	}, strings.TrimSpace(raw))
}

func esDigito(c byte) bool { return c >= '0' && c <= '9' }

func esDigitos(s string) bool {
	for i := range len(s) {
		if !esDigito(s[i]) {
			return false
		}
	}
	return s != ""
}
