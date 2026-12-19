package postgres

import (
	"cmp"
	"context"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/postgres/pgdb"
	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

var _ ports.AgendaRepo = (*Repository)(nil)

// Agenda implementa ports.AgendaRepo: lee clientes, contactos e
// intervenciones en una misma instantánea (REPEATABLE READ), para que la
// agenda no mezcle dos ingestas.
func (r *Repository) Agenda(ctx context.Context) ([]ports.PersonaAgenda, error) {
	tx, err := r.abrirLectura(ctx)
	if err != nil {
		return nil, infra(err, "agenda: abrir transacción")
	}
	defer tx.Rollback(ctx) //nolint:errcheck // solo lectura
	out, err := personasAgenda(ctx, pgdb.New(tx))
	if err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}

// abrirLectura abre una transacción de solo lectura con una instantánea
// estable (REPEATABLE READ). Dentro de otra transacción (tests), un
// savepoint que comparte su instantánea.
func (r *Repository) abrirLectura(ctx context.Context) (pgx.Tx, error) {
	if b, ok := r.db.(interface {
		BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)
	}); ok {
		return b.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	}
	return r.db.Begin(ctx)
}

// personasAgenda lee los clientes de la agenda con sus contactos e
// intervenciones.
func personasAgenda(ctx context.Context, q *pgdb.Queries) ([]ports.PersonaAgenda, error) {
	clientes, err := q.ListClientesAgenda(ctx)
	if err != nil {
		return nil, infra(err, "agenda: clientes")
	}
	out := make([]ports.PersonaAgenda, len(clientes))
	indice := make(map[uuid.UUID]int, len(clientes))
	for i, c := range clientes {
		out[i].Cliente = clienteVault(c)
		indice[c.ID] = i
	}

	contactos, err := q.ListContactosAgenda(ctx)
	if err != nil {
		return nil, infra(err, "agenda: contactos")
	}
	for _, ct := range contactos { // por cliente y tipo, principal primero
		if i, ok := indice[ct.ClienteID]; ok {
			out[i].Contactos = append(out[i].Contactos,
				ports.ContactoVault{Tipo: ct.Tipo, Valor: ct.Valor, Principal: ct.Principal})
		}
	}

	intervenciones, err := q.ListIntervencionesAgenda(ctx)
	if err != nil {
		return nil, infra(err, "agenda: intervenciones")
	}
	for _, iv := range intervenciones {
		if i, ok := indice[iv.ClienteID]; ok {
			out[i].Intervenciones = append(out[i].Intervenciones, ports.IntervencionAgenda{
				PolizaID: iv.PolizaID, Numero: iv.NumeroPoliza, Certificado: iv.Certificado,
				Estado: iv.Estado, Compania: iv.CompaniaNombre, Ramo: iv.RamoNombre, Rol: iv.Rol,
			})
		}
	}

	for i := range out {
		p := &out[i]
		slices.SortStableFunc(p.Contactos, func(a, b ports.ContactoVault) int {
			return cmp.Compare(rangoTipoContacto(a.Tipo), rangoTipoContacto(b.Tipo))
		})
		principalesDeContacto(&p.Cliente, p.Contactos)
	}
	return out, nil
}

// principalesDeContacto rellena email, teléfono (móvil antes que fijo) y
// dirección del cliente con el primero de cada tipo (el principal, si lo
// hay: los contactos vienen con el principal primero).
func principalesDeContacto(c *ports.ClienteVault, contactos []ports.ContactoVault) {
	primero := map[string]string{}
	for _, ct := range contactos {
		if _, ok := primero[ct.Tipo]; !ok {
			primero[ct.Tipo] = ct.Valor
		}
	}
	c.Email = primero[string(domain.ContactoEmail)]
	c.Telefono = cmp.Or(primero[string(domain.ContactoMovil)], primero[string(domain.ContactoTelefono)])
	c.Direccion = primero[string(domain.ContactoDireccion)]
}
