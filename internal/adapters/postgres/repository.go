package postgres

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/postgres/pgdb"
	"github.com/jocirugeda/CorreduCloud/internal/domain"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// Agregados y eventos de la outbox (ports.Agregado*, ports.Evento*).
const (
	agregadoCliente = ports.AgregadoCliente
	agregadoPoliza  = ports.AgregadoPoliza
	eventoUpsert    = ports.EventoUpsert
)

// Conn es lo que el repositorio necesita de la base de datos: un
// *pgxpool.Pool en producción; en los tests, una pgx.Tx que se revierte al
// final (sus transacciones pasan a ser puntos de guardado).
type Conn interface {
	pgdb.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Repository implementa ports.Repository sobre PostgreSQL.
type Repository struct {
	db Conn
}

var _ ports.Repository = (*Repository)(nil)

// NewRepository crea el repositorio sobre un pool ya abierto.
func NewRepository(db Conn) *Repository { return &Repository{db: db} }

// Open abre un pool de conexiones y comprueba que la base de datos responde.
func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("abrir pool de PostgreSQL: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("conectar con PostgreSQL: %w", err)
	}
	return pool, nil
}

// RegistrarFichero implementa ports.Repository.
func (r *Repository) RegistrarFichero(ctx context.Context, f ports.FicheroEIAC) (ports.FicheroRegistrado, error) {
	q := pgdb.New(r.db)

	var compania uuid.NullUUID
	if f.Header.EmisorDGS != "" {
		c, err := q.GetCompaniaByCodigoDGS(ctx, f.Header.EmisorDGS)
		switch {
		case err == nil:
			compania = uuid.NullUUID{UUID: c.ID, Valid: true}
		case !errors.Is(err, pgx.ErrNoRows):
			return ports.FicheroRegistrado{}, infra(err, "buscar compañía emisora %s", f.Header.EmisorDGS)
		}
	}

	fich, err := q.InsertFicheroEIAC(ctx, pgdb.InsertFicheroEIACParams{
		NombreOriginal: recortar(f.NombreOriginal, 255),
		Sha256:         f.SHA256,
		VersionEiac:    f.Header.Version,
		TipoMensaje:    texto(f.Header.TipoMensaje),
		CompaniaID:     compania,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		orig, err := q.GetFicheroEIACBySHA256(ctx, f.SHA256)
		if err != nil {
			return ports.FicheroRegistrado{}, infra(err, "buscar fichero duplicado %s", f.SHA256)
		}
		return ports.FicheroRegistrado{ID: orig.ID, Duplicado: true, Estado: orig.Estado}, nil
	}
	if err != nil {
		return ports.FicheroRegistrado{}, infra(err, "registrar fichero %s", f.NombreOriginal)
	}
	return ports.FicheroRegistrado{ID: fich.ID, Estado: fich.Estado}, nil
}

// ActualizarFichero implementa ports.Repository.
func (r *Repository) ActualizarFichero(ctx context.Context, id uuid.UUID, res ports.ResultadoFichero) error {
	return r.enTx(ctx, func(tx pgx.Tx) error {
		q := pgdb.New(tx)
		err := q.UpdateFicheroEIACEstado(ctx, pgdb.UpdateFicheroEIACEstadoParams{
			ID:             id,
			Estado:         res.Estado,
			RegistrosTotal: pgtype.Int4{Int32: int32(res.RegistrosTotal), Valid: true}, //nolint:gosec // contadores de un fichero
			RegistrosOk:    pgtype.Int4{Int32: int32(res.RegistrosOK), Valid: true},    //nolint:gosec // contadores de un fichero
		})
		if err != nil {
			return infra(err, "actualizar fichero %s", id)
		}
		for _, inc := range res.Incidencias {
			err := q.InsertIncidenciaIngesta(ctx, pgdb.InsertIncidenciaIngestaParams{
				FicheroID: id,
				Severidad: inc.Severidad,
				Codigo:    recortar(inc.Codigo, 50),
				Mensaje:   inc.Mensaje,
				Xpath:     texto(recortar(inc.XPath, 500)),
			})
			if err != nil {
				return infra(err, "guardar incidencia %s del fichero %s", inc.Codigo, id)
			}
		}
		// Informe de ingesta en el vault (_EIAC/Informes), con el estado final.
		if res.Estado == ports.FicheroRecibido || res.Estado == ports.FicheroValidado {
			return nil
		}
		if _, err := q.EnqueueOutbox(ctx, pgdb.EnqueueOutboxParams{
			Agregado: ports.AgregadoFichero, AgregadoID: id, Evento: ports.EventoUpsert,
		}); err != nil {
			return infra(err, "encolar el informe del fichero %s", id)
		}
		return nil
	})
}

// GuardarRegistros implementa ports.Repository.
func (r *Repository) GuardarRegistros(ctx context.Context, ficheroID uuid.UUID, autor string, fn func(ports.Lote) error) error {
	return r.enTx(ctx, func(tx pgx.Tx) error {
		if err := pgdb.New(tx).SetAutorAuditoria(ctx, autor); err != nil {
			return infra(err, "fijar autor de auditoría %q", autor)
		}
		return fn(&lote{
			tx:        tx,
			ficheroID: ficheroID,
			companias: map[string]uuid.UUID{},
			ramos:     map[string]int16{},
			encolados: map[evento]bool{},
		})
	})
}

// enTx ejecuta fn en una transacción: confirma si fn no devuelve error y
// revierte en caso contrario.
func (r *Repository) enTx(ctx context.Context, fn func(pgx.Tx) error) (err error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return infra(err, "iniciar transacción")
	}
	defer func() {
		if err != nil {
			// Se devuelve el error que provocó la reversión; uno de Rollback
			// no aportaría nada más (la transacción se descarta igualmente).
			_ = tx.Rollback(ctx)
		}
	}()

	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return infra(err, "confirmar transacción")
	}
	return nil
}

// lote implementa ports.Lote dentro de la transacción de GuardarRegistros.
type lote struct {
	tx        pgx.Tx
	ficheroID uuid.UUID
	companias map[string]uuid.UUID // caché de catálogo por código DGS
	ramos     map[string]int16     // caché de catálogo por código de ramo
	// encolados son los eventos de outbox ya encolados en el lote: un mismo
	// agregado (p. ej. un siniestro con varios mensajes) se publica una vez.
	// nuevos son los del punto de guardado en curso, que solo pasan a
	// encolados si este se libera.
	encolados, nuevos map[evento]bool
}

type evento struct {
	agregado string
	id       uuid.UUID
}

// GuardarPoliza implementa ports.Lote.
func (l *lote) GuardarPoliza(ctx context.Context, p ports.EIACPoliza) ([]ports.EIACRecordError, error) {
	return l.enPuntoDeGuardado(ctx, "la póliza "+p.Poliza.NumeroPoliza, func(q *pgdb.Queries) ([]ports.EIACRecordError, error) {
		return l.guardarPoliza(ctx, q, p)
	})
}

// GuardarMensaje implementa ports.Lote.
func (l *lote) GuardarMensaje(ctx context.Context, m ports.EIACMensaje, copiar ports.CopiarAdjunto) ([]ports.EIACRecordError, error) {
	return l.enPuntoDeGuardado(ctx, "el mensaje "+m.IDMensaje, func(q *pgdb.Queries) ([]ports.EIACRecordError, error) {
		return l.guardarMensaje(ctx, q, m, copiar)
	})
}

// enPuntoDeGuardado ejecuta fn en un SAVEPOINT: lo libera si no hay ERROR y
// lo revierte en caso contrario, de modo que un registro con ERROR no deja
// rastro. Las excepciones de datos (22) y violaciones de integridad (23) de
// PostgreSQL son ERROR del registro; el resto, fallos de infraestructura.
func (l *lote) enPuntoDeGuardado(ctx context.Context, que string, fn func(*pgdb.Queries) ([]ports.EIACRecordError, error)) ([]ports.EIACRecordError, error) {
	sp, err := l.tx.Begin(ctx) // SAVEPOINT
	if err != nil {
		return nil, infra(err, "abrir punto de guardado")
	}

	l.nuevos = map[evento]bool{}
	incs, err := fn(pgdb.New(sp))
	if err == nil && !tieneErrores(incs) {
		if err := sp.Commit(ctx); err != nil {
			return nil, infra(err, "liberar punto de guardado")
		}
		for e := range l.nuevos {
			l.encolados[e] = true
		}
		return incs, nil
	}

	if rbErr := sp.Rollback(ctx); rbErr != nil {
		return nil, infra(rbErr, "revertir punto de guardado")
	}
	if err == nil {
		return incs, nil // ERROR de datos detectado antes de escribir
	}
	if errors.Is(err, ports.ErrInfraestructura) {
		return nil, err // p. ej. al copiar un adjunto al vault
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && (pgErr.Code[:2] == "22" || pgErr.Code[:2] == "23") {
		return append(incs, ports.EIACRecordError{
			Severidad: ports.SeveridadError,
			Codigo:    ports.CodDatosRechazadosBD,
			Mensaje:   fmt.Sprintf("la base de datos rechaza %s: %s", que, pgErr.Message),
		}), nil
	}
	return nil, infra(err, "guardar %s", que)
}

func (l *lote) guardarPoliza(ctx context.Context, q *pgdb.Queries, p ports.EIACPoliza) ([]ports.EIACRecordError, error) {
	pol := p.Poliza

	companiaID, ok, err := l.compania(ctx, q, pol.CompaniaDGS)
	if err != nil {
		return nil, err
	}
	if !ok {
		return errorRegistro(ports.CodCompaniaDesconocida, "la compañía %s no está en el catálogo", pol.CompaniaDGS), nil
	}
	ramoID, ok, err := l.ramo(ctx, q, pol.RamoCodigo)
	if err != nil {
		return nil, err
	}
	if !ok {
		return errorRegistro(ports.CodRamoDesconocido, "el ramo %s no está en el catálogo", pol.RamoCodigo), nil
	}

	anterior, err := q.GetPolizaByNumero(ctx, pgdb.GetPolizaByNumeroParams{
		CompaniaID: companiaID, NumeroPoliza: pol.NumeroPoliza, Certificado: pol.Certificado,
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("buscar póliza: %w", err)
	}

	fila, err := q.UpsertPoliza(ctx, pgdb.UpsertPolizaParams{
		CompaniaID:             companiaID,
		RamoID:                 ramoID,
		NumeroPoliza:           pol.NumeroPoliza,
		Certificado:            pol.Certificado,
		Estado:                 string(pol.Estado),
		FechaEfecto:            fecha(&pol.FechaEfecto),
		FechaEfectoInicial:     fecha(&pol.FechaEfectoInicial),
		FechaPrimerVencimiento: fecha(pol.FechaPrimerVencimiento),
		FechaVencimiento:       fecha(pol.FechaVencimiento),
		FormaPago:              texto(string(pol.FormaPago)),
		PrimaTotal:             importe(pol.PrimaTotal),
		Producto:               texto(pol.Producto),
		DescripcionRiesgo:      texto(pol.DescripcionRiesgo),
	})
	if err != nil {
		return nil, fmt.Errorf("guardar póliza: %w", err)
	}
	polizaCambia := fila.Insertado || !fila.ActualizadoEn.Time.Equal(anterior.ActualizadoEn.Time)

	if _, err := q.InsertMovimientoPoliza(ctx, pgdb.InsertMovimientoPolizaParams{
		PolizaID:        fila.ID,
		FicheroID:       l.ficheroID,
		Tipo:            string(p.Movimiento.Tipo),
		FechaMovimiento: fecha(&p.Movimiento.Fecha),
		DatosOrigen:     p.Movimiento.DatosOrigen,
	}); err != nil {
		return nil, fmt.Errorf("guardar movimiento: %w", err)
	}

	var incs []ports.EIACRecordError
	clientesCambian := map[uuid.UUID]bool{} // cliente → su ficha cambia
	deseados := map[interviniente]bool{}
	for _, it := range p.Intervinientes {
		id, cambia, avisos, err := l.guardarCliente(ctx, q, it.Cliente)
		if err != nil {
			return nil, err
		}
		incs = append(incs, avisos...)
		clientesCambian[id] = clientesCambian[id] || cambia
		deseados[interviniente{clienteID: id, rol: string(it.Rol)}] = true
	}

	intervinientesCambian, err := sustituirIntervinientes(ctx, q, fila.ID, deseados, clientesCambian)
	if err != nil {
		return nil, err
	}
	polizaCambia = polizaCambia || intervinientesCambian

	// El objeto EIAC completo solo se ve en la nota de la póliza, no en las
	// fichas de sus intervinientes.
	objetoCambia, err := l.guardarObjeto(ctx, q, agregadoPoliza, fila.ID, p.Objeto, true)
	if err != nil {
		return nil, err
	}
	if objetoCambia && !polizaCambia {
		if err := l.encolar(ctx, q, agregadoPoliza, fila.ID); err != nil {
			return nil, err
		}
	}

	// Eventos de outbox de lo que cambia. Si cambia la póliza, cambian
	// también las fichas de todos sus intervinientes, que la listan.
	if polizaCambia {
		if err := l.encolar(ctx, q, agregadoPoliza, fila.ID); err != nil {
			return nil, err
		}
	}
	for id, cambia := range clientesCambian {
		if cambia || polizaCambia {
			if err := l.encolar(ctx, q, agregadoCliente, id); err != nil {
				return nil, err
			}
		}
	}
	return incs, nil
}

type interviniente struct {
	clienteID uuid.UUID
	rol       string
}

// sustituirIntervinientes deja en la póliza exactamente los intervinientes
// deseados, tocando solo los que cambian (la auditoría no registra nada si no
// hay cambios). Los clientes que dejan de intervenir se añaden a cambian,
// porque su ficha deja de listar la póliza.
func sustituirIntervinientes(ctx context.Context, q *pgdb.Queries, polizaID uuid.UUID,
	deseados map[interviniente]bool, cambian map[uuid.UUID]bool) (bool, error) {
	actuales, err := q.ListIntervinientesPoliza(ctx, polizaID)
	if err != nil {
		return false, fmt.Errorf("listar intervinientes: %w", err)
	}

	hayCambios := false
	existentes := map[interviniente]bool{}
	for _, a := range actuales {
		it := interviniente{clienteID: a.ClienteID, rol: a.Rol}
		existentes[it] = true
		if deseados[it] {
			continue
		}
		if err := q.DeleteInterviniente(ctx, pgdb.DeleteIntervinienteParams{
			PolizaID: polizaID, ClienteID: a.ClienteID, Rol: a.Rol,
		}); err != nil {
			return false, fmt.Errorf("quitar interviniente: %w", err)
		}
		hayCambios = true
		cambian[a.ClienteID] = true
	}
	for it := range deseados {
		if existentes[it] {
			continue
		}
		if err := q.UpsertInterviniente(ctx, pgdb.UpsertIntervinienteParams{
			PolizaID: polizaID, ClienteID: it.clienteID, Rol: it.rol,
		}); err != nil {
			return false, fmt.Errorf("añadir interviniente: %w", err)
		}
		hayCambios = true
	}
	return hayCambios, nil
}

// guardarCliente da de alta o actualiza un cliente y sus contactos. Si llega
// con un nombre muy distinto del guardado (domain.NombreMuyDistinto), conserva
// el guardado y devuelve el aviso NOMBRE_DISCREPANTE (HU2).
func (l *lote) guardarCliente(ctx context.Context, q *pgdb.Queries, c domain.Cliente) (uuid.UUID, bool, []ports.EIACRecordError, error) {
	var avisos []ports.EIACRecordError

	anterior, err := q.GetClienteByDocumento(ctx, c.Documento.Numero)
	existe := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil, fmt.Errorf("buscar cliente: %w", err)
	}

	nombre, ap1, ap2 := c.Nombre, c.Apellido1, c.Apellido2
	if existe {
		guardado := domain.Cliente{Nombre: anterior.Nombre, Apellido1: anterior.Apellido1.String, Apellido2: anterior.Apellido2.String}
		if domain.NombreMuyDistinto(guardado, c) {
			avisos = append(avisos, ports.EIACRecordError{
				Severidad: ports.SeveridadAviso,
				Codigo:    domain.CodigoNombreDiscrepante,
				Mensaje: fmt.Sprintf("el cliente %s llega como %q y consta como %q: se conserva el nombre guardado",
					c.Documento.Numero, nombreCompleto(c), nombreCompleto(guardado)),
			})
			nombre, ap1, ap2 = guardado.Nombre, guardado.Apellido1, guardado.Apellido2
		}
	}

	fila, err := q.UpsertCliente(ctx, pgdb.UpsertClienteParams{
		TipoDocumento:   string(c.Documento.Tipo),
		Documento:       c.Documento.Numero,
		TipoPersona:     string(c.TipoPersona),
		Nombre:          nombre,
		Apellido1:       texto(ap1),
		Apellido2:       texto(ap2),
		FechaNacimiento: fecha(c.FechaNacimiento),
	})
	if err != nil {
		return uuid.Nil, false, nil, fmt.Errorf("guardar cliente %s: %w", c.Documento.Numero, err)
	}
	cambia := fila.Insertado || !fila.ActualizadoEn.Time.Equal(anterior.ActualizadoEn.Time)

	for _, ct := range c.Contactos {
		if ct.Principal {
			if err := q.ClearContactoPrincipal(ctx, pgdb.ClearContactoPrincipalParams{
				ClienteID: fila.ID, Tipo: string(ct.Tipo), Valor: ct.Valor,
			}); err != nil {
				return uuid.Nil, false, nil, fmt.Errorf("desmarcar contacto principal: %w", err)
			}
		}
		ctFila, err := q.UpsertContactoCliente(ctx, pgdb.UpsertContactoClienteParams{
			ClienteID:       fila.ID,
			Tipo:            string(ct.Tipo),
			Valor:           ct.Valor,
			Principal:       ct.Principal,
			OrigenFicheroID: uuid.NullUUID{UUID: l.ficheroID, Valid: true},
		})
		if err != nil {
			return uuid.Nil, false, nil, fmt.Errorf("guardar contacto: %w", err)
		}
		cambia = cambia || ctFila.Insertado
	}
	return fila.ID, cambia, avisos, nil
}

func (l *lote) compania(ctx context.Context, q *pgdb.Queries, dgs string) (uuid.UUID, bool, error) {
	if id, ok := l.companias[dgs]; ok {
		return id, true, nil
	}
	c, err := q.GetCompaniaByCodigoDGS(ctx, dgs)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("buscar compañía %s: %w", dgs, err)
	}
	l.companias[dgs] = c.ID
	return c.ID, true, nil
}

func (l *lote) ramo(ctx context.Context, q *pgdb.Queries, codigo string) (int16, bool, error) {
	if id, ok := l.ramos[codigo]; ok {
		return id, true, nil
	}
	r, err := q.GetRamoByCodigo(ctx, codigo)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("buscar ramo %s: %w", codigo, err)
	}
	l.ramos[codigo] = r.ID
	return r.ID, true, nil
}

// encolar añade un evento UPSERT a la outbox, salvo que el lote ya lo tenga.
func (l *lote) encolar(ctx context.Context, q *pgdb.Queries, agregado string, id uuid.UUID) error {
	e := evento{agregado: agregado, id: id}
	if l.encolados[e] || l.nuevos[e] {
		return nil
	}
	l.nuevos[e] = true
	if _, err := q.EnqueueOutbox(ctx, pgdb.EnqueueOutboxParams{
		Agregado: agregado, AgregadoID: id, Evento: eventoUpsert,
	}); err != nil {
		return fmt.Errorf("encolar %s %s: %w", agregado, id, err)
	}
	return nil
}

// --- conversiones dominio → BD ---------------------------------------------

func texto(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

func fecha(t *time.Time) pgtype.Date {
	if t == nil || t.IsZero() {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: *t, Valid: true}
}

// importe convierte céntimos en NUMERIC(12,2).
func importe(i *domain.Importe) pgtype.Numeric {
	if i == nil {
		return pgtype.Numeric{}
	}
	return pgtype.Numeric{Int: big.NewInt(int64(*i)), Exp: -2, Valid: true}
}

func recortar(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func nombreCompleto(c domain.Cliente) string {
	n := c.Nombre
	for _, ap := range []string{c.Apellido1, c.Apellido2} {
		if ap != "" {
			n += " " + ap
		}
	}
	return n
}

func tieneErrores(incs []ports.EIACRecordError) bool {
	for _, i := range incs {
		if i.Severidad == ports.SeveridadError {
			return true
		}
	}
	return false
}

func errorRegistro(codigo, format string, args ...any) []ports.EIACRecordError {
	return []ports.EIACRecordError{{
		Severidad: ports.SeveridadError,
		Codigo:    codigo,
		Mensaje:   fmt.Sprintf(format, args...),
	}}
}

// infra envuelve un fallo de base de datos como ports.ErrInfraestructura.
func infra(err error, format string, args ...any) error {
	return fmt.Errorf("%w: %s: %w", ports.ErrInfraestructura, fmt.Sprintf(format, args...), err)
}
