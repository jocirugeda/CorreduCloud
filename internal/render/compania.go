package render

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// CarpetaCompanias es la carpeta de las notas de compañía.
const CarpetaCompanias = "Compañías"

// NombreCompania es el nombre de la nota de una compañía:
// "MAPFRE ESPAÑA (C0058)". Las demás notas enlazan a ella.
//
// Se recorta solo el nombre, nunca el sufijo con el código DGS (único): así
// dos compañías con nombres largos parecidos no colisionan.
func NombreCompania(c ports.CompaniaVault) string {
	nombre := strings.TrimSpace(c.Nombre)
	if nombre == "" {
		return nombreNota(c.DGS)
	}
	sufijo := " (" + c.DGS + ")"
	if r := []rune(nombre); len(r) > maxNombreNota-utf8.RuneCountInString(sufijo) {
		nombre = strings.TrimSpace(string(r[:max(0, maxNombreNota-utf8.RuneCountInString(sufijo))]))
	}
	return nombreNota(nombre + sufijo)
}

// NombreCompaniaPoliza es el nombre de la nota de la compañía de una póliza.
func NombreCompaniaPoliza(p ports.PolizaVault) string {
	return NombreCompania(ports.CompaniaVault{DGS: p.CompaniaDGS, Nombre: p.CompaniaNombre})
}

// RutaCompania es la nota de carpeta de una compañía:
// "Compañías/<Nombre> (<DGS>)/<Nombre> (<DGS>).md". Las notas de sus ramos
// van en la misma carpeta (RamosCompania).
func RutaCompania(c ports.CompaniaVault) string {
	return RutaNotaCarpeta(CarpetaCompania(c))
}

// RamoCompania es el desglose de un ramo en la nota de una compañía.
type RamoCompania struct {
	Codigo, Nombre string
	Polizas        []ports.PolizaVault
	Vigentes       int
	PrimaVigente   domain.Importe // prima total de las vigentes
}

// DesgloseCompania es el desglose por ramos de la cartera de una compañía.
type DesgloseCompania struct {
	ports.NotaCompaniaVault
	Ramos        []RamoCompania // por nombre de ramo
	Vigentes     int
	PrimaVigente domain.Importe
}

// Desglose agrupa las pólizas de una compañía por ramo.
func Desglose(n ports.NotaCompaniaVault) DesgloseCompania {
	d := DesgloseCompania{NotaCompaniaVault: n}
	for _, p := range n.Polizas {
		i := slices.IndexFunc(d.Ramos, func(r RamoCompania) bool { return r.Codigo == p.RamoCodigo })
		if i < 0 {
			d.Ramos = append(d.Ramos, RamoCompania{Codigo: p.RamoCodigo, Nombre: p.RamoNombre})
			i = len(d.Ramos) - 1
		}
		r := &d.Ramos[i]
		r.Polizas = append(r.Polizas, p)
		if p.Estado == "VIGENTE" {
			r.Vigentes++
			d.Vigentes++
			if p.PrimaTotal != nil {
				r.PrimaVigente += *p.PrimaTotal
				d.PrimaVigente += *p.PrimaTotal
			}
		}
	}
	slices.SortStableFunc(d.Ramos, func(a, b RamoCompania) int {
		return cmp.Or(cmp.Compare(a.Nombre, b.Nombre), cmp.Compare(a.Codigo, b.Codigo))
	})
	return d
}

// Compania genera la nota de una compañía: el resumen de su cartera por
// ramos, con un enlace a la nota de cada ramo (RamosCompania). Su
// `actualizado` es el de la compañía y sus pólizas: los recuentos cambian
// con ellas.
func Compania(n ports.NotaCompaniaVault) (Nota, error) {
	ts := []time.Time{n.Compania.Actualizado}
	for _, p := range n.Polizas {
		ts = append(ts, p.Actualizado)
	}
	es := etiquetas(n.Compania.Etiqueta, "tipo_doc/ficha")
	return ejecutar("compania.md.tmpl", NombreCompania(n.Compania), es, ultima(ts...), Desglose(n))
}
