package render

import (
	"regexp"
	"strconv"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// Clasificaciones que piden los módulos de la declaración anual de mediadores
// a la DGSFP (xsd/EsquemaAnualVinculados2025.xsd) y que se publican como
// propiedades para los paneles de Paneles/DGSFP. Ver docs/obsidian-vault.md.

// TipoPersona es el valor de la propiedad tipo_persona, igual en la ficha del
// cliente y en las notas de póliza y recibo (las de su tomador): "fisica" o
// "juridica", que son los sufijos PF y PJ de la declaración; "" si no consta.
func TipoPersona(c ports.ClienteVault) string {
	switch c.TipoPersona {
	case "F":
		return "fisica"
	case "J":
		return "juridica"
	}
	return ""
}

// GrupoRamo devuelve "Vida" o "No Vida" según la clave de ramo EIAC, cuyo
// primer dígito es el grupo (1 = Vida, 2 = No Vida; ver db/seed/01_ramos.sql).
func GrupoRamo(codigo string) string {
	if codigo == "" {
		return ""
	}
	switch codigo[0] {
	case '1':
		return "Vida"
	case '2':
		return "No Vida"
	}
	return ""
}

// ReciboNuevaProduccion indica si el recibo pertenece al primer periodo de su
// póliza (su efecto es anterior a la primera renovación). A diferencia de
// PolizaVault.NuevaProduccion, no cambia cuando la póliza se renueva: los
// recibos del primer año siguen contando como nueva producción del ejercicio.
func ReciboNuevaProduccion(r ports.ReciboVault) bool {
	if r.Poliza.FechaEfectoInicial.IsZero() {
		return false
	}
	return r.FechaEfecto.Before(domain.PrimeraRenovacion(r.Poliza.FechaEfectoInicial, r.Poliza.FechaPrimerVencimiento))
}

// comunidades: código INE de provincia → comunidad o ciudad autónoma, con su
// código INE de dos dígitos (NCODCCAA de la declaración).
var comunidades = map[int]string{
	1: "16 País Vasco", 20: "16 País Vasco", 48: "16 País Vasco",
	2: "08 Castilla-La Mancha", 13: "08 Castilla-La Mancha", 16: "08 Castilla-La Mancha",
	19: "08 Castilla-La Mancha", 45: "08 Castilla-La Mancha",
	3: "10 Comunitat Valenciana", 12: "10 Comunitat Valenciana", 46: "10 Comunitat Valenciana",
	4: "01 Andalucía", 11: "01 Andalucía", 14: "01 Andalucía", 18: "01 Andalucía",
	21: "01 Andalucía", 23: "01 Andalucía", 29: "01 Andalucía", 41: "01 Andalucía",
	5: "07 Castilla y León", 9: "07 Castilla y León", 24: "07 Castilla y León",
	34: "07 Castilla y León", 37: "07 Castilla y León", 40: "07 Castilla y León",
	42: "07 Castilla y León", 47: "07 Castilla y León", 49: "07 Castilla y León",
	6: "11 Extremadura", 10: "11 Extremadura",
	7: "04 Illes Balears",
	8: "09 Cataluña", 17: "09 Cataluña", 25: "09 Cataluña", 43: "09 Cataluña",
	15: "12 Galicia", 27: "12 Galicia", 32: "12 Galicia", 36: "12 Galicia",
	22: "02 Aragón", 44: "02 Aragón", 50: "02 Aragón",
	26: "17 La Rioja",
	28: "13 Comunidad de Madrid",
	30: "14 Región de Murcia",
	31: "15 Comunidad Foral de Navarra",
	33: "03 Principado de Asturias",
	35: "05 Canarias", 38: "05 Canarias",
	39: "06 Cantabria",
	51: "18 Ceuta",
	52: "19 Melilla",
}

// CCAAExtranjero agrupa los domicilios fuera de España.
const CCAAExtranjero = "Extranjero"

var (
	// La dirección la compone el lector EIAC: "…, 28001 Madrid (28) ESP".
	reProvincia = regexp.MustCompile(`\((\d{1,2})\)(?:\s+([A-Z]{2,3}))?\s*$`)
	rePais      = regexp.MustCompile(`\s([A-Z]{3})\s*$`)
	reCP        = regexp.MustCompile(`\b(\d{2})\d{3}\b`)
)

// CCAA devuelve la comunidad autónoma de una dirección postal publicada
// ("13 Comunidad de Madrid"), "Extranjero" si el país no es España, o "" si no
// se puede determinar. Usa el código de provincia entre paréntesis y, si no
// lo hay, las dos primeras cifras del código postal.
func CCAA(direccion string) string {
	if m := reProvincia.FindStringSubmatch(direccion); m != nil {
		if m[2] != "" && m[2] != "ESP" && m[2] != "ES" {
			return CCAAExtranjero
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return ""
		}
		return comunidades[n]
	}
	if m := rePais.FindStringSubmatch(direccion); m != nil && m[1] != "ESP" {
		return CCAAExtranjero
	}
	if m := reCP.FindStringSubmatch(direccion); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return ""
		}
		return comunidades[n]
	}
	return ""
}
