// Package v071 implementa el lector EIAC V07.1 de pólizas.
//
// V07.1 (TiposEIAC-V07-1_V06.xsd) extiende el esquema V06: en el objeto
// <Poliza>, lo que usa el dominio solo cambia en <CodigoEntidad> (el código
// DGS directamente) y en el teléfono (<Numero> sin tilde). Por eso el lector
// reutiliza el de V06, que admite ambos formatos.
package v071
