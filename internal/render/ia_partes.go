package render

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// Ficheros partidos de la wiki IA (ADR 0009): los resúmenes que listaban
// toda la cartera (vencimientos, recibos por cobrar, siniestros) son ahora un
// índice pequeño con cifras y un fichero por mes o por año; los recibos de
// cada póliza van en un fichero por ejercicio y las pólizas de cada compañía
// en uno por ramo. Un cambio solo reescribe el fichero de su mes, año o ramo.

// sinFecha es la clave de partición de lo que no tiene fecha.
const sinFecha = "sin-fecha"

func periodoIA(t *time.Time, formato string) string {
	if t == nil {
		return sinFecha
	}
	return t.Format(formato)
}

// compararClaves ordena claves de periodo con "sin-fecha" al final.
func compararClaves(a, b string) int {
	switch {
	case a == b:
		return 0
	case a == sinFecha:
		return 1
	case b == sinFecha:
		return -1
	}
	return cmp.Compare(a, b)
}

func compararFechas(a, b *time.Time) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	}
	return a.Compare(*b)
}

func (w *wikiIA) tomadorIA(p *ports.PolizaIA, rel string) string {
	if id, ok := w.tomadorDe(p); ok {
		return w.personaIA(id, rel)
	}
	return "—"
}

// --- 3.3 recibos de una póliza por ejercicio --------------------------------

func rutaRecibosPolizaIA(cod, anio string) string {
	return "polizas/" + cod + "/recibos-" + anio + ".md"
}

// ejercicioIA son los recibos de una póliza en un año de efecto.
type ejercicioIA struct {
	anio                        string
	recibos                     []ports.ReciboIA
	prima, comision             domain.Importe // sin anulados
	pendientes, devueltos, cobr int
}

func ejerciciosIA(p *ports.PolizaIA) []*ejercicioIA {
	idx := map[string]*ejercicioIA{}
	var out []*ejercicioIA
	for _, r := range p.Recibos {
		a := periodoIA(r.FechaEfecto, "2006")
		e, ok := idx[a]
		if !ok {
			e = &ejercicioIA{anio: a}
			idx[a] = e
			out = append(out, e)
		}
		e.recibos = append(e.recibos, r)
		switch domain.EstadoRecibo(r.Estado) {
		case domain.ReciboCobrado:
			e.cobr++
		case domain.ReciboPendiente:
			e.pendientes++
		case domain.ReciboDevuelto:
			e.devueltos++
		}
		if r.Estado != string(domain.ReciboAnulado) {
			suma(r.PrimaTotal, &e.prima)
			suma(r.Comision, &e.comision)
		}
	}
	// Del más reciente al más antiguo; sin fecha, al final.
	slices.SortFunc(out, func(a, b *ejercicioIA) int {
		if a.anio == sinFecha || b.anio == sinFecha {
			return compararClaves(a.anio, b.anio)
		}
		return cmp.Compare(b.anio, a.anio)
	})
	return out
}

// recibosPolizaIA escribe la sección Recibos de la ficha de póliza (un
// resumen por ejercicio, con enlace, y los recibos por cobrar) y un fichero
// por ejercicio con la tabla completa.
func (w *wikiIA) recibosPolizaIA(d *documento, p *ports.PolizaIA, cod, rel string) {
	ejercicios := ejerciciosIA(p)
	d.linea("Cada ejercicio tiene su fichero con todos sus recibos.")
	d.linea("")
	d.linea("| Ejercicio | Recibos | Cobrados | Pendientes | Devueltos | Prima (sin anulados) | Comisión |")
	d.linea("|---|---|---|---|---|---|---|")
	for _, e := range ejercicios {
		d.linea("| %s | %d | %d | %d | %d | %s | %s |", enlace(e.anio, rel, rutaRecibosPolizaIA(cod, e.anio)),
			len(e.recibos), e.cobr, e.pendientes, e.devueltos, e.prima.String(), e.comision.String())
		w.ficheroRecibosPolizaIA(p, cod, e)
	}
	d.linea("")
	d.linea("### Por cobrar (pendientes y devueltos)")
	d.linea("")
	n := 0
	for _, r := range p.Recibos {
		if r.Estado != string(domain.ReciboPendiente) && r.Estado != string(domain.ReciboDevuelto) {
			continue
		}
		if n == 0 {
			d.linea("| Recibo | Estado | Efecto | Vencimiento | Prima total |")
			d.linea("|---|---|---|---|---|")
		}
		n++
		d.linea("| %s | %s | %s | %s | %s |", celdaIA(r.Numero), r.Estado, fechaIA(r.FechaEfecto),
			fechaIA(r.FechaVencimiento), importeIA(r.PrimaTotal))
	}
	if n == 0 {
		d.linea("Ninguno.")
	}
}

func (w *wikiIA) ficheroRecibosPolizaIA(p *ports.PolizaIA, cod string, e *ejercicioIA) {
	rel := rutaRecibosPolizaIA(cod, e.anio)
	var d documento
	d.cabecera("tipo", "recibos_ejercicio", "poliza", yamlStr(cod), "ejercicio", yamlStr(e.anio),
		"recibos", strconv.Itoa(len(e.recibos)), "prima_total", e.prima.String(), "comision", e.comision.String())
	d.linea("# Recibos %s de la póliza %s", e.anio, referenciaIA(p))
	d.linea("")
	d.linea("**Resumen:** %s de la póliza %s con efecto en %s: %d cobrados, %d pendientes y %d devueltos; prima sin anulados %s €, comisión %s €.",
		plural(len(e.recibos), "recibo", "recibos"), enlace(cod, rel, rutaPolizaIA(cod)), e.anio,
		e.cobr, e.pendientes, e.devueltos, e.prima.String(), e.comision.String())
	d.linea("")
	d.linea("| Recibo | Tipo | Estado | Efecto | Vencimiento | Prima neta | Impuestos | Prima total | Comisión | Liquidado |")
	d.linea("|---|---|---|---|---|---|---|---|---|---|")
	for _, r := range e.recibos {
		liq := "no"
		if r.LiquidadoCia {
			liq = "sí"
		}
		d.linea("| %s | %s | %s | %s | %s | %s | %s | %s | %s | %s |", celdaIA(r.Numero), celdaIA(r.Tipo), r.Estado,
			fechaIA(r.FechaEfecto), fechaIA(r.FechaVencimiento), importeIA(r.PrimaNeta), importeIA(r.Impuestos),
			importeIA(r.PrimaTotal), importeIA(r.Comision), liq)
	}
	w.out[rel] = d.Bytes()
}

// --- 3.7 pólizas de una compañía por ramo -----------------------------------

func rutaCompaniaRamoIA(dgs, ramo string) string {
	return "companias/" + segmentoSeguro(dgs) + "/" + segmentoSeguro(ramo) + ".md"
}

// ramoCompaniaIA escribe las pólizas de una compañía en un ramo.
func (w *wikiIA) ramoCompaniaIA(cia, ramo *grupoIA) {
	rel := rutaCompaniaRamoIA(cia.clave, ramo.clave)
	t := totalesDe(ramo.polizas)
	var d documento
	d.cabecera("tipo", "compania_ramo", "compania_dgs", yamlStr(cia.clave), "compania", yamlStr(cia.nombre),
		"ramo_codigo", yamlStr(ramo.clave), "ramo", yamlStr(ramo.nombre),
		"polizas", strconv.Itoa(t.polizas), "polizas_vigentes", strconv.Itoa(t.vigentes), "prima_vigente", t.primaVigente.String())
	d.linea("# %s (DGS %s) — ramo %s (código %s)", cia.nombre, limpio(cia.clave), ramo.nombre, limpio(ramo.clave))
	d.linea("")
	d.linea("**Resumen:** %s de %s en el ramo %s (vigentes: %d), con una prima vigente de %s €.",
		plural(t.polizas, "póliza", "pólizas"), enlace(cia.nombre, rel, rutaCompaniaIA(cia.clave)),
		enlace(ramo.nombre, rel, rutaRamoIA(ramo.clave)), t.vigentes, t.primaVigente.String())
	d.linea("")
	d.linea("| Póliza | Número | Estado | Tomador | Vencimiento | Prima total |")
	d.linea("|---|---|---|---|---|---|")
	for _, p := range ramo.polizas {
		cod := w.codPoliza[p.ID]
		d.linea("| %s | %s | %s | %s | %s | %s |", enlace(cod, rel, rutaPolizaIA(cod)), celdaIA(referenciaIA(p)),
			p.Estado, w.tomadorIA(p, rel), fechaIA(p.FechaVencimiento), importeIA(p.PrimaTotal))
	}
	w.out[rel] = d.Bytes()
}

// --- 3.2 vencimientos por mes ----------------------------------------------

func (w *wikiIA) vencimientos() {
	const rel = "resumen/vencimientos.md"
	porMes := map[string][]*ports.PolizaIA{}
	total := 0
	for _, p := range w.todas() {
		if p.Estado == string(domain.PolizaVigente) {
			m := periodoIA(p.FechaVencimiento, "2006-01")
			porMes[m] = append(porMes[m], p)
			total++
		}
	}
	meses := claves(porMes)
	var d documento
	d.cabecera("tipo", "resumen", "contenido", yamlStr("vencimientos"), "polizas_vigentes", strconv.Itoa(total))
	d.linea("# Vencimientos de las pólizas vigentes")
	d.linea("")
	d.linea("**Resumen:** %s, por mes de vencimiento. Cada mes tiene su fichero con las pólizas; compara con la fecha de hoy para saber cuáles vencen pronto.",
		plural(total, "póliza vigente", "pólizas vigentes"))
	d.linea("")
	d.linea("| Mes | Pólizas | Prima total |")
	d.linea("|---|---|---|")
	for _, m := range meses {
		ps := porMes[m]
		slices.SortStableFunc(ps, func(a, b *ports.PolizaIA) int {
			return cmp.Or(compararFechas(a.FechaVencimiento, b.FechaVencimiento), compararPolizasIA(a, b))
		})
		var prima domain.Importe
		for _, p := range ps {
			suma(p.PrimaTotal, &prima)
		}
		destino := "resumen/vencimientos/" + m + ".md"
		d.linea("| %s | %d | %s |", enlace(m, rel, destino), len(ps), prima.String())
		w.vencimientosMes(destino, m, ps, prima)
	}
	w.out[rel] = d.Bytes()
}

func (w *wikiIA) vencimientosMes(rel, mes string, ps []*ports.PolizaIA, prima domain.Importe) {
	var d documento
	d.cabecera("tipo", "resumen", "contenido", yamlStr("vencimientos"), "mes", yamlStr(mes),
		"polizas", strconv.Itoa(len(ps)), "prima_total", prima.String())
	d.linea("# Vencimientos de %s", mes)
	d.linea("")
	d.linea("**Resumen:** %s vigentes que vencen en %s, con una prima total de %s €. Índice: %s.",
		plural(len(ps), "póliza", "pólizas"), mes, prima.String(), enlace("vencimientos", rel, "resumen/vencimientos.md"))
	d.linea("")
	d.linea("| Vencimiento | Póliza | Compañía | Ramo | Tomador | Prima total |")
	d.linea("|---|---|---|---|---|---|")
	for _, p := range ps {
		cod := w.codPoliza[p.ID]
		d.linea("| %s | %s %s | %s | %s | %s | %s |", fechaIA(p.FechaVencimiento), enlace(cod, rel, rutaPolizaIA(cod)),
			celdaIA(referenciaIA(p)), celdaIA(p.CompaniaNombre), celdaIA(p.RamoNombre), w.tomadorIA(p, rel), importeIA(p.PrimaTotal))
	}
	w.out[rel] = d.Bytes()
}

// --- 3.4 recibos por cobrar: por mes y por compañía -------------------------

type reciboCobroIA struct {
	p *ports.PolizaIA
	r ports.ReciboIA
}

type cifrasCobroIA struct {
	pendientes, devueltos int
	pdt, dev, comision    domain.Importe
}

func (c *cifrasCobroIA) sumar(r ports.ReciboIA) {
	if r.Estado == string(domain.ReciboDevuelto) {
		c.devueltos++
		suma(r.PrimaTotal, &c.dev)
	} else {
		c.pendientes++
		suma(r.PrimaTotal, &c.pdt)
	}
	suma(r.Comision, &c.comision)
}

func (w *wikiIA) recibosPendientes() {
	const rel = "resumen/recibos-pendientes.md"
	pendientes := map[string][]reciboCobroIA{} // mes de efecto →
	devueltos := map[string][]reciboCobroIA{}
	porCia := map[string][]reciboCobroIA{} // DGS →
	nombres := map[string]string{}
	var total cifrasCobroIA
	for _, p := range w.todas() {
		for _, r := range p.Recibos {
			m := periodoIA(r.FechaEfecto, "2006-01")
			switch domain.EstadoRecibo(r.Estado) {
			case domain.ReciboPendiente:
				pendientes[m] = append(pendientes[m], reciboCobroIA{p, r})
			case domain.ReciboDevuelto:
				devueltos[m] = append(devueltos[m], reciboCobroIA{p, r})
			default:
				continue
			}
			porCia[p.CompaniaDGS] = append(porCia[p.CompaniaDGS], reciboCobroIA{p, r})
			nombres[p.CompaniaDGS] = limpio(p.CompaniaNombre)
			total.sumar(r)
		}
	}
	var d documento
	d.cabecera("tipo", "resumen", "contenido", yamlStr("recibos pendientes"),
		"recibos", strconv.Itoa(total.pendientes+total.devueltos),
		"prima_pendiente", total.pdt.String(), "prima_devuelta", total.dev.String())
	d.linea("# Recibos pendientes y devueltos")
	d.linea("")
	d.linea("**Resumen:** %s sin cobrar: %d pendientes por %s € y %d devueltos por %s €. El detalle está en un fichero por mes de efecto (pendientes y devueltos por separado) y en uno por compañía para conciliar con su liquidación.",
		plural(total.pendientes+total.devueltos, "recibo", "recibos"), total.pendientes, total.pdt.String(), total.devueltos, total.dev.String())
	d.linea("")
	if total.pendientes+total.devueltos == 0 {
		d.linea("No hay recibos pendientes ni devueltos.")
		w.out[rel] = d.Bytes()
		return
	}
	for _, sec := range []struct {
		titulo, carpeta string
		filas           map[string][]reciboCobroIA
	}{
		{"Pendientes por mes de efecto", "resumen/recibos-pendientes/", pendientes},
		{"Devueltos por mes de efecto", "resumen/recibos-devueltos/", devueltos},
	} {
		d.linea("## %s", sec.titulo)
		d.linea("")
		if len(sec.filas) == 0 {
			d.linea("Ninguno.")
			d.linea("")
			continue
		}
		d.linea("| Mes | Recibos | Prima total |")
		d.linea("|---|---|---|")
		for _, m := range claves(sec.filas) {
			destino := sec.carpeta + m + ".md"
			c := w.cobroIA(destino, sec.titulo+": "+m, sec.filas[m], false)
			d.linea("| %s | %d | %s |", enlace(m, rel, destino), c.pendientes+c.devueltos, (c.pdt + c.dev).String())
		}
		d.linea("")
	}
	d.linea("## Por compañía (conciliación con la liquidación)")
	d.linea("")
	d.linea("| Compañía | DGS | Pendientes | Prima pendiente | Devueltos | Prima devuelta | Comisión |")
	d.linea("|---|---|---|---|---|---|---|")
	dgss := claves(porCia)
	slices.SortStableFunc(dgss, func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.ToLower(nombres[a]), strings.ToLower(nombres[b])), cmp.Compare(a, b))
	})
	for _, dgs := range dgss {
		destino := "resumen/recibos-pendientes-por-compania/" + segmentoSeguro(dgs) + ".md"
		c := w.cobroIA(destino, "Recibos por cobrar de "+nombres[dgs]+" (DGS "+limpio(dgs)+")", porCia[dgs], true)
		d.linea("| %s | %s | %d | %s | %d | %s | %s |", enlace(nombres[dgs], rel, destino), celdaIA(dgs),
			c.pendientes, c.pdt.String(), c.devueltos, c.dev.String(), c.comision.String())
	}
	w.out[rel] = d.Bytes()
}

// cobroIA escribe un fichero de recibos por cobrar y devuelve sus cifras. El
// de una compañía añade la comisión y si la compañía ya lo ha liquidado, que
// es lo que se cruza con su liquidación.
func (w *wikiIA) cobroIA(rel, titulo string, filas []reciboCobroIA, conciliacion bool) cifrasCobroIA {
	slices.SortStableFunc(filas, func(a, b reciboCobroIA) int {
		return cmp.Or(compararFechas(a.r.FechaEfecto, b.r.FechaEfecto), compararPolizasIA(a.p, b.p), cmp.Compare(a.r.Numero, b.r.Numero))
	})
	var c cifrasCobroIA
	for _, f := range filas {
		c.sumar(f.r)
	}
	var d documento
	d.cabecera("tipo", "resumen", "contenido", yamlStr("recibos pendientes"), "recibos", strconv.Itoa(len(filas)),
		"prima_pendiente", c.pdt.String(), "prima_devuelta", c.dev.String(), "comision", c.comision.String())
	d.linea("# %s", titulo)
	d.linea("")
	d.linea("**Resumen:** %s: %d pendientes por %s € y %d devueltos por %s €; comisión %s €. Índice: %s.",
		plural(len(filas), "recibo", "recibos"), c.pendientes, c.pdt.String(), c.devueltos, c.dev.String(), c.comision.String(),
		enlace("recibos pendientes", rel, "resumen/recibos-pendientes.md"))
	d.linea("")
	if conciliacion {
		d.linea("| Efecto | Recibo | Estado | Póliza | Ramo | Tomador | Prima total | Comisión | Liquidado |")
		d.linea("|---|---|---|---|---|---|---|---|---|")
	} else {
		d.linea("| Efecto | Recibo | Estado | Póliza | Compañía | Tomador | Prima total |")
		d.linea("|---|---|---|---|---|---|---|")
	}
	for _, f := range filas {
		cod := w.codPoliza[f.p.ID]
		pol := enlace(cod, rel, rutaPolizaIA(cod)) + " " + celdaIA(referenciaIA(f.p))
		if conciliacion {
			liq := "no"
			if f.r.LiquidadoCia {
				liq = "sí"
			}
			d.linea("| %s | %s | %s | %s | %s | %s | %s | %s | %s |", fechaIA(f.r.FechaEfecto), celdaIA(f.r.Numero), f.r.Estado,
				pol, celdaIA(f.p.RamoNombre), w.tomadorIA(f.p, rel), importeIA(f.r.PrimaTotal), importeIA(f.r.Comision), liq)
			continue
		}
		d.linea("| %s | %s | %s | %s | %s | %s | %s |", fechaIA(f.r.FechaEfecto), celdaIA(f.r.Numero), f.r.Estado,
			pol, celdaIA(f.p.CompaniaNombre), w.tomadorIA(f.p, rel), importeIA(f.r.PrimaTotal))
	}
	w.out[rel] = d.Bytes()
	return c
}

// --- 3.5 siniestros por año de ocurrencia -----------------------------------

func siniestroAbierto(estado string) bool {
	return estado == "ABIERTO" || estado == "EN_TRAMITE"
}

func (w *wikiIA) siniestros() {
	const rel = "resumen/siniestros.md"
	type fila struct {
		p *ports.PolizaIA
		s ports.SiniestroIA
	}
	porAnio := map[string][]fila{}
	salud, total := 0, 0
	for _, p := range w.todas() {
		for _, s := range p.Siniestros {
			total++
			if p.DatosSalud {
				salud++
				continue
			}
			a := periodoIA(s.FechaOcurrencia, "2006")
			porAnio[a] = append(porAnio[a], fila{p, s})
		}
	}
	var d documento
	d.cabecera("tipo", "resumen", "contenido", yamlStr("siniestros"), "siniestros", strconv.Itoa(total),
		"siniestros_ramos_salud", strconv.Itoa(salud))
	d.linea("# Siniestros")
	d.linea("")
	d.linea("**Resumen:** %s en la cartera, con un fichero por año de ocurrencia. %s de ramos con datos de salud solo se cuentan (sin detalle).",
		plural(total, "siniestro", "siniestros"), plural(salud, "siniestro", "siniestros"))
	d.linea("")
	if len(porAnio) > 0 {
		d.linea("| Año | Siniestros | Abiertos o en trámite | Reserva | Pagado |")
		d.linea("|---|---|---|---|---|")
	}
	anios := claves(porAnio)
	slices.Reverse(anios) // los más recientes primero
	if len(anios) > 0 && anios[0] == sinFecha {
		anios = append(anios[1:], sinFecha)
	}
	for _, a := range anios {
		filas := porAnio[a]
		slices.SortStableFunc(filas, func(x, y fila) int {
			return cmp.Or(compararFechas(y.s.FechaOcurrencia, x.s.FechaOcurrencia), cmp.Compare(x.s.Numero, y.s.Numero))
		})
		abiertos := 0
		var reserva, pagado domain.Importe
		for _, f := range filas {
			if siniestroAbierto(f.s.Estado) {
				abiertos++
			}
			suma(f.s.ImporteReserva, &reserva)
			suma(f.s.ImportePagado, &pagado)
		}
		destino := "resumen/siniestros/" + a + ".md"
		d.linea("| %s | %d | %d | %s | %s |", enlace(a, rel, destino), len(filas), abiertos, reserva.String(), pagado.String())

		var da documento
		da.cabecera("tipo", "resumen", "contenido", yamlStr("siniestros"), "anio", yamlStr(a),
			"siniestros", strconv.Itoa(len(filas)), "abiertos", strconv.Itoa(abiertos))
		da.linea("# Siniestros de %s", a)
		da.linea("")
		da.linea("**Resumen:** %s ocurridos en %s (abiertos o en trámite: %d), del más reciente al más antiguo; reserva %s €, pagado %s €. Índice: %s.",
			plural(len(filas), "siniestro", "siniestros"), a, abiertos, reserva.String(), pagado.String(),
			enlace("siniestros", destino, rel))
		da.linea("")
		da.linea("| Ocurrencia | Siniestro | Estado | Póliza | Compañía | Ramo | Tomador | Reserva | Pagado |")
		da.linea("|---|---|---|---|---|---|---|---|---|")
		for _, f := range filas {
			cod := w.codPoliza[f.p.ID]
			da.linea("| %s | %s | %s | %s %s | %s | %s | %s | %s | %s |", fechaIA(f.s.FechaOcurrencia), celdaIA(f.s.Numero), f.s.Estado,
				enlace(cod, destino, rutaPolizaIA(cod)), celdaIA(referenciaIA(f.p)), celdaIA(f.p.CompaniaNombre), celdaIA(f.p.RamoNombre),
				w.tomadorIA(f.p, destino), importeIA(f.s.ImporteReserva), importeIA(f.s.ImportePagado))
		}
		w.out[destino] = da.Bytes()
	}
	w.out[rel] = d.Bytes()
}

// claves devuelve las claves de un mapa de periodos ordenadas, con
// "sin-fecha" al final.
func claves[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.SortFunc(out, compararClaves)
	return out
}
