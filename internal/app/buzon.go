package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Subcarpetas del buzón EIAC_INBOX (ADR 0002): los ficheros llegan a la raíz
// y, tras procesarlos, se mueven a procesados/AAAA-MM/ o a rechazados/.
//
// Solo los .xml se procesan como EIAC. El resto son posibles adjuntos de los
// mensajes de siniestro (V07.1): esperan en la raíz hasta que un XML los
// referencia (entonces se archivan con él en procesados/AAAA-MM/) o hasta que
// pasan EsperaAdjuntos sin que ninguno lo haga (entonces van a rechazados/).
const (
	DirProcesados = "procesados"
	DirRechazados = "rechazados"
)

// EsperaPorDefecto es la antigüedad mínima de un fichero para procesarlo:
// así no se lee uno que aún se está copiando al buzón.
const EsperaPorDefecto = 10 * time.Second

// EsperaAdjuntosPorDefecto es cuánto espera en el buzón un fichero que no es
// XML a que llegue el mensaje que lo adjunta.
const EsperaAdjuntosPorDefecto = 7 * 24 * time.Hour

// Buzon procesa los ficheros que llegan a un directorio de entrada.
type Buzon struct {
	Ingesta *Ingesta
	Dir     string
	Espera  time.Duration // 0: EsperaPorDefecto; negativo: sin espera
	// EsperaAdjuntos: 0 = EsperaAdjuntosPorDefecto.
	EsperaAdjuntos time.Duration
	Ahora          func() time.Time // nil: time.Now
}

// ResumenBuzon cuenta lo ocurrido en una pasada.
type ResumenBuzon struct {
	Procesados, Rechazados, Pendientes int
}

// ProcesarUnaVez recorre la raíz del buzón y procesa cada fichero listo.
// Los que fallan por infraestructura se quedan en el buzón para la siguiente
// pasada; el error devuelto agrupa esos fallos.
func (b *Buzon) ProcesarUnaVez(ctx context.Context) (ResumenBuzon, error) {
	var res ResumenBuzon
	entradas, err := os.ReadDir(b.Dir)
	if err != nil {
		return res, fmt.Errorf("leer buzón %s: %w", b.Dir, err)
	}

	var fallos []error
	adjuntos := map[string]bool{} // copiados al vault en esta pasada
	for _, e := range entradas {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		if !e.Type().IsRegular() || ignorar(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			fallos = append(fallos, fmt.Errorf("%s: %w", e.Name(), err))
			continue
		}
		path := filepath.Join(b.Dir, e.Name())
		if !esXML(e.Name()) {
			// Posible adjunto: se archiva cuando lo usa un XML o caduca.
			if b.ahora().Sub(info.ModTime()) >= b.esperaAdjuntos() {
				b.Ingesta.log().WarnContext(ctx, "fichero sin XML que lo adjunte", "fichero", e.Name())
				if err := b.mover(path, DirRechazados); err != nil {
					fallos = append(fallos, err)
				}
				res.Rechazados++
			}
			continue
		}
		if b.ahora().Sub(info.ModTime()) < b.espera() {
			res.Pendientes++ // aún se está copiando
			continue
		}

		r, err := b.Ingesta.IngestFile(ctx, path)
		switch {
		case errors.Is(err, ErrNoEIAC):
			b.Ingesta.log().WarnContext(ctx, "fichero no EIAC", "fichero", e.Name(), "error", err)
			err = b.mover(path, DirRechazados)
			res.Rechazados++
		case err != nil:
			fallos = append(fallos, err)
			res.Pendientes++
			continue
		case r.Rechazado():
			err = b.mover(path, DirRechazados)
			res.Rechazados++
		default:
			err = b.mover(path, b.dirProcesados())
			res.Procesados++
		}
		for _, a := range r.Adjuntos {
			adjuntos[a] = true
		}
		if err != nil {
			fallos = append(fallos, err)
		}
	}

	// Los adjuntos se archivan al final: varios mensajes pueden usar el mismo.
	for a := range adjuntos {
		if err := b.mover(a, b.dirProcesados()); err != nil && !errors.Is(err, os.ErrNotExist) {
			fallos = append(fallos, err)
		}
	}
	return res, errors.Join(fallos...)
}

// Vigilar procesa el buzón cada intervalo hasta que se cancela ctx.
func (b *Buzon) Vigilar(ctx context.Context, intervalo time.Duration) error {
	t := time.NewTicker(intervalo)
	defer t.Stop()
	for {
		if res, err := b.ProcesarUnaVez(ctx); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			b.Ingesta.log().ErrorContext(ctx, "pasada del buzón con errores", "error", err,
				"procesados", res.Procesados, "rechazados", res.Rechazados, "pendientes", res.Pendientes)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// mover lleva el fichero a una subcarpeta del buzón sin sobrescribir otro
// con el mismo nombre.
func (b *Buzon) mover(path, sub string) error {
	destino := filepath.Join(b.Dir, sub)
	if err := os.MkdirAll(destino, 0o750); err != nil {
		return fmt.Errorf("crear %s: %w", destino, err)
	}
	nombre := filepath.Base(path)
	final := filepath.Join(destino, nombre)
	for i := 1; ; i++ {
		if _, err := os.Lstat(final); errors.Is(err, os.ErrNotExist) {
			break
		}
		ext := filepath.Ext(nombre)
		final = filepath.Join(destino, fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(nombre, ext), i, ext))
	}
	if err := os.Rename(path, final); err != nil {
		return fmt.Errorf("mover %s a %s: %w", nombre, destino, err)
	}
	return nil
}

func (b *Buzon) dirProcesados() string {
	return filepath.Join(DirProcesados, b.ahora().Format("2006-01"))
}

func esXML(nombre string) bool {
	return strings.EqualFold(filepath.Ext(nombre), ".xml")
}

// ignorar descarta ocultos y temporales de subidas en curso.
func ignorar(nombre string) bool {
	return strings.HasPrefix(nombre, ".") ||
		strings.HasSuffix(nombre, ".part") ||
		strings.HasSuffix(nombre, ".tmp") ||
		strings.HasSuffix(nombre, "~")
}

func (b *Buzon) espera() time.Duration {
	if b.Espera == 0 {
		return EsperaPorDefecto
	}
	return b.Espera
}

func (b *Buzon) esperaAdjuntos() time.Duration {
	if b.EsperaAdjuntos == 0 {
		return EsperaAdjuntosPorDefecto
	}
	return b.EsperaAdjuntos
}

func (b *Buzon) ahora() time.Time {
	if b.Ahora != nil {
		return b.Ahora()
	}
	return time.Now()
}
