package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
	"github.com/jocirugeda/CorreduCloud/internal/render"
)

// ErrAgendaVacia detiene una sincronización sin personas que borraría
// tarjetas: casi siempre es una base de datos equivocada o vacía.
var ErrAgendaVacia = errors.New("la agenda no tiene personas: no se sincroniza para no vaciar la libreta")

// ErrBorradoMasivoContactos detiene una sincronización que borraría más de
// la mitad de las tarjetas de CorreduCloud (y al menos
// MinBorradoMasivoContactos).
var ErrBorradoMasivoContactos = errors.New("la sincronización borraría más de la mitad de las tarjetas de la libreta: no se sincroniza sin -forzar")

// MinBorradoMasivoContactos es el mínimo de tarjetas a borrar para aplicar
// ErrBorradoMasivoContactos: más bajo que el de la réplica, porque una
// libreta pequeña también es valiosa.
const MinBorradoMasivoContactos = 5

// SincronizadorContactos mantiene la libreta CardDAV de Nextcloud al día con
// la agenda de contactos (F6): una tarjeta por persona que interviene en
// alguna póliza, agrupadas por tomador.
//
// Solo toca tarjetas propias (UID con render.PrefijoUID): sube las que
// faltan o han cambiado (según su huella) y borra las de personas que ya no
// están. Las tarjetas que el usuario cree en la libreta se conservan.
type SincronizadorContactos struct {
	Repo   ports.AgendaRepo
	Agenda ports.AgendaContactos
	Log    *slog.Logger // nil: slog.Default()
	// Forzar sube todas las tarjetas aunque no hayan cambiado y permite
	// borrados masivos.
	Forzar bool
}

// ResumenContactos resume una sincronización.
type ResumenContactos struct {
	Personas, Subidas, Iguales, Borradas, Fallidas int
}

func (s *SincronizadorContactos) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

// Sincronizar lleva la agenda a la libreta. Un fallo en una tarjeta no
// detiene las demás: se cuenta y se devuelve al final.
func (s *SincronizadorContactos) Sincronizar(ctx context.Context) (ResumenContactos, error) {
	var res ResumenContactos
	personas, err := s.Repo.Agenda(ctx)
	if err != nil {
		return res, fmt.Errorf("agenda de contactos: %w", err)
	}
	res.Personas = len(personas)
	tarjetas := render.TarjetasAgenda(personas)

	if err := s.Agenda.AsegurarLibreta(ctx); err != nil {
		return res, err
	}
	remotas, err := s.Agenda.ListarTarjetas(ctx)
	if err != nil {
		return res, err
	}
	propias := map[string]ports.TarjetaRemota{} // UID → tarjeta
	var sobran []ports.TarjetaRemota
	total := 0
	for _, r := range remotas {
		if !strings.HasPrefix(r.UID, render.PrefijoUID) {
			continue // del usuario: no se toca
		}
		total++
		if _, dup := propias[r.UID]; dup {
			sobran = append(sobran, r) // copia con el mismo UID
			continue
		}
		propias[r.UID] = r
	}
	deseadas := make(map[string]bool, len(tarjetas))
	for _, t := range tarjetas {
		deseadas[t.UID] = true
	}
	for uid, r := range propias {
		if !deseadas[uid] {
			sobran = append(sobran, r)
		}
	}
	if !s.Forzar {
		if len(tarjetas) == 0 && len(sobran) > 0 {
			return res, ErrAgendaVacia
		}
		if n := len(sobran); n >= MinBorradoMasivoContactos && 2*n > total {
			return res, fmt.Errorf("%w (%d de %d)", ErrBorradoMasivoContactos, n, total)
		}
	}

	var errs []error
	fallo := func(que string, err error) {
		res.Fallidas++
		errs = append(errs, fmt.Errorf("%s: %w", que, err))
		s.log().WarnContext(ctx, "no se pudo sincronizar una tarjeta", "libreta", s.Agenda.Nombre(), "tarjeta", que, "error", err)
	}
	for _, t := range tarjetas {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		r, existe := propias[t.UID]
		if existe && r.Huella == t.Huella && !s.Forzar {
			res.Iguales++
			continue
		}
		if err := s.Agenda.GuardarTarjeta(ctx, r.Href, t.UID, t.VCard); err != nil {
			fallo(t.UID, err)
			continue
		}
		res.Subidas++
	}
	for _, r := range sobran {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		if err := s.Agenda.BorrarTarjeta(ctx, r.Href); err != nil {
			fallo(r.Href, err)
			continue
		}
		res.Borradas++
	}
	return res, errors.Join(errs...)
}
