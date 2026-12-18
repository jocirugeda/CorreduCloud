package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
	"github.com/jocirugeda/CorreduCloud/internal/render"
)

type agendaRepoFalso struct{ personas []ports.PersonaAgenda }

func (r *agendaRepoFalso) Agenda(context.Context) ([]ports.PersonaAgenda, error) {
	return r.personas, nil
}

// libretaFalsa guarda las tarjetas por href.
type libretaFalsa struct {
	tarjetas map[string]string // href → vCard
	puts     int
	fallar   string // UID cuya subida falla
}

func (l *libretaFalsa) Nombre() string                        { return "falsa" }
func (l *libretaFalsa) AsegurarLibreta(context.Context) error { return nil }

func (l *libretaFalsa) ListarTarjetas(context.Context) ([]ports.TarjetaRemota, error) {
	var out []ports.TarjetaRemota
	for href, v := range l.tarjetas {
		t := ports.TarjetaRemota{Href: href}
		for _, ln := range strings.Split(strings.ReplaceAll(v, "\r\n ", ""), "\r\n") {
			if u, ok := strings.CutPrefix(ln, "UID:"); ok {
				t.UID = u
			}
			if h, ok := strings.CutPrefix(ln, render.PropiedadHuella+":"); ok {
				t.Huella = h
			}
		}
		out = append(out, t)
	}
	return out, nil
}

func (l *libretaFalsa) GuardarTarjeta(_ context.Context, href, uid, vcard string) error {
	if uid == l.fallar {
		return errors.New("servidor caído")
	}
	if href == "" {
		href = uid + ".vcf"
	}
	l.tarjetas[href] = vcard
	l.puts++
	return nil
}

func (l *libretaFalsa) BorrarTarjeta(_ context.Context, href string) error {
	delete(l.tarjetas, href)
	return nil
}

func personaAgenda(doc, rol string, poliza uuid.UUID) ports.PersonaAgenda {
	return ports.PersonaAgenda{
		Cliente:        ports.ClienteVault{ID: uuid.New(), TipoDocumento: "NIF", Documento: doc, TipoPersona: "F", Nombre: "N" + doc},
		Contactos:      []ports.ContactoVault{{Tipo: "MOVIL", Valor: "6" + doc[:8], Principal: rol == "TOMADOR"}},
		Intervenciones: []ports.IntervencionAgenda{{PolizaID: poliza, Numero: "P1", Compania: "C", Ramo: "R", Estado: "VIGENTE", Rol: rol}},
	}
}

func TestSincronizarContactos(t *testing.T) {
	ctx := context.Background()
	pol := uuid.New()
	repo := &agendaRepoFalso{personas: []ports.PersonaAgenda{
		personaAgenda("12345678Z", "TOMADOR", pol), personaAgenda("87654321X", "ASEGURADO", pol),
	}}
	lib := &libretaFalsa{tarjetas: map[string]string{"del-usuario.vcf": "BEGIN:VCARD\r\nUID:otro\r\nEND:VCARD\r\n"}}
	s := &SincronizadorContactos{Repo: repo, Agenda: lib}

	res, err := s.Sincronizar(ctx)
	if err != nil || res.Personas != 2 || res.Subidas != 2 || res.Borradas != 0 {
		t.Fatalf("primera: %+v, %v", res, err)
	}
	// Sin cambios no se sube nada.
	if res, err := s.Sincronizar(ctx); err != nil || res.Subidas != 0 || res.Iguales != 2 {
		t.Fatalf("sin cambios: %+v, %v", res, err)
	}
	// Un contacto nuevo cambia la tarjeta, que se sustituye en su href.
	repo.personas[1].Contactos = append(repo.personas[1].Contactos, ports.ContactoVault{Tipo: "EMAIL", Valor: "a@b.es"})
	if res, err := s.Sincronizar(ctx); err != nil || res.Subidas != 1 || len(lib.tarjetas) != 3 {
		t.Fatalf("cambio: %+v, %v, %d tarjetas", res, err, len(lib.tarjetas))
	}
	if !strings.Contains(lib.tarjetas[render.UIDTarjeta(repo.personas[1].Cliente.ID)+".vcf"], "a@b.es") {
		t.Error("la tarjeta no se ha sustituido")
	}
	// Una persona que desaparece se borra; la tarjeta del usuario se conserva.
	repo.personas = repo.personas[:1]
	if res, err := s.Sincronizar(ctx); err != nil || res.Borradas != 1 {
		t.Fatalf("borrado: %+v, %v", res, err)
	}
	if _, ok := lib.tarjetas["del-usuario.vcf"]; !ok || len(lib.tarjetas) != 2 {
		t.Errorf("tarjetas: %v", lib.tarjetas)
	}
	// Agenda vacía: no se vacía la libreta.
	repo.personas = nil
	if _, err := s.Sincronizar(ctx); !errors.Is(err, ErrAgendaVacia) || len(lib.tarjetas) != 2 {
		t.Errorf("agenda vacía: %v, %d tarjetas", err, len(lib.tarjetas))
	}
}

func TestSincronizarContactosBorradoMasivoYFallos(t *testing.T) {
	ctx := context.Background()
	repo := &agendaRepoFalso{}
	for i := range 2 * MinBorradoMasivo {
		repo.personas = append(repo.personas, personaAgenda(fmt.Sprintf("%08dZ", i), "TOMADOR", uuid.New()))
	}
	lib := &libretaFalsa{tarjetas: map[string]string{}}
	s := &SincronizadorContactos{Repo: repo, Agenda: lib}
	if _, err := s.Sincronizar(ctx); err != nil {
		t.Fatal(err)
	}
	repo.personas = repo.personas[:1]
	if _, err := s.Sincronizar(ctx); !errors.Is(err, ErrBorradoMasivoContactos) || len(lib.tarjetas) != 2*MinBorradoMasivo {
		t.Fatalf("borrado masivo: %v, %d tarjetas", err, len(lib.tarjetas))
	}
	s.Forzar = true
	if res, err := s.Sincronizar(ctx); err != nil || res.Borradas != 2*MinBorradoMasivo-1 || res.Subidas != 1 {
		t.Fatalf("forzado: %+v, %v", res, err)
	}

	// Un fallo en una tarjeta no detiene las demás.
	s.Forzar = false
	repo.personas = append(repo.personas, personaAgenda("11111111H", "TOMADOR", uuid.New()), personaAgenda("22222222J", "TOMADOR", uuid.New()))
	lib.fallar = render.UIDTarjeta(repo.personas[1].Cliente.ID)
	res, err := s.Sincronizar(ctx)
	if err == nil || res.Fallidas != 1 || res.Subidas != 1 {
		t.Fatalf("fallo parcial: %+v, %v", res, err)
	}
}

func TestSincronizarContactosLibretaPequena(t *testing.T) {
	ctx := context.Background()
	repo := &agendaRepoFalso{}
	for i := range 6 {
		repo.personas = append(repo.personas, personaAgenda(fmt.Sprintf("%08dZ", i), "TOMADOR", uuid.New()))
	}
	lib := &libretaFalsa{tarjetas: map[string]string{}}
	s := &SincronizadorContactos{Repo: repo, Agenda: lib}
	if _, err := s.Sincronizar(ctx); err != nil {
		t.Fatal(err)
	}
	repo.personas = repo.personas[:1]
	if _, err := s.Sincronizar(ctx); !errors.Is(err, ErrBorradoMasivoContactos) || len(lib.tarjetas) != 6 {
		t.Fatalf("libreta pequeña: %v, %d tarjetas", err, len(lib.tarjetas))
	}
}
