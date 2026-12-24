package render

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// Notas partidas (ADR 0009): las notas que crecían sin límite y se
// reescribían con cada cambio (la póliza con todos sus recibos, el siniestro
// con todos sus objetos y mensajes, la compañía con todas sus pólizas) se
// parten en una nota principal pequeña y notas parciales que solo cambian
// cuando cambian sus datos. Los ejercicios cerrados, los movimientos ya
// recibidos y los ramos sin cambios no se vuelven a escribir.

// NotaParcial es una nota parcial de un agregado: la parte que la identifica
// dentro de él (ports.ParteRecibosAnio…), su ruta en el vault y su contenido.
type NotaParcial struct {
	Parte string
	Ruta  string
	Nota  Nota
}

// Subcarpetas de las notas parciales de un siniestro.
const (
	SubcarpetaMovimientos = "Movimientos"
	SubcarpetaTramitacion = "Tramitación"
)

// --- 3.3 Recibos de una póliza por ejercicio -------------------------------

// EjercicioRecibos son los recibos de una póliza con efecto en un año.
type EjercicioRecibos struct {
	Anio       int
	Nombre     string              // nombre de su nota: "Recibos 2026 MAPFRE-0960123456 (auto)"
	Recibos    []ports.ReciboVault // por fecha de efecto y número
	PrimaTotal domain.Importe
	Comision   domain.Importe
	Pendientes int // pendientes o devueltos
}

// NombreRecibosAnio es el nombre de la nota de los recibos de un ejercicio de
// una póliza: "Recibos 2026 MAPFRE-0960123456 (auto)".
func NombreRecibosAnio(p ports.PolizaVault, anio int) string {
	return nombreNota("Recibos " + strconv.Itoa(anio) + " " + NombrePoliza(p))
}

// CarpetaRecibosAnio es "<póliza>/Recibos/<AAAA>".
func CarpetaRecibosAnio(carpetaPoliza string, anio int) string {
	return carpetaPoliza + "/" + SubcarpetaRecibos + "/" + strconv.Itoa(anio)
}

// RutaRecibosAnio es la nota de los recibos de un ejercicio, junto a ellos.
func RutaRecibosAnio(carpetaPoliza string, p ports.PolizaVault, anio int) string {
	return CarpetaRecibosAnio(carpetaPoliza, anio) + "/" + NombreRecibosAnio(p, anio) + extNota
}

// pendiente dice si un recibo sigue por cobrar (pendiente o devuelto).
func pendiente(r ports.ReciboVault) bool {
	return r.Estado == "PENDIENTE" || r.Estado == "DEVUELTO"
}

// Ejercicios agrupa los recibos de una póliza por año de efecto, del más
// reciente al más antiguo.
func Ejercicios(p ports.PolizaVault, recibos []ports.ReciboVault) []EjercicioRecibos {
	var out []EjercicioRecibos
	for _, r := range recibos {
		anio := r.FechaEfecto.Year()
		i := slices.IndexFunc(out, func(e EjercicioRecibos) bool { return e.Anio == anio })
		if i < 0 {
			out = append(out, EjercicioRecibos{Anio: anio, Nombre: NombreRecibosAnio(p, anio)})
			i = len(out) - 1
		}
		e := &out[i]
		e.Recibos = append(e.Recibos, r)
		e.PrimaTotal += r.PrimaTotal
		if r.Comision != nil {
			e.Comision += *r.Comision
		}
		if pendiente(r) {
			e.Pendientes++
		}
	}
	for i := range out {
		slices.SortStableFunc(out[i].Recibos, func(a, b ports.ReciboVault) int {
			return cmp.Or(a.FechaEfecto.Compare(b.FechaEfecto), cmp.Compare(a.Numero, b.Numero))
		})
	}
	slices.SortFunc(out, func(a, b EjercicioRecibos) int { return cmp.Compare(b.Anio, a.Anio) })
	return out
}

// ResumenRecibos es lo que la nota de póliza muestra de sus recibos: los
// pendientes o devueltos de cualquier año, el último ejercicio con recibos
// completo y un resumen con enlace de cada ejercicio.
type ResumenRecibos struct {
	Ejercicios []EjercicioRecibos // del más reciente al más antiguo
	Ultimo     *EjercicioRecibos
	Pendientes []ports.ReciboVault // por fecha de efecto
}

// VistaPoliza es el contenido de la plantilla de póliza.
type VistaPoliza struct {
	ports.NotaPolizaVault
	ResumenRecibos
}

func resumenRecibos(n ports.NotaPolizaVault) ResumenRecibos {
	res := ResumenRecibos{Ejercicios: Ejercicios(n.Poliza, n.Recibos)}
	if len(res.Ejercicios) > 0 {
		res.Ultimo = &res.Ejercicios[0]
	}
	for _, e := range res.Ejercicios {
		for _, r := range e.Recibos {
			if pendiente(r) {
				res.Pendientes = append(res.Pendientes, r)
			}
		}
	}
	slices.SortStableFunc(res.Pendientes, func(a, b ports.ReciboVault) int {
		return cmp.Or(a.FechaEfecto.Compare(b.FechaEfecto), cmp.Compare(a.Numero, b.Numero))
	})
	return res
}

// RecibosAnuales genera una nota por ejercicio con los recibos de la póliza:
// su tabla y sus totales. Su `actualizado` es el último cambio de sus
// recibos, así que un ejercicio cerrado no se vuelve a escribir.
func RecibosAnuales(n ports.NotaPolizaVault, carpetaPoliza string) ([]NotaParcial, error) {
	var out []NotaParcial
	for _, e := range Ejercicios(n.Poliza, n.Recibos) {
		var ts []time.Time
		for _, r := range e.Recibos {
			ts = append(ts, r.Actualizado)
		}
		v := struct {
			Poliza ports.PolizaVault
			EjercicioRecibos
		}{n.Poliza, e}
		nota, err := ejecutar("recibos_anio.md.tmpl", e.Nombre, EtiquetasRecibosAnio(n.Poliza, e.Anio), ultima(ts...), v)
		if err != nil {
			return nil, err
		}
		out = append(out, NotaParcial{
			Parte: ports.ParteRecibosAnio + strconv.Itoa(e.Anio),
			Ruta:  RutaRecibosAnio(carpetaPoliza, n.Poliza, e.Anio),
			Nota:  nota,
		})
	}
	return out, nil
}

// --- 3.6 Movimientos y mensajes de un siniestro ----------------------------

// MovimientoSiniestro es un objeto EIAC recibido de un siniestro, con el
// nombre de su nota.
type MovimientoSiniestro struct {
	N      int // orden de llegada, desde 1
	Nombre string
	Objeto *ports.ObjetoEIACVault
}

// TramiteSiniestro es un mensaje de tramitación, con el nombre de su nota.
type TramiteSiniestro struct {
	Clave  string // id del mensaje o, sin él, su orden
	Nombre string
	ports.MensajeVault
}

// VistaSiniestro es el contenido de la plantilla de siniestro y de sus notas
// parciales.
type VistaSiniestro struct {
	ports.SiniestroVault
	Movimientos []MovimientoSiniestro // por orden de llegada
	Tramites    []TramiteSiniestro    // por fecha
	Ultimo      *MovimientoSiniestro
}

func vistaSiniestro(s ports.SiniestroVault) VistaSiniestro {
	v := VistaSiniestro{SiniestroVault: s}
	// El número de siniestro solo es único por compañía: el nombre lleva la
	// referencia de la póliza, como la nota del siniestro.
	ref := NombreSiniestro(s)
	for i := range s.Objetos {
		o := &s.Objetos[i]
		v.Movimientos = append(v.Movimientos, MovimientoSiniestro{
			N:      i + 1,
			Nombre: nombreNota(fmt.Sprintf("%s %s %03d %s", o.Recibido.In(Madrid).Format("2006-01-02"), ref, i+1, o.Objeto.Nombre)),
			Objeto: o,
		})
	}
	if n := len(v.Movimientos); n > 0 {
		v.Ultimo = &v.Movimientos[n-1]
	}
	vistas := map[string]int{}
	for i, m := range s.Mensajes {
		clave := m.IDMensaje
		if clave == "" {
			clave = fmt.Sprintf("%03d", i+1)
		}
		if vistas[clave]++; vistas[clave] > 1 { // id repetido: se distingue por su orden
			clave = fmt.Sprintf("%s-%d", clave, vistas[clave])
		}
		v.Tramites = append(v.Tramites, TramiteSiniestro{
			Clave:        clave,
			Nombre:       nombreNota(m.Fecha.In(Madrid).Format("2006-01-02") + " " + ref + " " + clave),
			MensajeVault: m,
		})
	}
	return v
}

// PartesSiniestro genera una nota por objeto EIAC recibido (Movimientos/) y
// otra por mensaje de tramitación (Tramitación/). Una vez escritas no
// cambian: su `actualizado` es el de su objeto o mensaje.
func PartesSiniestro(s ports.SiniestroVault, carpeta string) ([]NotaParcial, error) {
	v := vistaSiniestro(s)
	var out []NotaParcial
	for _, m := range v.Movimientos {
		d := struct {
			S *VistaSiniestro
			M MovimientoSiniestro
		}{&v, m}
		nota, err := ejecutar("movimiento.md.tmpl", m.Nombre, EtiquetasParteSiniestro(s, "tipo_doc/siniestro_movimiento"), m.Objeto.Recibido, d)
		if err != nil {
			return nil, err
		}
		out = append(out, NotaParcial{
			Parte: fmt.Sprintf("%s%03d", ports.ParteMovimiento, m.N),
			Ruta:  carpeta + "/" + SubcarpetaMovimientos + "/" + m.Nombre + extNota,
			Nota:  nota,
		})
	}
	for _, t := range v.Tramites {
		d := struct {
			S *VistaSiniestro
			T TramiteSiniestro
		}{&v, t}
		nota, err := ejecutar("mensaje.md.tmpl", t.Nombre, EtiquetasParteSiniestro(s, "tipo_doc/siniestro_mensaje"), t.Fecha, d)
		if err != nil {
			return nil, err
		}
		out = append(out, NotaParcial{
			Parte: ports.ParteMensaje + t.Clave,
			Ruta:  carpeta + "/" + SubcarpetaTramitacion + "/" + t.Nombre + extNota,
			Nota:  nota,
		})
	}
	return out, nil
}

// --- 3.7 Compañía por ramos -------------------------------------------------

// CarpetaCompania es "Compañías/<Nombre> (<DGS>)".
func CarpetaCompania(c ports.CompaniaVault) string {
	return CarpetaCompanias + "/" + NombreCompania(c)
}

// NombreRamoCompania es el nombre de la nota de un ramo de una compañía:
// "MAPFRE ESPAÑA (C0058) - Automóviles (0201)". Lleva la compañía para que
// el nombre sea único en el vault (los wikilinks van por nombre).
func NombreRamoCompania(c ports.CompaniaVault, r RamoCompania) string {
	return nombreNota(NombreCompania(c) + " - " + etiquetaRamo(r))
}

// etiquetaRamo es "Automóviles (0201)"; sin nombre ni código, "sin ramo".
func etiquetaRamo(r RamoCompania) string {
	e := strings.TrimSpace(r.Nombre)
	if r.Codigo != "" {
		e = strings.TrimSpace(e + " (" + r.Codigo + ")")
	}
	if e == "" {
		return "sin ramo"
	}
	return e
}

// RamosCompania genera una nota por ramo con las pólizas de la compañía en
// él. Un cambio en una póliza solo reescribe la nota de su ramo.
func RamosCompania(n ports.NotaCompaniaVault) ([]NotaParcial, error) {
	d := Desglose(n)
	var out []NotaParcial
	for _, r := range d.Ramos {
		es := etiquetas(n.Compania.Etiqueta, r.Polizas[0].RamoEtiqueta, "tipo_doc/ficha")
		ts := []time.Time{n.Compania.Actualizado}
		for _, p := range r.Polizas {
			ts = append(ts, p.Actualizado, p.Tomador.Actualizado)
		}
		v := struct {
			Compania ports.CompaniaVault
			Ramo     RamoCompania
		}{n.Compania, r}
		nota, err := ejecutar("compania_ramo.md.tmpl", NombreRamoCompania(n.Compania, r), es, ultima(ts...), v)
		if err != nil {
			return nil, err
		}
		out = append(out, NotaParcial{
			Parte: ports.ParteRamoCompania + r.Codigo,
			Ruta:  CarpetaCompania(n.Compania) + "/" + nota.Nombre + extNota,
			Nota:  nota,
		})
	}
	return out, nil
}
