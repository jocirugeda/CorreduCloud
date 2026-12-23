package postgres

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/postgres/pgdb"
	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
	"github.com/jocirugeda/CorreduCloud/internal/render"
)

var _ ports.PublicacionRepo = (*Repository)(nil)

// ReservarEventos implementa ports.PublicacionRepo.
func (r *Repository) ReservarEventos(ctx context.Context, max int, plazo time.Duration) ([]ports.EventoOutbox, error) {
	filas, err := pgdb.New(r.db).ReservarOutbox(ctx, pgdb.ReservarOutboxParams{
		PlazoSegundos: plazo.Seconds(),
		Limite:        int32(min(max, 10_000)), //nolint:gosec // acotado
	})
	if err != nil {
		return nil, infra(err, "reservar eventos de la outbox")
	}
	evs := make([]ports.EventoOutbox, len(filas))
	for i, f := range filas {
		evs[i] = ports.EventoOutbox{
			ID: f.ID, Agregado: f.Agregado, AgregadoID: f.AgregadoID,
			Evento: f.Evento, Intentos: int(f.Intentos),
		}
	}
	slices.SortFunc(evs, func(a, b ports.EventoOutbox) int { return cmp.Compare(a.ID, b.ID) })
	return evs, nil
}

// MarcarPublicado implementa ports.PublicacionRepo.
func (r *Repository) MarcarPublicado(ctx context.Context, id int64) error {
	if err := pgdb.New(r.db).MarkOutboxPublicado(ctx, id); err != nil {
		return infra(err, "marcar publicado el evento %d", id)
	}
	return nil
}

// MarcarFallido implementa ports.PublicacionRepo.
func (r *Repository) MarcarFallido(ctx context.Context, id int64, causa string) error {
	err := pgdb.New(r.db).MarkOutboxFallido(ctx, pgdb.MarkOutboxFallidoParams{
		ID: id, UltimoError: texto(recortar(causa, 2000)),
	})
	if err != nil {
		return infra(err, "marcar fallido el evento %d", id)
	}
	return nil
}

// FichaCliente implementa ports.PublicacionRepo.
func (r *Repository) FichaCliente(ctx context.Context, id uuid.UUID) (ports.FichaClienteVault, error) {
	q := pgdb.New(r.db)
	c, err := q.GetCliente(ctx, id)
	if err != nil {
		return ports.FichaClienteVault{}, noEncontrado(err, "cliente %s", id)
	}
	f := ports.FichaClienteVault{Cliente: clienteVault(c)}
	if err := contactosPrincipales(ctx, q, &f.Cliente); err != nil {
		return ports.FichaClienteVault{}, err
	}

	roles, err := q.ListRolesCliente(ctx, id)
	if err != nil {
		return ports.FichaClienteVault{}, infra(err, "pólizas del cliente %s", id)
	}
	polizas := map[uuid.UUID]ports.PolizaVault{}
	for _, rl := range roles {
		p, err := polizaVault(ctx, q, rl.PolizaID)
		if err != nil {
			return ports.FichaClienteVault{}, err
		}
		polizas[p.ID] = p
		f.Polizas = append(f.Polizas, ports.PolizaClienteVault{Poliza: p, Roles: rl.Roles})
	}
	// Vigentes primero, luego por vencimiento y número.
	slices.SortFunc(f.Polizas, func(a, b ports.PolizaClienteVault) int {
		return cmp.Or(
			cmp.Compare(rangoEstadoPoliza(a.Poliza.Estado), rangoEstadoPoliza(b.Poliza.Estado)),
			compararFecha(a.Poliza.FechaVencimiento, b.Poliza.FechaVencimiento),
			cmp.Compare(render.NombrePoliza(a.Poliza), render.NombrePoliza(b.Poliza)),
		)
	})

	if f.Contactos, err = contactosVault(ctx, q, id); err != nil {
		return ports.FichaClienteVault{}, err
	}
	if f.Relacionados, err = relacionadosVault(ctx, q, id, polizas); err != nil {
		return ports.FichaClienteVault{}, err
	}

	recibos, err := q.ListRecibosPendientesTomador(ctx, id)
	if err != nil {
		return ports.FichaClienteVault{}, infra(err, "recibos pendientes del cliente %s", id)
	}
	for _, rec := range recibos {
		f.RecibosPendientes = append(f.RecibosPendientes, reciboVault(rec, polizas[rec.PolizaID]))
	}
	siniestros, err := q.ListSiniestrosAbiertosTomador(ctx, id)
	if err != nil {
		return ports.FichaClienteVault{}, infra(err, "siniestros abiertos del cliente %s", id)
	}
	for _, s := range siniestros {
		f.SiniestrosAbiertos = append(f.SiniestrosAbiertos, siniestroVault(s, polizas[s.PolizaID]))
	}
	return f, nil
}

// Poliza implementa ports.PublicacionRepo.
func (r *Repository) Poliza(ctx context.Context, id uuid.UUID) (ports.NotaPolizaVault, error) {
	q := pgdb.New(r.db)
	p, err := polizaVault(ctx, q, id)
	if err != nil {
		return ports.NotaPolizaVault{}, err
	}
	n := ports.NotaPolizaVault{Poliza: p}
	recibos, err := q.ListRecibosPoliza(ctx, id)
	if err != nil {
		return ports.NotaPolizaVault{}, infra(err, "recibos de la póliza %s", id)
	}
	for _, rec := range recibos {
		n.Recibos = append(n.Recibos, reciboVault(rec, p))
	}
	siniestros, err := q.ListSiniestrosPoliza(ctx, id)
	if err != nil {
		return ports.NotaPolizaVault{}, infra(err, "siniestros de la póliza %s", id)
	}
	for _, s := range siniestros {
		n.Siniestros = append(n.Siniestros, siniestroVault(s, p))
	}
	if n.Objeto, err = ultimoObjetoVault(ctx, q, ports.AgregadoPoliza, id); err != nil {
		return ports.NotaPolizaVault{}, err
	}
	return n, nil
}

// Recibo implementa ports.PublicacionRepo.
func (r *Repository) Recibo(ctx context.Context, id uuid.UUID) (ports.ReciboVault, error) {
	q := pgdb.New(r.db)
	rec, err := q.GetRecibo(ctx, id)
	if err != nil {
		return ports.ReciboVault{}, noEncontrado(err, "recibo %s", id)
	}
	p, err := polizaVault(ctx, q, rec.PolizaID)
	if err != nil {
		return ports.ReciboVault{}, err
	}
	rv := reciboVault(rec, p)
	if rv.Objeto, err = ultimoObjetoVault(ctx, q, ports.AgregadoRecibo, id); err != nil {
		return ports.ReciboVault{}, err
	}
	return rv, nil
}

// Siniestro implementa ports.PublicacionRepo.
func (r *Repository) Siniestro(ctx context.Context, id uuid.UUID) (ports.SiniestroVault, error) {
	q := pgdb.New(r.db)
	s, err := q.GetSiniestro(ctx, id)
	if err != nil {
		return ports.SiniestroVault{}, noEncontrado(err, "siniestro %s", id)
	}
	p, err := polizaVault(ctx, q, s.PolizaID)
	if err != nil {
		return ports.SiniestroVault{}, err
	}
	sv := siniestroVault(s, p)

	adjuntos, err := q.ListAdjuntosSiniestro(ctx, uuid.NullUUID{UUID: id, Valid: true})
	if err != nil {
		return ports.SiniestroVault{}, infra(err, "adjuntos del siniestro %s", id)
	}
	porNota := map[int64][]ports.AdjuntoVault{}
	for _, d := range adjuntos {
		porNota[d.NotaSiniestroID.Int64] = append(porNota[d.NotaSiniestroID.Int64],
			ports.AdjuntoVault{Path: d.VaultPath, Descripcion: d.Descripcion.String})
	}
	notas, err := q.ListNotasSiniestro(ctx, id)
	if err != nil {
		return ports.SiniestroVault{}, infra(err, "mensajes del siniestro %s", id)
	}
	for _, n := range notas {
		sv.Mensajes = append(sv.Mensajes, ports.MensajeVault{
			IDMensaje:     n.IDMensaje.String,
			Fecha:         n.Fecha.Time,
			Titulo:        n.Titulo.String,
			TituloEntidad: n.TituloEntidad.String,
			Texto:         n.Texto,
			Origen:        n.Origen,
			Adjuntos:      porNota[n.ID],
		})
	}
	if sv.Objetos, err = objetosVault(ctx, q, ports.AgregadoSiniestro, id); err != nil {
		return ports.SiniestroVault{}, err
	}
	return sv, nil
}

// Informe implementa ports.PublicacionRepo.
func (r *Repository) Informe(ctx context.Context, id uuid.UUID) (ports.InformeVault, error) {
	q := pgdb.New(r.db)
	f, err := q.GetFicheroEIAC(ctx, id)
	if err != nil {
		return ports.InformeVault{}, noEncontrado(err, "fichero %s", id)
	}
	inf := ports.InformeVault{
		ID:             f.ID,
		NombreOriginal: f.NombreOriginal,
		SHA256:         f.Sha256,
		VersionEIAC:    f.VersionEiac,
		TipoMensaje:    f.TipoMensaje.String,
		Estado:         f.Estado,
		RegistrosTotal: entero(f.RegistrosTotal),
		RegistrosOK:    entero(f.RegistrosOk),
		Recibido:       f.RecibidoEn.Time,
	}
	if f.ProcesadoEn.Valid {
		inf.Procesado = &f.ProcesadoEn.Time
	}
	if f.CompaniaID.Valid {
		c, err := q.GetCompania(ctx, f.CompaniaID.UUID)
		if err != nil {
			return ports.InformeVault{}, infra(err, "compañía del fichero %s", id)
		}
		inf.CompaniaDGS = c.CodigoDgs
	}
	incs, err := q.ListIncidenciasByFichero(ctx, id)
	if err != nil {
		return ports.InformeVault{}, infra(err, "incidencias del fichero %s", id)
	}
	for _, i := range incs {
		inf.Incidencias = append(inf.Incidencias, ports.EIACRecordError{
			Severidad: i.Severidad, Codigo: i.Codigo, Mensaje: i.Mensaje, XPath: i.Xpath.String,
		})
	}
	return inf, nil
}

// Compania implementa ports.PublicacionRepo.
func (r *Repository) Compania(ctx context.Context, id uuid.UUID) (ports.NotaCompaniaVault, error) {
	q := pgdb.New(r.db)
	c, err := q.GetCompaniaVault(ctx, id)
	if err != nil {
		return ports.NotaCompaniaVault{}, noEncontrado(err, "compañía %s", id)
	}
	n := ports.NotaCompaniaVault{Compania: ports.CompaniaVault{
		ID: c.ID, DGS: c.CodigoDgs, Nombre: c.Nombre, Etiqueta: c.Etiqueta, Actualizado: c.ActualizadoEn.Time,
	}}
	// Una sola consulta: la nota solo muestra la póliza, su ramo y su tomador.
	filas, err := q.ListPolizasCompania(ctx, id)
	if err != nil {
		return ports.NotaCompaniaVault{}, infra(err, "pólizas de la compañía %s", id)
	}
	for _, f := range filas {
		tomador := clienteVault(f.Cliente)
		n.Polizas = append(n.Polizas, ports.PolizaVault{
			ID:                 f.Poliza.ID,
			CompaniaID:         c.ID,
			CompaniaDGS:        c.CodigoDgs,
			CompaniaNombre:     c.Nombre,
			CompaniaEtiqueta:   c.Etiqueta,
			RamoCodigo:         f.RamoCodigo,
			RamoNombre:         f.RamoNombre,
			RamoEtiqueta:       f.RamoEtiqueta,
			DatosSalud:         f.DatosSalud,
			Numero:             f.Poliza.NumeroPoliza,
			Certificado:        f.Poliza.Certificado,
			Estado:             f.Poliza.Estado,
			FechaEfecto:        f.Poliza.FechaEfecto.Time,
			FechaEfectoInicial: f.Poliza.FechaEfectoInicial.Time,
			NuevaProduccion:    f.Poliza.NuevaProduccion,
			FechaVencimiento:   fechaBD(f.Poliza.FechaVencimiento),
			FormaPago:          f.Poliza.FormaPago.String,
			PrimaTotal:         importeBD(f.Poliza.PrimaTotal),
			VaultCarpeta:       f.Poliza.VaultCarpeta.String,
			Actualizado:        f.Poliza.ActualizadoEn.Time,
			Tomador:            tomador,
			Intervinientes:     []ports.IntervinienteVault{{Rol: string(domain.RolTomador), Cliente: tomador}},
		})
	}
	return n, nil
}

// NotaPublicada implementa ports.PublicacionRepo.
func (r *Repository) NotaPublicada(ctx context.Context, agregado string, id uuid.UUID, parte string) (ports.NotaPublicada, bool, error) {
	d, err := pgdb.New(r.db).GetNotaAgregado(ctx, pgdb.GetNotaAgregadoParams{
		Agregado: texto(agregado), AgregadoID: uuid.NullUUID{UUID: id, Valid: true}, Parte: parte,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.NotaPublicada{}, false, nil
	}
	if err != nil {
		return ports.NotaPublicada{}, false, infra(err, "nota publicada de %s %s %s", agregado, id, parte)
	}
	return ports.NotaPublicada{Path: d.VaultPath, SHA256: d.Sha256.String}, true, nil
}

// PartesPublicadas implementa ports.PublicacionRepo.
func (r *Repository) PartesPublicadas(ctx context.Context, agregado string, id uuid.UUID) (map[string]ports.NotaPublicada, error) {
	filas, err := pgdb.New(r.db).ListPartesAgregado(ctx, pgdb.ListPartesAgregadoParams{
		Agregado: texto(agregado), AgregadoID: uuid.NullUUID{UUID: id, Valid: true},
	})
	if err != nil {
		return nil, infra(err, "notas parciales de %s %s", agregado, id)
	}
	out := make(map[string]ports.NotaPublicada, len(filas))
	for _, f := range filas {
		out[f.Parte] = ports.NotaPublicada{Path: f.VaultPath, SHA256: f.Sha256.String}
	}
	return out, nil
}

// GuardarNota implementa ports.PublicacionRepo.
func (r *Repository) GuardarNota(ctx context.Context, n ports.NotaAGuardar) error {
	return r.enTx(ctx, func(tx pgx.Tx) error {
		q := pgdb.New(tx)
		docID, err := q.UpsertNotaAgregado(ctx, pgdb.UpsertNotaAgregadoParams{
			ClienteID:   nullUUID(n.ClienteID),
			PolizaID:    nullUUID(n.PolizaID),
			SiniestroID: nullUUID(n.SiniestroID),
			Tipo:        n.Tipo,
			VaultPath:   n.Path,
			Sha256:      texto(n.SHA256),
			Agregado:    texto(n.Agregado),
			AgregadoID:  uuid.NullUUID{UUID: n.AgregadoID, Valid: true},
			Parte:       n.Parte,
		})
		if err != nil {
			return infra(err, "guardar la nota %s", n.Path)
		}
		var nombres []string
		for _, e := range n.Etiquetas {
			cat := render.CategoriaEtiqueta(e)
			if cat == "" {
				continue
			}
			if err := q.InsertEtiquetaSiFalta(ctx, pgdb.InsertEtiquetaSiFaltaParams{Nombre: e, Categoria: cat}); err != nil {
				return infra(err, "guardar la etiqueta %s", e)
			}
			nombres = append(nombres, e)
		}
		if err := q.DeleteEtiquetasDocumento(ctx, docID); err != nil {
			return infra(err, "etiquetas de %s", n.Path)
		}
		err = q.SetEtiquetasDocumento(ctx, pgdb.SetEtiquetasDocumentoParams{DocumentoID: docID, Nombres: nombres})
		if err != nil {
			return infra(err, "etiquetas de %s", n.Path)
		}
		return nil
	})
}

// BorrarNota implementa ports.PublicacionRepo.
func (r *Repository) BorrarNota(ctx context.Context, agregado string, id uuid.UUID, parte string) error {
	err := pgdb.New(r.db).DeleteNotaAgregado(ctx, pgdb.DeleteNotaAgregadoParams{
		Agregado: texto(agregado), AgregadoID: uuid.NullUUID{UUID: id, Valid: true}, Parte: parte,
	})
	if err != nil {
		return infra(err, "borrar la nota de %s %s", agregado, id)
	}
	return nil
}

// FijarCarpeta implementa ports.PublicacionRepo.
func (r *Repository) FijarCarpeta(ctx context.Context, agregado string, id uuid.UUID, anterior, nueva string) error {
	return r.enTx(ctx, func(tx pgx.Tx) error {
		q := pgdb.New(tx)
		var err error
		switch agregado {
		case ports.AgregadoCliente:
			err = q.SetClienteVaultCarpeta(ctx, pgdb.SetClienteVaultCarpetaParams{ID: id, VaultCarpeta: texto(nueva)})
		case ports.AgregadoPoliza:
			err = q.SetPolizaVaultCarpeta(ctx, pgdb.SetPolizaVaultCarpetaParams{ID: id, VaultCarpeta: texto(nueva)})
		case ports.AgregadoSiniestro:
			err = q.SetSiniestroVaultCarpeta(ctx, pgdb.SetSiniestroVaultCarpetaParams{ID: id, VaultCarpeta: texto(nueva)})
		default:
			return fmt.Errorf("fijar carpeta: agregado %q sin carpeta", agregado)
		}
		if err != nil {
			return infra(err, "fijar la carpeta de %s %s", agregado, id)
		}
		if anterior == "" || anterior == nueva {
			return nil
		}

		if _, err := q.MoverDocumentosCarpeta(ctx, pgdb.MoverDocumentosCarpetaParams{
			CarpetaNueva: nueva, CarpetaAntigua: anterior,
		}); err != nil {
			return infra(err, "mover documentos de %s", anterior)
		}
		if err := q.MoverCarpetasPoliza(ctx, pgdb.MoverCarpetasPolizaParams{
			CarpetaNueva: nueva, CarpetaAntigua: anterior,
		}); err != nil {
			return infra(err, "mover pólizas de %s", anterior)
		}
		if err := q.MoverCarpetasSiniestro(ctx, pgdb.MoverCarpetasSiniestroParams{
			CarpetaNueva: nueva, CarpetaAntigua: anterior,
		}); err != nil {
			return infra(err, "mover siniestros de %s", anterior)
		}

		switch agregado {
		case ports.AgregadoCliente:
			err = q.EncolarDependientesCliente(ctx, id)
		case ports.AgregadoPoliza:
			err = q.EncolarDependientesPoliza(ctx, id)
		}
		if err != nil {
			return infra(err, "encolar las notas que enlazan a %s %s", agregado, id)
		}
		return nil
	})
}

// --- conversiones BD → vista del vault ------------------------------------

func noEncontrado(err error, format string, args ...any) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%s: %w", fmt.Sprintf(format, args...), ports.ErrNoEncontrado)
	}
	return infra(err, format, args...)
}

func clienteVault(c pgdb.Cliente) ports.ClienteVault {
	return ports.ClienteVault{
		ID:              c.ID,
		TipoDocumento:   c.TipoDocumento,
		Documento:       c.Documento,
		TipoPersona:     c.TipoPersona,
		Nombre:          c.Nombre,
		Apellido1:       c.Apellido1.String,
		Apellido2:       c.Apellido2.String,
		FechaNacimiento: fechaBD(c.FechaNacimiento),
		VaultCarpeta:    c.VaultCarpeta.String,
		Actualizado:     c.ActualizadoEn.Time,
	}
}

// contactosPrincipales rellena email, teléfono (móvil antes que fijo) y
// dirección con el principal de cada tipo o, si no lo hay, el primero.
func contactosPrincipales(ctx context.Context, q *pgdb.Queries, c *ports.ClienteVault) error {
	contactos, err := q.ListContactosCliente(ctx, c.ID)
	if err != nil {
		return infra(err, "contactos del cliente %s", c.ID)
	}
	primero := map[string]string{}
	for _, ct := range contactos { // ordenados por tipo, principal primero
		if _, ok := primero[ct.Tipo]; !ok {
			primero[ct.Tipo] = ct.Valor
		}
	}
	c.Email = primero[string(domain.ContactoEmail)]
	c.Telefono = cmp.Or(primero[string(domain.ContactoMovil)], primero[string(domain.ContactoTelefono)])
	c.Direccion = primero[string(domain.ContactoDireccion)]
	return nil
}

// contactosVault son todos los datos de contacto de un cliente, por tipo y
// con el principal primero.
func contactosVault(ctx context.Context, q *pgdb.Queries, id uuid.UUID) ([]ports.ContactoVault, error) {
	contactos, err := q.ListContactosCliente(ctx, id)
	if err != nil {
		return nil, infra(err, "contactos del cliente %s", id)
	}
	out := make([]ports.ContactoVault, 0, len(contactos))
	for _, ct := range contactos {
		out = append(out, ports.ContactoVault{Tipo: ct.Tipo, Valor: ct.Valor, Principal: ct.Principal})
	}
	slices.SortStableFunc(out, func(a, b ports.ContactoVault) int {
		return cmp.Compare(rangoTipoContacto(a.Tipo), rangoTipoContacto(b.Tipo))
	})
	return out, nil
}

// rangoTipoContacto ordena los contactos: teléfonos, email y dirección.
func rangoTipoContacto(tipo string) int {
	switch domain.TipoContacto(tipo) {
	case domain.ContactoMovil:
		return 0
	case domain.ContactoTelefono:
		return 1
	case domain.ContactoEmail:
		return 2
	}
	return 3
}

// relacionadosVault son las personas que comparten alguna póliza con el
// cliente (todas están en polizas, las del cliente): las tomadoras primero.
func relacionadosVault(ctx context.Context, q *pgdb.Queries, id uuid.UUID, polizas map[uuid.UUID]ports.PolizaVault) ([]ports.RelacionadoVault, error) {
	filas, err := q.ListRelacionadosCliente(ctx, id)
	if err != nil {
		return nil, infra(err, "personas relacionadas con el cliente %s", id)
	}
	indice := map[uuid.UUID]int{}
	var out []ports.RelacionadoVault
	for _, fl := range filas {
		i, ok := indice[fl.ClienteID]
		if !ok {
			c, err := q.GetCliente(ctx, fl.ClienteID)
			if err != nil {
				return nil, noEncontrado(err, "cliente %s", fl.ClienteID)
			}
			r := ports.RelacionadoVault{Cliente: clienteVault(c)}
			if err := contactosPrincipales(ctx, q, &r.Cliente); err != nil {
				return nil, err
			}
			i = len(out)
			indice[fl.ClienteID] = i
			out = append(out, r)
		}
		out[i].Vinculos = append(out[i].Vinculos, ports.VinculoVault{Poliza: polizas[fl.PolizaID], Roles: fl.Roles})
	}
	for i := range out {
		slices.SortFunc(out[i].Vinculos, func(a, b ports.VinculoVault) int {
			return cmp.Compare(render.NombrePoliza(a.Poliza), render.NombrePoliza(b.Poliza))
		})
	}
	slices.SortFunc(out, func(a, b ports.RelacionadoVault) int {
		return cmp.Or(
			-cmp.Compare(boolInt(a.EsTomador()), boolInt(b.EsTomador())),
			cmp.Compare(render.NombreCliente(a.Cliente), render.NombreCliente(b.Cliente)),
		)
	})
	return out, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func polizaVault(ctx context.Context, q *pgdb.Queries, id uuid.UUID) (ports.PolizaVault, error) {
	f, err := q.GetPolizaVault(ctx, id)
	if err != nil {
		return ports.PolizaVault{}, noEncontrado(err, "póliza %s", id)
	}
	p := ports.PolizaVault{
		ID:                 f.Poliza.ID,
		CompaniaID:         f.Poliza.CompaniaID,
		CompaniaDGS:        f.CompaniaDgs,
		CompaniaNombre:     f.CompaniaNombre,
		CompaniaEtiqueta:   f.CompaniaEtiqueta,
		RamoCodigo:         f.RamoCodigo,
		RamoNombre:         f.RamoNombre,
		RamoEtiqueta:       f.RamoEtiqueta,
		DatosSalud:         f.DatosSalud,
		Numero:             f.Poliza.NumeroPoliza,
		Certificado:        f.Poliza.Certificado,
		Estado:             f.Poliza.Estado,
		FechaEfecto:        f.Poliza.FechaEfecto.Time,
		FechaEfectoInicial: f.Poliza.FechaEfectoInicial.Time,
		NuevaProduccion:    f.Poliza.NuevaProduccion,
		FechaVencimiento:   fechaBD(f.Poliza.FechaVencimiento),
		FormaPago:          f.Poliza.FormaPago.String,
		PrimaTotal:         importeBD(f.Poliza.PrimaTotal),
		Producto:           f.Poliza.Producto.String,
		DescripcionRiesgo:  f.Poliza.DescripcionRiesgo.String,
		VaultCarpeta:       f.Poliza.VaultCarpeta.String,
		Actualizado:        f.Poliza.ActualizadoEn.Time,
	}
	ints, err := q.ListIntervinientesVault(ctx, id)
	if err != nil {
		return ports.PolizaVault{}, infra(err, "intervinientes de la póliza %s", id)
	}
	tomador := false
	for _, i := range ints {
		c := clienteVault(i.Cliente)
		p.Intervinientes = append(p.Intervinientes, ports.IntervinienteVault{Rol: i.Rol, Cliente: c})
		if i.Rol == string(domain.RolTomador) && !tomador {
			p.Tomador, tomador = c, true
		}
	}
	if !tomador {
		return ports.PolizaVault{}, fmt.Errorf("la póliza %s no tiene tomador", id)
	}
	// La dirección del tomador da la comunidad autónoma de los recibos
	// (panel DGSFP de distribución territorial).
	if err := contactosPrincipales(ctx, q, &p.Tomador); err != nil {
		return ports.PolizaVault{}, err
	}
	return p, nil
}

func reciboVault(r pgdb.Recibo, p ports.PolizaVault) ports.ReciboVault {
	total := importeBD(r.PrimaTotal)
	if total == nil {
		total = new(domain.Importe)
	}
	return ports.ReciboVault{
		ID:               r.ID,
		Poliza:           p,
		Numero:           r.NumeroRecibo,
		Tipo:             r.Tipo.String,
		Estado:           r.Estado,
		FechaEfecto:      r.FechaEfecto.Time,
		FechaVencimiento: fechaBD(r.FechaVencimiento),
		PrimaNeta:        importeBD(r.PrimaNeta),
		Impuestos:        importeBD(r.Impuestos),
		PrimaTotal:       *total,
		Comision:         importeBD(r.Comision),
		Liquidado:        r.LiquidadoCia,
		FechaLiquidacion: fechaBD(r.FechaLiquidacion),
		Retenido:         r.RetenidoCia,
		Actualizado:      r.ActualizadoEn.Time,
	}
}

func siniestroVault(s pgdb.Siniestro, p ports.PolizaVault) ports.SiniestroVault {
	return ports.SiniestroVault{
		ID:              s.ID,
		Poliza:          p,
		Numero:          s.NumeroSiniestro,
		Estado:          s.Estado,
		Descripcion:     s.Descripcion.String,
		FechaOcurrencia: s.FechaOcurrencia.Time,
		FechaApertura:   fechaBD(s.FechaApertura),
		FechaCierre:     fechaBD(s.FechaCierre),
		Reserva:         importeBD(s.ImporteReserva),
		Pagado:          importeBD(s.ImportePagado),
		VaultCarpeta:    s.VaultCarpeta.String,
		Actualizado:     s.ActualizadoEn.Time,
	}
}

func rangoEstadoPoliza(estado string) int {
	if estado == string(domain.PolizaVigente) {
		return 0
	}
	return 1
}

// compararFecha ordena las fechas vacías al final.
func compararFecha(a, b *time.Time) int {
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

func fechaBD(d pgtype.Date) *time.Time {
	if !d.Valid {
		return nil
	}
	t := d.Time
	return &t
}

func entero(i pgtype.Int4) *int {
	if !i.Valid {
		return nil
	}
	v := int(i.Int32)
	return &v
}

func nullUUID(id *uuid.UUID) uuid.NullUUID {
	if id == nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *id, Valid: true}
}

// importeBD convierte un NUMERIC en céntimos (redondeando si trae más de dos
// decimales, que NUMERIC(12,2) no permite).
func importeBD(n pgtype.Numeric) *domain.Importe {
	if !n.Valid || n.Int == nil || n.NaN {
		return nil
	}
	v := new(big.Int).Set(n.Int)
	exp := n.Exp + 2
	diez := big.NewInt(10)
	for ; exp > 0; exp-- {
		v.Mul(v, diez)
	}
	for ; exp < 0; exp++ {
		v.Quo(v, diez)
	}
	i := domain.Importe(v.Int64())
	return &i
}
