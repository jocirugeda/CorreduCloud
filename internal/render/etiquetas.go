package render

import (
	"slices"
	"strconv"
	"strings"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// Categorías de etiqueta (etiqueta.categoria).
const (
	CategoriaCompania = "COMPANIA"
	CategoriaRamo     = "RAMO"
	CategoriaEstado   = "ESTADO"
	CategoriaAnio     = "ANIO"
	CategoriaTipoDoc  = "TIPO_DOC"
)

// CategoriaEtiqueta devuelve la categoría de una etiqueta por su prefijo
// ("compania/MAPFRE" → COMPANIA), o "" si no es de ninguna.
func CategoriaEtiqueta(etiqueta string) string {
	prefijo, _, _ := strings.Cut(etiqueta, "/")
	switch prefijo {
	case "compania":
		return CategoriaCompania
	case "ramo":
		return CategoriaRamo
	case "estado":
		return CategoriaEstado
	case "anio":
		return CategoriaAnio
	case "tipo_doc":
		return CategoriaTipoDoc
	}
	return ""
}

// etiquetas ordena y quita repetidas y vacías.
func etiquetas(es ...string) []string {
	out := slices.DeleteFunc(slices.Clone(es), func(e string) bool { return e == "" })
	slices.Sort(out)
	return slices.Compact(out)
}

func anio(t interface{ Year() int }) string { return "anio/" + strconv.Itoa(t.Year()) }

// estadoRecibo: PENDIENTE → estado/pendiente_cobro, el resto en minúsculas.
func estadoRecibo(estado string) string {
	if estado == "PENDIENTE" {
		return "estado/pendiente_cobro"
	}
	return "estado/" + strings.ToLower(estado)
}

// estadoSiniestro: ABIERTO y EN_TRAMITE → estado/siniestro_abierto.
func estadoSiniestro(estado string) string {
	switch estado {
	case "ABIERTO", "EN_TRAMITE":
		return "estado/siniestro_abierto"
	}
	return "estado/siniestro_" + strings.ToLower(estado)
}

// EtiquetasCliente: ficha, y compañías y ramos de sus pólizas.
func EtiquetasCliente(f ports.FichaClienteVault) []string {
	es := []string{"tipo_doc/ficha"}
	for _, p := range f.Polizas {
		es = append(es, p.Poliza.CompaniaEtiqueta, p.Poliza.RamoEtiqueta)
	}
	return etiquetas(es...)
}

// EtiquetasPoliza: compañía, ramo, estado, año de efecto, ficha y, si está en
// su primer año, estado/nueva_produccion.
func EtiquetasPoliza(p ports.PolizaVault) []string {
	np := ""
	if p.NuevaProduccion {
		np = "estado/nueva_produccion"
	}
	return etiquetas(p.CompaniaEtiqueta, p.RamoEtiqueta,
		"estado/"+strings.ToLower(p.Estado), np, anio(p.FechaEfecto), "tipo_doc/ficha")
}

// EtiquetasRecibo: compañía, ramo, estado, año de efecto y recibo.
func EtiquetasRecibo(r ports.ReciboVault) []string {
	return etiquetas(r.Poliza.CompaniaEtiqueta, r.Poliza.RamoEtiqueta,
		estadoRecibo(r.Estado), anio(r.FechaEfecto), "tipo_doc/recibo")
}

// EtiquetasSiniestro: compañía, ramo, estado, año de ocurrencia y ficha.
func EtiquetasSiniestro(s ports.SiniestroVault) []string {
	return etiquetas(s.Poliza.CompaniaEtiqueta, s.Poliza.RamoEtiqueta,
		estadoSiniestro(s.Estado), anio(s.FechaOcurrencia), "tipo_doc/ficha")
}

// EtiquetasInforme: año de recepción e informe.
func EtiquetasInforme(i ports.InformeVault) []string {
	return etiquetas(anio(i.Recibido.In(Madrid)), "tipo_doc/informe")
}

// EtiquetasRecibosAnio: compañía, ramo, ejercicio y recibos (la nota de los
// recibos de un ejercicio de una póliza). Sin estados: no cambian con cada
// cobro.
func EtiquetasRecibosAnio(p ports.PolizaVault, ejercicio int) []string {
	return etiquetas(p.CompaniaEtiqueta, p.RamoEtiqueta, "anio/"+strconv.Itoa(ejercicio), "tipo_doc/recibos_ejercicio")
}

// EtiquetasParteSiniestro: compañía, ramo, año de ocurrencia y el tipo de la
// nota parcial (tipo_doc/siniestro_movimiento o tipo_doc/siniestro_mensaje).
// Sin el estado del siniestro: la nota no cambia cuando cambia el estado.
func EtiquetasParteSiniestro(s ports.SiniestroVault, tipoDoc string) []string {
	return etiquetas(s.Poliza.CompaniaEtiqueta, s.Poliza.RamoEtiqueta, anio(s.FechaOcurrencia), tipoDoc)
}
