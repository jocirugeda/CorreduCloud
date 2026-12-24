package render

import (
	"path"
	"strings"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// Carpetas fijas del vault (obsidian-vault.md, sección 1).
const (
	CarpetaClientes      = "Clientes"
	CarpetaPaneles       = "Paneles"
	CarpetaInformes      = "_EIAC/Informes"
	CarpetaAdjuntos      = "_EIAC/Adjuntos"
	SubcarpetaPolizas    = "Pólizas"
	SubcarpetaRecibos    = "Recibos"
	SubcarpetaSiniestros = "Siniestros"
	// Zonas de usuario: el publicador las crea vacías y no las toca nunca.
	SubcarpetaDocumentos    = "Documentos"    // en cada póliza
	SubcarpetaDocumentacion = "Documentación" // en cada cliente
)

const extNota = ".md"

// maxNombreNota deja sitio para la extensión .md dentro de MaxSegmento.
const maxNombreNota = MaxSegmento - len(extNota)

// nombreNota sanea un nombre de nota (sin extensión).
func nombreNota(s string) string {
	return recortarSegmento(limpiarSegmento(s), maxNombreNota)
}

// NombrePersona es el nombre para mostrar: "APELLIDO1 APELLIDO2, NOMBRE" en
// las personas físicas con apellidos y la razón social en las jurídicas.
func NombrePersona(c ports.ClienteVault) string {
	apellidos := strings.TrimSpace(c.Apellido1 + " " + c.Apellido2)
	if c.TipoPersona == "J" || apellidos == "" {
		return c.Nombre
	}
	return apellidos + ", " + c.Nombre
}

// NombreCliente es el nombre de la ficha y de la carpeta de un cliente:
// "12345678Z - GARCÍA LÓPEZ, MARÍA".
func NombreCliente(c ports.ClienteVault) string {
	return nombreNota(c.Documento + " - " + NombrePersona(c))
}

// ultimoSegmento devuelve "MAPFRE" de "compania/MAPFRE".
func ultimoSegmento(etiqueta, porDefecto string) string {
	if etiqueta == "" {
		return porDefecto
	}
	return path.Base(etiqueta)
}

// referenciaPoliza es "MAPFRE-0960123456", con el certificado de las
// colectivas: "MAPFRE-0960123456-0007".
func referenciaPoliza(p ports.PolizaVault) string {
	ref := ultimoSegmento(p.CompaniaEtiqueta, p.CompaniaDGS) + "-" + p.Numero
	if p.Certificado != "" {
		ref += "-" + p.Certificado
	}
	return ref
}

// NombrePoliza es el nombre de la nota y de la carpeta de una póliza:
// "MAPFRE-0960123456 (auto)", con el ramo de su etiqueta.
func NombrePoliza(p ports.PolizaVault) string {
	return nombreNota(referenciaPoliza(p) + " (" + ultimoSegmento(p.RamoEtiqueta, p.RamoCodigo) + ")")
}

// NombreRecibo es el nombre de la nota de un recibo, con el mes de efecto
// delante para que se ordenen: "2026-01 MAPFRE-0960123456 R00123" (el
// número de recibo es el de la compañía).
func NombreRecibo(r ports.ReciboVault) string {
	return nombreNota(r.FechaEfecto.Format("2006-01") + " " + referenciaPoliza(r.Poliza) + " " + r.Numero)
}

// NombreSiniestro es el nombre de la nota y de la carpeta de un siniestro:
// "2026-0042 MAPFRE-0960123456".
func NombreSiniestro(s ports.SiniestroVault) string {
	return nombreNota(s.Numero + " " + referenciaPoliza(s.Poliza))
}

// NombreInforme es el nombre del informe de ingesta de un fichero:
// "2026-12-06 polizas_autos.xml (1a2b3c4d)". El prefijo del SHA-256 lo hace
// único aunque llegue otro fichero con el mismo nombre el mismo día.
func NombreInforme(i ports.InformeVault) string {
	sha := i.SHA256
	if len(sha) > 8 {
		sha = sha[:8]
	}
	return nombreNota(i.Recibido.In(Madrid).Format("2006-01-02") + " " + i.NombreOriginal + " (" + sha + ")")
}

// Rutas, relativas a la raíz del vault.

// CarpetaCliente es "Clientes/<nombre del cliente>".
func CarpetaCliente(c ports.ClienteVault) string {
	return CarpetaClientes + "/" + NombreCliente(c)
}

// CarpetaPoliza es la carpeta de la póliza dentro de la de su tomador.
func CarpetaPoliza(carpetaTomador string, p ports.PolizaVault) string {
	return carpetaTomador + "/" + SubcarpetaPolizas + "/" + NombrePoliza(p)
}

// CarpetaSiniestro es la carpeta del siniestro dentro de la del tomador.
func CarpetaSiniestro(carpetaTomador string, s ports.SiniestroVault) string {
	return carpetaTomador + "/" + SubcarpetaSiniestros + "/" + NombreSiniestro(s)
}

// RutaNotaCarpeta es la nota de carpeta: "<carpeta>/<carpeta>.md".
func RutaNotaCarpeta(carpeta string) string {
	return carpeta + "/" + path.Base(carpeta) + extNota
}

// RutaRecibo es la nota del recibo, en Recibos/<AAAA>/ de la carpeta de su
// póliza, por el año de efecto (ADR 0009).
func RutaRecibo(carpetaPoliza string, r ports.ReciboVault) string {
	return CarpetaRecibosAnio(carpetaPoliza, r.FechaEfecto.Year()) + "/" + NombreRecibo(r) + extNota
}

// RutaInforme es la nota del informe de ingesta de un fichero.
func RutaInforme(i ports.InformeVault) string {
	return CarpetaInformes + "/" + NombreInforme(i) + extNota
}

// Madrid es la zona horaria de las fechas y horas de las notas.
var Madrid = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		return time.UTC // no ocurre: time/tzdata va embebido
	}
	return loc
}()
