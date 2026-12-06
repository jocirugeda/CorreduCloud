package domain

import "time"

// TipoPersona distingue personas físicas (F) y jurídicas (J).
type TipoPersona string

// Tipos de persona.
const (
	PersonaFisica   TipoPersona = "F"
	PersonaJuridica TipoPersona = "J"
)

// Cliente es una persona física o jurídica unificada por su documento.
// Para personas jurídicas, Nombre contiene la razón social.
type Cliente struct {
	Documento       TaxID       `json:"documento"`
	TipoPersona     TipoPersona `json:"tipoPersona"`
	Nombre          string      `json:"nombre"`
	Apellido1       string      `json:"apellido1,omitempty"`
	Apellido2       string      `json:"apellido2,omitempty"`
	FechaNacimiento *time.Time  `json:"fechaNacimiento,omitempty"`
	Contactos       []Contacto  `json:"contactos,omitempty"`
}

// TipoContacto es el medio de contacto.
type TipoContacto string

// Tipos de contacto.
const (
	ContactoEmail     TipoContacto = "EMAIL"
	ContactoTelefono  TipoContacto = "TEL"
	ContactoMovil     TipoContacto = "MOVIL"
	ContactoDireccion TipoContacto = "DIRECCION"
)

// Contacto es un medio de contacto de un cliente. Principal marca el contacto
// preferente de su tipo (como mucho uno por cliente y tipo).
type Contacto struct {
	Tipo      TipoContacto `json:"tipo"`
	Valor     string       `json:"valor"`
	Principal bool         `json:"principal,omitempty"`
}

// MarcarPrincipales devuelve una copia de los contactos con el primero de
// cada tipo marcado como principal. Regla de negocio: los contactos
// principales de un cliente son los que constan cuando actúa como tomador.
func MarcarPrincipales(contactos []Contacto) []Contacto {
	res := make([]Contacto, len(contactos))
	vistos := map[TipoContacto]bool{}
	for i, c := range contactos {
		c.Principal = !vistos[c.Tipo]
		vistos[c.Tipo] = true
		res[i] = c
	}
	return res
}
