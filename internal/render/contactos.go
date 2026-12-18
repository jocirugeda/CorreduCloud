package render

import (
	"slices"
	"strings"

	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// TipoContacto es el nombre de un tipo de contacto (contacto_cliente.tipo).
func TipoContacto(tipo string) string {
	switch domain.TipoContacto(tipo) {
	case domain.ContactoMovil:
		return "Móvil"
	case domain.ContactoTelefono:
		return "Teléfono"
	case domain.ContactoEmail:
		return "Email"
	case domain.ContactoDireccion:
		return "Dirección"
	}
	return titulo(tipo)
}

// rangoRol ordena los roles: tomador, asegurado, conductor, beneficiario.
func rangoRol(rol string) int {
	switch domain.Rol(rol) {
	case domain.RolTomador:
		return 0
	case domain.RolAsegurado:
		return 1
	case domain.RolConductor:
		return 2
	}
	return 3
}

// RolesRelacionado son los roles de una persona relacionada en las pólizas
// compartidas, sin repetir y con el tomador primero.
func RolesRelacionado(r ports.RelacionadoVault) []string {
	var roles []string
	for _, v := range r.Vinculos {
		for _, rol := range v.Roles {
			if !slices.Contains(roles, rol) {
				roles = append(roles, rol)
			}
		}
	}
	slices.SortFunc(roles, func(a, b string) int { return rangoRol(a) - rangoRol(b) })
	return roles
}

// Relacion describe la relación de una persona con el cliente: sus roles
// y, si es tomadora, que es el contacto principal.
func Relacion(r ports.RelacionadoVault) string {
	roles := RolesRelacionado(r)
	partes := make([]string, len(roles))
	for i, rol := range roles {
		partes[i] = titulo(rol)
		if domain.Rol(rol) == domain.RolTomador {
			partes[i] += " (contacto principal)"
		}
	}
	return strings.Join(partes, ", ")
}
