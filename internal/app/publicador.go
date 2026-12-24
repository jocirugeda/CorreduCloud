package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
	"github.com/jocirugeda/CorreduCloud/internal/render"
)

// Valores por defecto del publicador.
const (
	LotePorDefecto  = 100
	PlazoPorDefecto = 5 * time.Minute
)

// Publicador consume la outbox y mantiene el vault de Obsidian (ADR 0002,
// PENDIENTES 3.7): una nota por cliente, póliza, recibo, siniestro e informe
// de ingesta, con sus carpetas.
//
// Cada evento regenera la nota de su agregado y las que muestran sus datos:
// un recibo o un siniestro regeneran también su póliza, y una póliza las
// fichas de sus intervinientes. Si el contenido no cambia, el fichero no se
// toca. Si cambia el nombre de una carpeta (p. ej. el del cliente), se
// renombra la carpeta y se encolan las notas que enlazan a la renombrada.
type Publicador struct {
	Repo  ports.PublicacionRepo
	Vault ports.VaultNotas
	Lote  int           // eventos por pasada; 0: LotePorDefecto
	Plazo time.Duration // reserva de los eventos; 0: PlazoPorDefecto
	Log   *slog.Logger  // nil: slog.Default()
	// TrasPublicar, si no es nil, publica el vault en un segundo canal (la
	// réplica en Nextcloud, ADR 0003). Vigilar la llama al arrancar y cada vez
	// que, tras publicar algo, la outbox queda vacía; si falla, lo reintenta
	// tras ReintentoReplica, doblando la espera en cada fallo seguido hasta
	// ReintentoReplicaMax (credenciales malas: sin martillear el servidor).
	TrasPublicar func(context.Context) error
}

// ReintentoReplica es la espera tras el primer fallo de TrasPublicar; se
// dobla con cada fallo seguido hasta ReintentoReplicaMax.
const (
	ReintentoReplica    = time.Minute
	ReintentoReplicaMax = 30 * time.Minute
)

// ResumenPublicacion cuenta lo ocurrido en una pasada.
type ResumenPublicacion struct {
	Eventos, Publicados, Fallidos int
}

// ProcesarUnaVez reserva un lote de eventos y los publica. Un evento que
// falla se aplaza con backoff y no detiene el resto; el error devuelto es
// solo el de la propia outbox.
func (p *Publicador) ProcesarUnaVez(ctx context.Context) (ResumenPublicacion, error) {
	var res ResumenPublicacion
	evs, err := p.Repo.ReservarEventos(ctx, p.lote(), p.plazo())
	if err != nil {
		return res, err
	}
	s := &pasada{p: p, hechos: map[clave]bool{}, movidas: map[string]string{}, anios: map[int]bool{},
		fichas: map[uuid.UUID]*ports.FichaClienteVault{}}
	for _, ev := range evs {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		res.Eventos++
		if err := s.publicar(ctx, ev); err != nil {
			res.Fallidos++
			p.log().WarnContext(ctx, "no se pudo publicar el evento", "evento", ev.ID,
				"agregado", ev.Agregado, "id", ev.AgregadoID, "intentos", ev.Intentos+1, "error", err)
			if err := p.Repo.MarcarFallido(ctx, ev.ID, err.Error()); err != nil {
				return res, err
			}
			continue
		}
		if err := p.Repo.MarcarPublicado(ctx, ev.ID); err != nil {
			return res, err
		}
		res.Publicados++
	}
	return res, nil
}

// Vaciar repite pasadas hasta que no quedan eventos listos (los fallidos se
// aplazan, así que termina). Para el subcomando worker -una-vez y los tests.
func (p *Publicador) Vaciar(ctx context.Context) (ResumenPublicacion, error) {
	var total ResumenPublicacion
	for {
		res, err := p.ProcesarUnaVez(ctx)
		total.Eventos += res.Eventos
		total.Publicados += res.Publicados
		total.Fallidos += res.Fallidos
		if err != nil || res.Eventos == 0 {
			return total, err
		}
	}
}

// Vigilar publica hasta que se cancela ctx. Tras una pasada con el lote
// lleno sigue sin esperar; si no, espera intervalo.
func (p *Publicador) Vigilar(ctx context.Context, intervalo time.Duration) error {
	replicaPendiente := p.TrasPublicar != nil // réplica inicial al arrancar
	var ultimoFallo time.Time
	var espera time.Duration // 0 tras un éxito
	for {
		res, err := p.ProcesarUnaVez(ctx)
		if ctx.Err() != nil {
			return nil //nolint:nilerr // cancelado: parada ordenada, no un error
		}
		if err != nil {
			p.log().ErrorContext(ctx, "pasada del publicador con errores", "error", err)
		} else if res.Eventos > 0 {
			p.log().InfoContext(ctx, "pasada del publicador", "eventos", res.Eventos,
				"publicados", res.Publicados, "fallidos", res.Fallidos)
		}
		replicaPendiente = replicaPendiente || (p.TrasPublicar != nil && res.Publicados > 0)
		if err == nil && res.Eventos >= p.lote() {
			continue
		}
		if replicaPendiente && time.Since(ultimoFallo) >= espera {
			if err := p.TrasPublicar(ctx); err != nil {
				if ctx.Err() != nil {
					return nil //nolint:nilerr // cancelado: parada ordenada, no un error
				}
				ultimoFallo = time.Now()
				espera = min(max(2*espera, ReintentoReplica), ReintentoReplicaMax)
				p.log().ErrorContext(ctx, "réplica del vault con errores: se reintentará",
					"error", err, "en", espera.String())
			} else {
				replicaPendiente = false
				espera = 0
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(intervalo):
		}
	}
}

// BootstrapVault crea la estructura del vault, los paneles y, si no existe
// .obsidian/, una configuración mínima. Solo sobrescribe un fichero fijo que
// es una versión anterior sin editar (render.EstaticosAnteriores). Devuelve
// los ficheros escritos.
func BootstrapVault(ctx context.Context, v ports.VaultNotas) ([]string, error) {
	for _, c := range []string{render.CarpetaClientes, render.CarpetaPaneles, render.CarpetaInformes, render.CarpetaAdjuntos} {
		if err := v.AsegurarCarpeta(ctx, c); err != nil {
			return nil, err
		}
	}
	conConfig, err := v.Existe(ctx, render.CarpetaConfiguracion)
	if err != nil {
		return nil, err
	}
	fijos, err := render.Estaticos()
	if err != nil {
		return nil, err
	}
	var escritos []string
	for _, f := range fijos {
		if conConfig && strings.HasPrefix(f.Path, render.CarpetaConfiguracion+"/") {
			continue // la configuración existente es de los usuarios
		}
		ok, err := v.EscribirSiNoExiste(ctx, f.Path, f.Contenido)
		if err != nil {
			return escritos, err
		}
		if !ok && len(render.EstaticosAnteriores[f.Path]) > 0 {
			// Una versión anterior sin editar se pone al día.
			if ok, err = v.SustituirSiCoincide(ctx, f.Path, f.Contenido, render.EstaticosAnteriores[f.Path]); err != nil {
				return escritos, err
			}
		}
		if ok {
			escritos = append(escritos, f.Path)
		}
	}
	return escritos, v.ComprobarEscritura(ctx)
}

func (p *Publicador) lote() int {
	if p.Lote > 0 {
		return p.Lote
	}
	return LotePorDefecto
}

func (p *Publicador) plazo() time.Duration {
	if p.Plazo > 0 {
		return p.Plazo
	}
	return PlazoPorDefecto
}

func (p *Publicador) log() *slog.Logger {
	if p.Log != nil {
		return p.Log
	}
	return slog.Default()
}

type clave struct {
	agregado string
	id       uuid.UUID
}

// pasada es el estado de una pasada: las notas ya regeneradas (los datos
// se leen después de reservar los eventos, así que no hace falta repetirlas)
// y las carpetas movidas.
type pasada struct {
	p       *Publicador
	hechos  map[clave]bool
	movidas map[string]string                      // carpeta anterior → nueva
	anios   map[int]bool                           // ejercicios con los paneles DGSFP ya comprobados
	fichas  map[uuid.UUID]*ports.FichaClienteVault // fichas ya escritas en la pasada
}

func (s *pasada) publicar(ctx context.Context, ev ports.EventoOutbox) error {
	if ev.Evento == ports.EventoDelete {
		return s.retirar(ctx, ev.Agregado, ev.AgregadoID)
	}
	var err error
	switch ev.Agregado {
	case ports.AgregadoCliente:
		err = s.clienteYRelacionados(ctx, ev.AgregadoID)
	case ports.AgregadoPoliza:
		err = s.poliza(ctx, ev.AgregadoID)
	case ports.AgregadoRecibo:
		err = s.recibo(ctx, ev.AgregadoID)
	case ports.AgregadoSiniestro:
		err = s.siniestro(ctx, ev.AgregadoID)
	case ports.AgregadoFichero:
		err = s.informe(ctx, ev.AgregadoID)
	case ports.AgregadoCompania:
		err = s.compania(ctx, ev.AgregadoID)
	default:
		return fmt.Errorf("agregado desconocido %q", ev.Agregado)
	}
	if errors.Is(err, ports.ErrNoEncontrado) {
		// Ya no existe: se retira su nota, si la tenía.
		s.p.log().InfoContext(ctx, "agregado inexistente: se retira su nota",
			"agregado", ev.Agregado, "id", ev.AgregadoID)
		return s.retirar(ctx, ev.Agregado, ev.AgregadoID)
	}
	return err
}

// clienteYRelacionados regenera la ficha de un cliente que ha cambiado y las
// de las personas relacionadas con él (F6), que muestran sus contactos
// principales. Solo un nivel: las de los relacionados de estos no cambian.
func (s *pasada) clienteYRelacionados(ctx context.Context, id uuid.UUID) error {
	f, err := s.fichaCliente(ctx, id)
	if err != nil {
		return err
	}
	// Las fichas de las personas relacionadas muestran los datos de contacto
	// de este cliente: se refrescan. Si alguna falla, el evento falla y se
	// reintenta (las ya escritas no se reescriben: no han cambiado). Con
	// demasiadas (p. ej. el tomador de una colectiva grande) no se baja en
	// cascada: cada una se refresca con los eventos de sus pólizas.
	if len(f.Relacionados) > MaxCascadaRelacionados {
		s.p.log().WarnContext(ctx, "demasiadas personas relacionadas: no se refrescan sus fichas en cascada",
			"cliente", id, "relacionados", len(f.Relacionados), "max", MaxCascadaRelacionados)
		return nil
	}
	var errs []error
	for _, r := range f.Relacionados {
		if _, err := s.fichaCliente(ctx, r.Cliente.ID); err != nil {
			errs = append(errs, fmt.Errorf("ficha de la persona relacionada %s: %w", r.Cliente.Documento, err))
		}
	}
	return errors.Join(errs...)
}

// MaxCascadaRelacionados limita las fichas relacionadas que regenera un
// evento CLIENTE.
const MaxCascadaRelacionados = 200

func (s *pasada) cliente(ctx context.Context, id uuid.UUID) error {
	_, err := s.fichaCliente(ctx, id)
	return err
}

// fichaCliente escribe la ficha de un cliente (una vez por pasada) y la
// devuelve.
func (s *pasada) fichaCliente(ctx context.Context, id uuid.UUID) (*ports.FichaClienteVault, error) {
	if f, ok := s.fichas[id]; ok {
		return f, nil
	}
	f, err := s.p.Repo.FichaCliente(ctx, id)
	if err != nil {
		return nil, err
	}
	carpeta, err := s.carpetaCliente(ctx, f.Cliente)
	if err != nil {
		return nil, err
	}
	nota, err := render.Cliente(f)
	if err != nil {
		return nil, err
	}
	err = s.escribir(ctx, render.RutaNotaCarpeta(carpeta), nota, ports.NotaAGuardar{
		Agregado: ports.AgregadoCliente, AgregadoID: id, Tipo: ports.DocumentoFicha, ClienteID: &id,
	})
	if err != nil {
		return nil, err
	}
	if err := s.p.Vault.AsegurarCarpeta(ctx, carpeta+"/"+render.SubcarpetaDocumentacion); err != nil {
		return nil, err
	}
	s.fichas[id] = &f
	return &f, nil
}

func (s *pasada) poliza(ctx context.Context, id uuid.UUID) error {
	k := clave{ports.AgregadoPoliza, id}
	if s.hechos[k] {
		return nil
	}
	n, err := s.p.Repo.Poliza(ctx, id)
	if err != nil {
		return err
	}
	carpeta, err := s.carpetaPoliza(ctx, n.Poliza)
	if err != nil {
		return err
	}
	nota, err := render.Poliza(n)
	if err != nil {
		return err
	}
	err = s.escribir(ctx, render.RutaNotaCarpeta(carpeta), nota, ports.NotaAGuardar{
		Agregado: ports.AgregadoPoliza, AgregadoID: id, Tipo: ports.DocumentoFicha, PolizaID: &id,
	})
	if err != nil {
		return err
	}
	// Los recibos de cada ejercicio, en su nota (ADR 0009).
	anuales, err := render.RecibosAnuales(n, carpeta)
	if err != nil {
		return err
	}
	err = s.escribirPartes(ctx, anuales, ports.NotaAGuardar{
		Agregado: ports.AgregadoPoliza, AgregadoID: id, Tipo: ports.DocumentoRecibo, PolizaID: &id,
	})
	if err != nil {
		return err
	}
	if err := s.p.Vault.AsegurarCarpeta(ctx, carpeta+"/"+render.SubcarpetaDocumentos); err != nil {
		return err
	}
	s.hechos[k] = true

	// La nota de su compañía la lista en el desglose por ramos.
	if err := s.compania(ctx, n.Poliza.CompaniaID); err != nil {
		return fmt.Errorf("nota de la compañía %s: %w", n.Poliza.CompaniaDGS, err)
	}

	// Las fichas de los intervinientes listan la póliza.
	for _, i := range n.Poliza.Intervinientes {
		if err := s.cliente(ctx, i.Cliente.ID); err != nil {
			return fmt.Errorf("ficha del %s %s: %w", strings.ToLower(i.Rol), i.Cliente.Documento, err)
		}
	}
	return nil
}

// compania regenera la nota de una compañía (una vez por pasada): su cartera
// desglosada por ramos. Sin pólizas, se retira.
func (s *pasada) compania(ctx context.Context, id uuid.UUID) error {
	k := clave{ports.AgregadoCompania, id}
	if s.hechos[k] {
		return nil
	}
	n, err := s.p.Repo.Compania(ctx, id)
	if err != nil {
		return err
	}
	if len(n.Polizas) == 0 {
		s.hechos[k] = true
		return s.retirar(ctx, ports.AgregadoCompania, id)
	}
	nota, err := render.Compania(n)
	if err != nil {
		return err
	}
	reg := ports.NotaAGuardar{Agregado: ports.AgregadoCompania, AgregadoID: id, Tipo: ports.DocumentoFicha}
	if err := s.escribir(ctx, render.RutaCompania(n.Compania), nota, reg); err != nil {
		return err
	}
	// Las pólizas de cada ramo, en su nota (ADR 0009).
	ramos, err := render.RamosCompania(n)
	if err != nil {
		return err
	}
	if err := s.escribirPartes(ctx, ramos, reg); err != nil {
		return err
	}
	s.hechos[k] = true
	return nil
}

func (s *pasada) recibo(ctx context.Context, id uuid.UUID) error {
	k := clave{ports.AgregadoRecibo, id}
	if s.hechos[k] {
		return nil
	}
	r, err := s.p.Repo.Recibo(ctx, id)
	if err != nil {
		return err
	}
	carpeta, err := s.carpetaPoliza(ctx, r.Poliza)
	if err != nil {
		return err
	}
	nota, err := render.Recibo(r)
	if err != nil {
		return err
	}
	polizaID := r.Poliza.ID
	err = s.escribir(ctx, render.RutaRecibo(carpeta, r), nota, ports.NotaAGuardar{
		Agregado: ports.AgregadoRecibo, AgregadoID: id, Tipo: ports.DocumentoRecibo, PolizaID: &polizaID,
	})
	if err != nil {
		return err
	}
	s.hechos[k] = true
	s.panelesDGSFP(ctx, r.FechaEfecto.Year())
	return s.poliza(ctx, polizaID) // la póliza y la ficha del tomador listan el recibo
}

// Ejercicios con paneles DGSFP propios: de PrimerEjercicioDGSFP al año que
// viene. Una fecha de efecto fuera (una errata) no crea carpetas.
const PrimerEjercicioDGSFP = 1990

// panelesDGSFP escribe, si no existen, los paneles DGSFP del ejercicio de
// un recibo (render.PanelesDGSFPAnio): uno por cada año con recibos. Son un
// extra: un fallo se registra y no impide publicar el recibo, su póliza ni
// las fichas (se reintenta con el siguiente recibo de ese año).
func (s *pasada) panelesDGSFP(ctx context.Context, anio int) {
	if s.anios[anio] {
		return
	}
	s.anios[anio] = true // una vez por pasada, también si falla
	if anio < PrimerEjercicioDGSFP || anio > time.Now().Year()+1 {
		s.p.log().WarnContext(ctx, "recibo con un ejercicio fuera de rango: sin paneles DGSFP", "ejercicio", anio)
		return
	}
	ficheros, err := render.PanelesDGSFPAnio(anio)
	if err != nil {
		s.p.log().ErrorContext(ctx, "no se pudieron generar los paneles DGSFP", "ejercicio", anio, "error", err)
		return
	}
	for _, f := range ficheros {
		escrito, err := s.p.Vault.EscribirSiNoExiste(ctx, f.Path, f.Contenido)
		if err != nil {
			s.p.log().WarnContext(ctx, "no se pudo escribir un panel DGSFP: se reintentará con el próximo recibo del ejercicio",
				"ejercicio", anio, "panel", f.Path, "error", err)
			return
		}
		if escrito {
			s.p.log().InfoContext(ctx, "panel DGSFP del ejercicio creado", "ejercicio", anio, "panel", f.Path)
		}
	}
}

func (s *pasada) siniestro(ctx context.Context, id uuid.UUID) error {
	k := clave{ports.AgregadoSiniestro, id}
	if s.hechos[k] {
		return nil
	}
	sv, err := s.p.Repo.Siniestro(ctx, id)
	if err != nil {
		return err
	}
	carpetaTomador, err := s.carpetaCliente(ctx, sv.Poliza.Tomador)
	if err != nil {
		return err
	}
	carpeta := render.CarpetaSiniestro(carpetaTomador, sv)
	if err := s.carpeta(ctx, ports.AgregadoSiniestro, id, sv.VaultCarpeta, carpeta); err != nil {
		return err
	}
	nota, err := render.Siniestro(sv)
	if err != nil {
		return err
	}
	reg := ports.NotaAGuardar{Agregado: ports.AgregadoSiniestro, AgregadoID: id, Tipo: ports.DocumentoFicha, SiniestroID: &id}
	if err := s.escribir(ctx, render.RutaNotaCarpeta(carpeta), nota, reg); err != nil {
		return err
	}
	// Cada movimiento y cada mensaje, en su nota (ADR 0009).
	partes, err := render.PartesSiniestro(sv, carpeta)
	if err != nil {
		return err
	}
	if err := s.escribirPartes(ctx, partes, reg); err != nil {
		return err
	}
	s.hechos[k] = true
	return s.poliza(ctx, sv.Poliza.ID) // la póliza y la ficha del tomador listan el siniestro
}

func (s *pasada) informe(ctx context.Context, id uuid.UUID) error {
	i, err := s.p.Repo.Informe(ctx, id)
	if err != nil {
		return err
	}
	nota, err := render.Informe(i)
	if err != nil {
		return err
	}
	return s.escribir(ctx, render.RutaInforme(i), nota, ports.NotaAGuardar{
		Agregado: ports.AgregadoFichero, AgregadoID: id, Tipo: ports.DocumentoInforme,
	})
}

// carpetaCliente devuelve la carpeta del cliente y la mueve si su nombre ha
// cambiado.
func (s *pasada) carpetaCliente(ctx context.Context, c ports.ClienteVault) (string, error) {
	nueva := render.CarpetaCliente(c)
	return nueva, s.carpeta(ctx, ports.AgregadoCliente, c.ID, c.VaultCarpeta, nueva)
}

// carpetaPoliza devuelve la carpeta de la póliza, dentro de la del tomador,
// y la mueve si ha cambiado su nombre o su tomador.
func (s *pasada) carpetaPoliza(ctx context.Context, p ports.PolizaVault) (string, error) {
	carpetaTomador, err := s.carpetaCliente(ctx, p.Tomador)
	if err != nil {
		return "", err
	}
	nueva := render.CarpetaPoliza(carpetaTomador, p)
	return nueva, s.carpeta(ctx, ports.AgregadoPoliza, p.ID, p.VaultCarpeta, nueva)
}

// carpeta registra la carpeta de un agregado; si tenía otra, la mueve en el
// vault. anterior puede venir de datos leídos antes de mover en esta misma
// pasada una carpeta que la contiene: se corrige con las ya movidas.
func (s *pasada) carpeta(ctx context.Context, agregado string, id uuid.UUID, anterior, nueva string) error {
	anterior = s.actual(anterior)
	if anterior == nueva {
		return nil
	}
	if anterior != "" {
		movida, err := s.p.Vault.MoverCarpeta(ctx, anterior, nueva)
		if err != nil {
			return err
		}
		s.movidas[anterior] = nueva
		s.p.log().InfoContext(ctx, "carpeta renombrada en el vault", "agregado", agregado,
			"id", id, "anterior", anterior, "nueva", nueva, "existia", movida)
	}
	return s.p.Repo.FijarCarpeta(ctx, agregado, id, anterior, nueva)
}

// actual aplica a una ruta las carpetas movidas en la pasada.
func (s *pasada) actual(ruta string) string {
	for {
		cambiada := false
		for anterior, nueva := range s.movidas {
			if ruta == anterior || strings.HasPrefix(ruta, anterior+"/") {
				ruta = nueva + strings.TrimPrefix(ruta, anterior)
				cambiada = true
			}
		}
		if !cambiada {
			return ruta
		}
	}
}

// escribir publica la nota de un agregado en rel. Si antes estaba en otra
// ruta, retira la anterior. Solo registra la nota en la BD si cambia.
func (s *pasada) escribir(ctx context.Context, rel string, nota render.Nota, reg ports.NotaAGuardar) error {
	prev, ok, err := s.p.Repo.NotaPublicada(ctx, reg.Agregado, reg.AgregadoID, reg.Parte)
	if err != nil {
		return err
	}
	shaPublicado := ""
	if ok {
		prev.Path = s.actual(prev.Path)
		if prev.Path == rel {
			shaPublicado = prev.SHA256
		} else {
			copia, err := s.p.Vault.RetirarNota(ctx, prev.Path, prev.SHA256)
			if err != nil {
				return err
			}
			s.avisarCopia(ctx, prev.Path, copia)
		}
	}

	res, err := s.p.Vault.EscribirNota(ctx, rel, nota.Contenido, shaPublicado)
	if err != nil {
		return err
	}
	s.avisarCopia(ctx, rel, res.CopiaEditada)
	if ok && prev.Path == rel && prev.SHA256 == res.SHA256 {
		return nil // sin cambios
	}
	reg.Path, reg.SHA256, reg.Etiquetas = rel, res.SHA256, nota.Etiquetas
	return s.p.Repo.GuardarNota(ctx, reg)
}

// escribirPartes publica las notas parciales de un agregado y retira las que
// ya no le corresponden (p. ej. un ejercicio que se ha quedado sin recibos).
// reg da los datos comunes del registro; cada parte pone la suya.
func (s *pasada) escribirPartes(ctx context.Context, partes []render.NotaParcial, reg ports.NotaAGuardar) error {
	vigentes := make(map[string]bool, len(partes))
	for _, np := range partes {
		r := reg
		r.Parte = np.Parte
		if err := s.escribir(ctx, np.Ruta, np.Nota, r); err != nil {
			return fmt.Errorf("nota parcial %s: %w", np.Parte, err)
		}
		vigentes[np.Parte] = true
	}
	publicadas, err := s.p.Repo.PartesPublicadas(ctx, reg.Agregado, reg.AgregadoID)
	if err != nil {
		return err
	}
	for parte, prev := range publicadas {
		if vigentes[parte] {
			continue
		}
		if err := s.retirarNota(ctx, reg.Agregado, reg.AgregadoID, parte, prev); err != nil {
			return err
		}
	}
	return nil
}

// retirar retira la nota de un agregado y todas sus notas parciales.
func (s *pasada) retirar(ctx context.Context, agregado string, id uuid.UUID) error {
	partes, err := s.p.Repo.PartesPublicadas(ctx, agregado, id)
	if err != nil {
		return err
	}
	for parte, prev := range partes {
		if err := s.retirarNota(ctx, agregado, id, parte, prev); err != nil {
			return err
		}
	}
	prev, ok, err := s.p.Repo.NotaPublicada(ctx, agregado, id, "")
	if err != nil || !ok {
		return err
	}
	return s.retirarNota(ctx, agregado, id, "", prev)
}

func (s *pasada) retirarNota(ctx context.Context, agregado string, id uuid.UUID, parte string, prev ports.NotaPublicada) error {
	ruta := s.actual(prev.Path)
	copia, err := s.p.Vault.RetirarNota(ctx, ruta, prev.SHA256)
	if err != nil {
		return err
	}
	s.avisarCopia(ctx, ruta, copia)
	return s.p.Repo.BorrarNota(ctx, agregado, id, parte)
}

func (s *pasada) avisarCopia(ctx context.Context, nota, copia string) {
	if copia != "" {
		s.p.log().WarnContext(ctx, "nota generada editada por un usuario: se conserva su versión",
			"nota", nota, "copia", copia)
	}
}
