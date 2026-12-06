package eiac

import "strconv"

// XPath construye rutas XPath para localizar incidencias en el fichero.
type XPath string

// RutaObjeto devuelve la ruta del n-ésimo objeto de un tipo dentro de <Objetos>,
// p. ej. /ProcesosEIAC/Objetos/Poliza[3]. n empieza en 1.
func RutaObjeto(nombre string, n int) XPath {
	return XPath("/" + ElementoRaiz + "/" + ElementoObjetos + "/" + nombre + "[" + strconv.Itoa(n) + "]")
}

// Hijo añade uno o varios pasos a la ruta.
func (p XPath) Hijo(pasos ...string) XPath {
	for _, paso := range pasos {
		p += XPath("/" + paso)
	}
	return p
}

// Indice añade un paso con posición, p. ej. Riesgo[2]. n empieza en 1.
func (p XPath) Indice(paso string, n int) XPath {
	return p + XPath("/"+paso+"["+strconv.Itoa(n)+"]")
}

func (p XPath) String() string { return string(p) }
