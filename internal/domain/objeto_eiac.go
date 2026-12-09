package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// NodoEIAC es un elemento de un objeto EIAC (<Poliza>, <Recibo>, <Siniestro>,
// <Mensaje>) tal como lo envió la compañía: su nombre en el esquema, su valor
// si es una hoja y sus hijos en el orden del documento. Conserva todos los
// bloques y campos, también los que el modelo unificado no interpreta, para
// volcarlos completos en las notas del vault (docs/obsidian-vault.md).
//
// El esquema EIAC no tiene atributos ni contenido mixto: un elemento tiene
// valor o hijos, nunca las dos cosas.
type NodoEIAC struct {
	Nombre string     `json:"n"`
	Valor  string     `json:"v,omitempty"`
	Hijos  []NodoEIAC `json:"h,omitempty"`
}

// EsHoja indica si el elemento no tiene hijos (es un campo y no un bloque).
func (n NodoEIAC) EsHoja() bool { return len(n.Hijos) == 0 }

// JSON devuelve el árbol serializado, como se guarda en objeto_eiac.datos, y
// su huella (SHA-256 en hexadecimal), que identifica un contenido idéntico.
func (n NodoEIAC) JSON() (datos []byte, huella string, err error) {
	datos, err = json.Marshal(n)
	if err != nil {
		return nil, "", err
	}
	h := sha256.Sum256(datos)
	return datos, hex.EncodeToString(h[:]), nil
}
