package domain

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// CodigoNombreDiscrepante es el código del aviso que se registra cuando llega
// un cliente ya conocido con un nombre muy distinto del guardado (HU2).
const CodigoNombreDiscrepante = "NOMBRE_DISCREPANTE"

// palabrasVacias no cuentan al comparar nombres: partículas de apellidos y
// formas societarias (S.L., S.A.…), que se escriben de muchas maneras.
var palabrasVacias = map[string]bool{
	"DE": true, "DEL": true, "LA": true, "LAS": true, "LOS": true, "Y": true, "I": true,
	"SL": true, "SA": true, "SLU": true, "SAU": true, "SC": true, "SLL": true, "CB": true,
	"SOCIEDAD": true, "LIMITADA": true, "ANONIMA": true, "UNIPERSONAL": true,
}

// NombreMuyDistinto indica si el nombre de un cliente que llega con un
// documento ya conocido es tan distinto del guardado que no debe
// sobrescribirse sin revisión (HU2): en ese caso se conserva el guardado y se
// registra un aviso CodigoNombreDiscrepante.
//
// Se comparan las palabras de nombre y apellidos sin tildes, mayúsculas,
// signos ni palabras vacías. Los nombres se consideran el mismo si más de la
// mitad de las palabras del nombre más corto aparecen en el otro, con una
// tolerancia de una errata (dos en palabras de 8 letras o más). Así se admiten
// tildes, erratas, el orden y nombres incompletos ("MARÍA GARCÍA" frente a
// "GARCIA LOPEZ, MARIA"), pero no otra persona con el mismo documento.
// Si alguno de los dos nombres está vacío no hay discrepancia.
func NombreMuyDistinto(guardado, nuevo Cliente) bool {
	a, b := palabrasNombre(guardado), palabrasNombre(nuevo)
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	if len(a) > len(b) {
		a, b = b, a
	}

	coinciden := 0
	usadas := make([]bool, len(b))
	for _, p := range a {
		for j, q := range b {
			if !usadas[j] && parecidas(p, q) {
				usadas[j] = true
				coinciden++
				break
			}
		}
	}
	return coinciden*2 <= len(a)
}

// palabrasNombre normaliza nombre y apellidos a una lista de palabras.
func palabrasNombre(c Cliente) []string {
	completo := strings.Join([]string{c.Nombre, c.Apellido1, c.Apellido2}, " ")
	var b strings.Builder
	for _, r := range norm.NFD.String(completo) {
		switch {
		case unicode.Is(unicode.Mn, r):
			// marca diacrítica (tilde, diéresis): se elimina
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(unicode.ToUpper(r))
		case r == '.':
			// S.L. → SL
		default:
			b.WriteByte(' ')
		}
	}

	var res []string
	for _, p := range strings.Fields(b.String()) {
		if !palabrasVacias[p] {
			res = append(res, p)
		}
	}
	return res
}

// parecidas admite una errata en palabras de 4 a 7 letras y dos a partir de 8.
func parecidas(a, b string) bool {
	if a == b {
		return true
	}
	n := min(len([]rune(a)), len([]rune(b)))
	switch {
	case n >= 8:
		return distancia(a, b) <= 2
	case n >= 4:
		return distancia(a, b) <= 1
	default:
		return false
	}
}

// distancia es la distancia de edición (Levenshtein) entre dos palabras.
func distancia(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			coste := 1
			if ra[i-1] == rb[j-1] {
				coste = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+coste)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}
