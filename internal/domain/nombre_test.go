package domain

import (
	"slices"
	"testing"
)

func TestNombreMuyDistinto(t *testing.T) {
	fisica := func(nombre, ap1, ap2 string) Cliente {
		return Cliente{TipoPersona: PersonaFisica, Nombre: nombre, Apellido1: ap1, Apellido2: ap2}
	}
	juridica := func(razon string) Cliente {
		return Cliente{TipoPersona: PersonaJuridica, Nombre: razon}
	}

	tests := []struct {
		name            string
		guardado, nuevo Cliente
		want            bool
	}{
		{"idéntico", fisica("María", "García", "López"), fisica("María", "García", "López"), false},
		{"tildes y mayúsculas", fisica("María", "García", "López"), fisica("MARIA", "GARCIA", "LOPEZ"), false},
		{"sin segundo apellido", fisica("María", "García", "López"), fisica("María", "García", ""), false},
		{"orden distinto", fisica("María", "García", "López"), fisica("GARCIA LOPEZ, MARIA", "", ""), false},
		{"errata", fisica("María", "García", "López"), fisica("Maria", "Garcia", "Lopes"), false},
		{"partícula", fisica("José", "de la Fuente", ""), fisica("Jose", "Fuente", ""), false},
		{"forma societaria", juridica("Transportes Ejemplo, S.L."), juridica("TRANSPORTES EJEMPLO SL"), false},
		{"razón social abreviada", juridica("Transportes Ejemplo del Sur, S.A."), juridica("Transportes Ejemplo"), false},
		{"otra persona", fisica("María", "García", "López"), fisica("Juan", "Pérez", "Ruiz"), true},
		{"mismo apellido, otro nombre", fisica("María", "García", ""), fisica("Pedro", "García", ""), true},
		{"un apellido de tres", fisica("María", "García", "López"), fisica("Juan", "García", "Pérez"), true},
		{"otra empresa", juridica("Transportes Ejemplo, S.L."), juridica("Construcciones Norte, S.A."), true},
		{"palabras cortas distintas", fisica("Li", "Wu", ""), fisica("Li", "Xu", ""), true},
		{"nombre guardado vacío", Cliente{}, fisica("Juan", "Pérez", ""), false},
		{"nombre nuevo vacío", fisica("Juan", "Pérez", ""), Cliente{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NombreMuyDistinto(tt.guardado, tt.nuevo); got != tt.want {
				t.Errorf("NombreMuyDistinto = %v, se esperaba %v (palabras %v / %v)",
					got, tt.want, palabrasNombre(tt.guardado), palabrasNombre(tt.nuevo))
			}
			if got := NombreMuyDistinto(tt.nuevo, tt.guardado); got != tt.want {
				t.Errorf("no es simétrico: NombreMuyDistinto(nuevo, guardado) = %v", got)
			}
		})
	}
}

func TestMarcarPrincipales(t *testing.T) {
	in := []Contacto{
		{Tipo: ContactoDireccion, Valor: "Calle Mayor 1"},
		{Tipo: ContactoMovil, Valor: "+34600000001"},
		{Tipo: ContactoMovil, Valor: "+34600000002"},
		{Tipo: ContactoEmail, Valor: "a@example.com"},
	}
	want := []Contacto{
		{Tipo: ContactoDireccion, Valor: "Calle Mayor 1", Principal: true},
		{Tipo: ContactoMovil, Valor: "+34600000001", Principal: true},
		{Tipo: ContactoMovil, Valor: "+34600000002"},
		{Tipo: ContactoEmail, Valor: "a@example.com", Principal: true},
	}
	if got := MarcarPrincipales(in); !slices.Equal(got, want) {
		t.Errorf("MarcarPrincipales = %+v\nse esperaba %+v", got, want)
	}
	if in[0].Principal {
		t.Error("MarcarPrincipales no debe modificar la entrada")
	}
}
