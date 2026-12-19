package render_test

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
	"github.com/jocirugeda/CorreduCloud/internal/render"
)

func agendaPrueba() []ports.PersonaAgenda {
	nac := time.Date(1980, 5, 17, 0, 0, 0, 0, time.UTC)
	pol1, pol2 := uuid.New(), uuid.New()
	maria := ports.PersonaAgenda{
		Cliente: ports.ClienteVault{ID: uuid.New(), TipoDocumento: "NIF", Documento: "12345678Z", TipoPersona: "F",
			Nombre: "María", Apellido1: "García", Apellido2: "López", FechaNacimiento: &nac,
			Telefono: "600111222", Email: "maria@example.com"},
		Contactos: []ports.ContactoVault{
			{Tipo: "MOVIL", Valor: "600111222", Principal: true},
			{Tipo: "MOVIL", Valor: "699000111"},
			{Tipo: "TEL", Valor: "912345678"},
			{Tipo: "EMAIL", Valor: "maria@example.com", Principal: true},
			{Tipo: "EMAIL", Valor: "maria.trabajo@example.com"},
			{Tipo: "DIRECCION", Valor: "C/ Mayor, 1; 28001 Madrid", Principal: true},
		},
		Intervenciones: []ports.IntervencionAgenda{
			{PolizaID: pol1, Numero: "AUT-1", Estado: "VIGENTE", Compania: "MAPFRE", Ramo: "Autos", Rol: "TOMADOR"},
			{PolizaID: pol2, Numero: "VID-9", Estado: "VIGENTE", Compania: "AXA", Ramo: "Vida", Rol: "ASEGURADO"},
		},
	}
	pedro := ports.PersonaAgenda{
		Cliente: ports.ClienteVault{ID: uuid.New(), TipoDocumento: "NIF", Documento: "87654321X", TipoPersona: "F",
			Nombre: "Pedro", Apellido1: "Ruiz", Telefono: "611222333"},
		Contactos: []ports.ContactoVault{{Tipo: "MOVIL", Valor: "611222333"}},
		Intervenciones: []ports.IntervencionAgenda{
			{PolizaID: pol1, Numero: "AUT-1", Estado: "VIGENTE", Compania: "MAPFRE", Ramo: "Autos", Rol: "CONDUCTOR"},
		},
	}
	empresa := ports.PersonaAgenda{
		Cliente: ports.ClienteVault{ID: uuid.New(), TipoDocumento: "CIF", Documento: "B12345674", TipoPersona: "J",
			Nombre: "Transportes Sur, S.L."},
		Contactos: []ports.ContactoVault{{Tipo: "EMAIL", Valor: "info@sur.example", Principal: true}},
		Intervenciones: []ports.IntervencionAgenda{
			{PolizaID: pol2, Numero: "VID-9", Estado: "VIGENTE", Compania: "AXA", Ramo: "Vida", Rol: "TOMADOR"},
		},
	}
	return []ports.PersonaAgenda{maria, pedro, empresa}
}

// desplegar deshace el plegado de líneas de una vCard.
func desplegar(v string) []string {
	return strings.Split(strings.TrimSuffix(strings.ReplaceAll(v, "\r\n ", ""), "\r\n"), "\r\n")
}

func TestTarjetasAgenda(t *testing.T) {
	ag := agendaPrueba()
	ts := render.TarjetasAgenda(ag)
	if len(ts) != 3 {
		t.Fatalf("tarjetas: %d", len(ts))
	}
	maria := desplegar(ts[0].VCard)
	for _, want := range []string{
		"BEGIN:VCARD", "VERSION:3.0", "UID:correducloud-" + ag[0].Cliente.ID.String(),
		"FN:María García López", "N:García López;María;;;", "BDAY:1980-05-17",
		"ROLE:Tomador\\, Asegurado",
		"TEL;TYPE=CELL,VOICE,pref:600111222", "TEL;TYPE=CELL,VOICE:699000111", "TEL;TYPE=VOICE:912345678",
		"EMAIL;TYPE=INTERNET,pref:maria@example.com", "EMAIL;TYPE=INTERNET:maria.trabajo@example.com",
		"ADR;TYPE=HOME,pref:;;C/ Mayor\\, 1\\; 28001 Madrid;;;;",
		// Su grupo de tomadora y el del tomador de la póliza en que es asegurada.
		"CATEGORIES:CorreduCloud,Tomador 12345678Z - María García López,Tomador B12345674 - Transportes Sur S.L.",
		// El tomador primero: es el contacto principal.
		"RELATED;TYPE=contact;VALUE=text:Transportes Sur\\, S.L. (Tomador\\, contacto principal)",
		"RELATED;TYPE=contact;VALUE=text:Pedro Ruiz (Conductor)",
		"X-CORREDUCLOUD-DOCUMENTO:NIF 12345678Z",
		"X-CORREDUCLOUD-SHA:" + ts[0].Huella, "END:VCARD",
	} {
		if !contiene(maria, want) {
			t.Errorf("falta %q en\n%s", want, strings.Join(maria, "\n"))
		}
	}
	pedro := desplegar(ts[1].VCard)
	for _, want := range []string{
		"CATEGORIES:CorreduCloud,Tomador 12345678Z - María García López",
		"RELATED;TYPE=contact;VALUE=text:María García López (Tomador\\, contacto principal)",
		"TEL;TYPE=CELL,VOICE:611222333",
	} {
		if !contiene(pedro, want) {
			t.Errorf("falta %q en\n%s", want, strings.Join(pedro, "\n"))
		}
	}
	empresa := desplegar(ts[2].VCard)
	for _, want := range []string{"FN:Transportes Sur\\, S.L.", "ORG:Transportes Sur\\, S.L.", "X-ABSHOWAS:COMPANY"} {
		if !contiene(empresa, want) {
			t.Errorf("falta %q en\n%s", want, strings.Join(empresa, "\n"))
		}
	}

	// Determinista, y la huella cambia con los datos.
	if otra := render.TarjetasAgenda(agendaPrueba()); otra[0].Huella == ts[0].Huella {
		t.Error("clientes distintos, misma huella")
	}
	if de := render.TarjetasAgenda(ag); de[0].VCard != ts[0].VCard {
		t.Error("no determinista")
	}
	ag[0].Contactos[1].Valor = "699000112"
	if render.TarjetasAgenda(ag)[0].Huella == ts[0].Huella {
		t.Error("la huella no cambia con los contactos")
	}
}

func TestTarjetaControlesYFN(t *testing.T) {
	ag := agendaPrueba()[:1]
	ag[0].Cliente.Nombre, ag[0].Cliente.Apellido1, ag[0].Cliente.Apellido2 = "", "", ""
	ag[0].Contactos = []ports.ContactoVault{{Tipo: "EMAIL", Valor: "a\vb\u2028@x.es"}}
	v := desplegar(render.TarjetasAgenda(ag)[0].VCard)
	if !contiene(v, "FN:NIF 12345678Z") || !contiene(v, "EMAIL;TYPE=INTERNET:ab@x.es") {
		t.Errorf("tarjeta:\n%s", strings.Join(v, "\n"))
	}
}

func TestTarjetaPlegado(t *testing.T) {
	ag := agendaPrueba()[:1]
	ag[0].Contactos = append(ag[0].Contactos, ports.ContactoVault{Tipo: "DIRECCION",
		Valor: strings.Repeat("Avenida de la Constitución ñ ", 8)})
	v := render.TarjetasAgenda(ag)[0].VCard
	for _, l := range strings.Split(strings.TrimSuffix(v, "\r\n"), "\r\n") {
		if len(l) > 75 {
			t.Errorf("línea de %d octetos: %q", len(l), l)
		}
		if !utf8.ValidString(l) {
			t.Errorf("plegado parte un carácter: %q", l)
		}
	}
}

func contiene(lineas []string, l string) bool {
	for _, x := range lineas {
		if x == l {
			return true
		}
	}
	return false
}

func TestTarjetaNotaUnaLineaPorPoliza(t *testing.T) {
	ag := agendaPrueba()[:1]
	iv := ag[0].Intervenciones[0]
	iv.Rol = "ASEGURADO"
	ag[0].Intervenciones = append(ag[0].Intervenciones, iv)
	v := strings.ReplaceAll(render.TarjetasAgenda(ag)[0].VCard, "\r\n ", "")
	if strings.Count(v, "MAPFRE AUT-1") != 1 || !strings.Contains(v, "MAPFRE AUT-1 (Autos\\, vigente): Tomador\\, Asegurado") {
		t.Errorf("nota:\n%s", v)
	}
}

func TestNombreCompania(t *testing.T) {
	for _, tc := range []struct{ nombre, dgs, want string }{
		{"MAPFRE ESPAÑA", "C0058", "MAPFRE ESPAÑA (C0058)"},
		{"Seguros Sur, S.A.", "C0001", "Seguros Sur, S.A. (C0001)"},
		{"", "C0002", "C0002"},
	} {
		if got := render.NombreCompania(ports.CompaniaVault{Nombre: tc.nombre, DGS: tc.dgs}); got != tc.want {
			t.Errorf("%q: %q, want %q", tc.nombre, got, tc.want)
		}
	}
	largo := strings.Repeat("Compañía de seguros muy larga ", 10)
	a := render.NombreCompania(ports.CompaniaVault{Nombre: largo + "A", DGS: "C0003"})
	b := render.NombreCompania(ports.CompaniaVault{Nombre: largo + "B", DGS: "C0004"})
	if a == b || !strings.HasSuffix(a, " (C0003)") || utf8.RuneCountInString(a) > render.MaxSegmento-3 {
		t.Errorf("nombres largos: %q / %q", a, b)
	}
}
