package ports

import (
	"context"

	"github.com/google/uuid"
)

// PersonaAgenda es una persona de la agenda de contactos (F6): un cliente con
// todos sus datos de contacto y las pólizas en que interviene.
type PersonaAgenda struct {
	Cliente        ClienteVault
	Contactos      []ContactoVault // por tipo, con el principal primero
	Intervenciones []IntervencionAgenda
}

// IntervencionAgenda es el papel de una persona en una póliza.
type IntervencionAgenda struct {
	PolizaID    uuid.UUID
	Numero      string
	Certificado string
	Estado      string
	Compania    string
	Ramo        string
	Rol         string // TOMADOR, ASEGURADO, CONDUCTOR o BENEFICIARIO
}

// AgendaRepo lee la agenda de contactos.
type AgendaRepo interface {
	// Agenda devuelve las personas que intervienen en alguna póliza (sin los
	// clientes fusionados), ordenadas por documento.
	Agenda(ctx context.Context) ([]PersonaAgenda, error)
}

// TarjetaRemota es una tarjeta vCard de la libreta de destino.
type TarjetaRemota struct {
	Href   string // ruta de la tarjeta en el servidor, tal como la devuelve
	UID    string
	Huella string // X-CORREDUCLOUD-SHA: "" si la tarjeta no es de CorreduCloud
	ETag   string
}

// AgendaContactos es una libreta de direcciones remota (CardDAV).
type AgendaContactos interface {
	// Nombre identifica la libreta en los logs.
	Nombre() string
	// AsegurarLibreta crea la libreta si no existe (y la comparte, si se ha
	// configurado).
	AsegurarLibreta(ctx context.Context) error
	// ListarTarjetas devuelve todas las tarjetas de la libreta.
	ListarTarjetas(ctx context.Context) ([]TarjetaRemota, error)
	// GuardarTarjeta crea o sustituye una tarjeta. href es el de la tarjeta
	// existente, o "" para crearla a partir de su UID.
	GuardarTarjeta(ctx context.Context, href, uid, vcard string) error
	// BorrarTarjeta elimina una tarjeta por su href.
	BorrarTarjeta(ctx context.Context, href string) error
}
