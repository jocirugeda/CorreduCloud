package nextcloud_test

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/nextcloud"
	"github.com/jocirugeda/CorreduCloud/internal/app"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// cardFalso imita la parte de CardDAV de Nextcloud (Sabre) que usa la
// agenda: PROPFIND Depth 0 de la libreta, MKCOL extendido, POST oc:share,
// REPORT addressbook-query, PUT con If-None-Match y DELETE.
type cardFalso struct {
	mu       sync.Mutex
	base     string // ruta de la libreta, con barra final
	existe   bool
	nombre   string            // displayname al crearla
	tarjetas map[string]string // nombre → vCard
	compart  []string          // cuerpos de oc:share
}

func (f *cardFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u, p, ok := r.BasicAuth(); !ok || u != "admin" || p != "secreto" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	cuerpo, _ := io.ReadAll(r.Body)
	nombre, dentro := strings.CutPrefix(r.URL.Path, f.base)
	if !dentro && r.URL.Path+"/" != f.base {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	switch {
	case r.Method == "PROPFIND" && nombre == "":
		if !f.existe {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = fmt.Fprintf(w, `<d:multistatus xmlns:d="DAV:" xmlns:card="urn:ietf:params:xml:ns:carddav"><d:response><d:href>%s</d:href><d:propstat><d:prop><d:resourcetype><d:collection/><card:addressbook/></d:resourcetype></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response></d:multistatus>`, f.base)
	case r.Method == "MKCOL" && nombre == "":
		var m struct {
			Nombre string    `xml:"set>prop>displayname"`
			Libro  *struct{} `xml:"set>prop>resourcetype>addressbook"`
		}
		if xml.Unmarshal(cuerpo, &m) != nil || m.Libro == nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.existe, f.nombre = true, m.Nombre
		w.WriteHeader(http.StatusCreated)
	case r.Method == "POST" && nombre == "":
		f.compart = append(f.compart, string(cuerpo))
		w.WriteHeader(http.StatusOK)
	case r.Method == "REPORT" && nombre == "":
		if !strings.Contains(string(cuerpo), "addressbook-query") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = fmt.Fprint(w, `<d:multistatus xmlns:d="DAV:" xmlns:card="urn:ietf:params:xml:ns:carddav">`)
		nombres := make([]string, 0, len(f.tarjetas))
		for n := range f.tarjetas {
			nombres = append(nombres, n)
		}
		sort.Strings(nombres)
		for _, n := range nombres {
			var datos strings.Builder
			_ = xml.EscapeText(&datos, []byte(f.tarjetas[n]))
			_, _ = fmt.Fprintf(w, `<d:response><d:href>%s%s</d:href><d:propstat><d:prop><d:getetag>"e"</d:getetag><card:address-data>%s</card:address-data></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`,
				f.base, n, datos.String())
		}
		_, _ = fmt.Fprint(w, `</d:multistatus>`)
	case r.Method == http.MethodPut && nombre != "":
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "text/vcard") {
			w.WriteHeader(http.StatusUnsupportedMediaType)
			return
		}
		_, ya := f.tarjetas[nombre]
		if ya && r.Header.Get("If-None-Match") == "*" {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		f.tarjetas[nombre] = string(cuerpo)
		if ya {
			w.WriteHeader(http.StatusNoContent)
		} else {
			w.WriteHeader(http.StatusCreated)
		}
	case r.Method == http.MethodDelete && nombre != "":
		if _, ok := f.tarjetas[nombre]; !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		delete(f.tarjetas, nombre)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

type repoAgenda []ports.PersonaAgenda

func (r repoAgenda) Agenda(context.Context) ([]ports.PersonaAgenda, error) { return r, nil }

func TestLibretaSincroniza(t *testing.T) {
	ctx := context.Background()
	f := &cardFalso{base: "/remote.php/dav/addressbooks/users/admin/correducloud/",
		tarjetas: map[string]string{"usuario.vcf": "BEGIN:VCARD\r\nVERSION:3.0\r\nUID:propia-del-usuario\r\nFN:Otro\r\nEND:VCARD\r\n"}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	lib := &nextcloud.Libreta{URL: srv.URL, Usuario: "admin", Password: "secreto", Libreta: "correducloud",
		NombreVisible: "Clientes CorreduCloud", Grupo: "correduria"}
	if err := lib.Validar(); err != nil {
		t.Fatal(err)
	}

	pol := uuid.New()
	tomador := ports.PersonaAgenda{
		Cliente:        ports.ClienteVault{ID: uuid.New(), TipoDocumento: "NIF", Documento: "12345678Z", TipoPersona: "F", Nombre: "María", Apellido1: "García"},
		Contactos:      []ports.ContactoVault{{Tipo: "MOVIL", Valor: "600111222", Principal: true}, {Tipo: "EMAIL", Valor: "m@example.com"}},
		Intervenciones: []ports.IntervencionAgenda{{PolizaID: pol, Numero: "AUT-1", Compania: "MAPFRE", Ramo: "Autos", Rol: "TOMADOR"}},
	}
	asegurado := ports.PersonaAgenda{
		Cliente:        ports.ClienteVault{ID: uuid.New(), TipoDocumento: "NIF", Documento: "87654321X", TipoPersona: "F", Nombre: "Pedro", Apellido1: "Ruiz"},
		Intervenciones: []ports.IntervencionAgenda{{PolizaID: pol, Numero: "AUT-1", Compania: "MAPFRE", Ramo: "Autos", Rol: "CONDUCTOR"}},
	}
	repo := repoAgenda{tomador, asegurado}
	s := &app.SincronizadorContactos{Repo: repo, Agenda: lib}
	res, err := s.Sincronizar(ctx)
	if err != nil || res.Subidas != 2 {
		t.Fatalf("primera: %+v, %v", res, err)
	}
	if !f.existe || f.nombre != "Clientes CorreduCloud" {
		t.Errorf("libreta: existe=%v nombre=%q", f.existe, f.nombre)
	}
	if len(f.compart) != 1 || !strings.Contains(f.compart[0], "principal:principals/groups/correduria") ||
		strings.Contains(f.compart[0], "read-write") {
		t.Errorf("compartición: %v", f.compart)
	}
	uid := "correducloud-" + tomador.Cliente.ID.String()
	if v := f.tarjetas[uid+".vcf"]; !strings.Contains(v, "TEL;TYPE=CELL,VOICE,pref:600111222") {
		t.Errorf("tarjeta del tomador:\n%s", v)
	}

	// Sin cambios: nada que subir. Con la persona fuera: se borra su tarjeta
	// y la del usuario sigue.
	if res, err := s.Sincronizar(ctx); err != nil || res.Iguales != 2 || res.Subidas != 0 {
		t.Fatalf("sin cambios: %+v, %v", res, err)
	}
	s.Repo = repoAgenda{tomador}
	if res, err := s.Sincronizar(ctx); err != nil || res.Borradas != 1 || res.Subidas != 1 {
		t.Fatalf("borrado: %+v, %v", res, err)
	}
	if _, ok := f.tarjetas["usuario.vcf"]; !ok || len(f.tarjetas) != 2 {
		t.Errorf("tarjetas: %v", f.tarjetas)
	}
}

func TestLibretaRechazaHrefsAjenos(t *testing.T) {
	lib := &nextcloud.Libreta{URL: "http://nube.local", Usuario: "admin", Libreta: "correducloud"}
	for _, href := range []string{
		"/remote.php/dav/addressbooks/users/admin/contacts/x.vcf",
		"/remote.php/dav/addressbooks/users/admin/correducloud/../contacts/x.vcf",
		"/remote.php/dav/addressbooks/users/admin/correducloud/a/b.vcf",
		"http://otro.local/remote.php/dav/addressbooks/users/admin/correducloud/x.vcf",
		"/remote.php/dav/addressbooks/users/admin/correducloud/",
	} {
		if err := lib.BorrarTarjeta(context.Background(), href); err == nil {
			t.Errorf("%s: se aceptó", href)
		}
	}
	for _, l := range []string{"", "a/b", "..", "."} {
		if err := (&nextcloud.Libreta{URL: "http://nube.local", Usuario: "admin", Libreta: l}).Validar(); err == nil {
			t.Errorf("libreta %q aceptada", l)
		}
	}
}
