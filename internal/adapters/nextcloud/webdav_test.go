package nextcloud_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/nextcloud"
	"github.com/jocirugeda/CorreduCloud/internal/app"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// davFalso imita lo que usa la réplica del WebDAV de Nextcloud (Sabre):
// PROPFIND con Depth 0/1 (sin infinity), MKCOL, PUT con OC-Checksum y DELETE,
// con hrefs codificados como rawurlencode de PHP.
type davFalso struct {
	mu       sync.Mutex
	usuario  string
	password string
	carpetas map[string]bool   // rutas dentro de los ficheros del usuario, sin "/" inicial
	ficheros map[string][]byte // ídem
	sumas    map[string]string // valor de OC-Checksum recibido
	puts     int
}

func nuevoDAV() *davFalso {
	return &davFalso{usuario: "corredu@cloud", password: "secreto",
		carpetas: map[string]bool{}, ficheros: map[string][]byte{}, sumas: map[string]string{}}
}

// rawurlencode codifica como PHP: todo salvo letras, dígitos y -_.~
func rawurlencode(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-_.~", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func (d *davFalso) href(rel string, carpeta bool) string {
	segs := []string{"remote.php", "dav", "files", d.usuario}
	if rel != "" {
		segs = append(segs, strings.Split(rel, "/")...)
	}
	for i, s := range segs {
		segs[i] = rawurlencode(s)
	}
	h := "/" + strings.Join(segs, "/")
	if carpeta {
		h += "/"
	}
	return h
}

func (d *davFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if u, p, ok := r.BasicAuth(); !ok || u != d.usuario || p != d.password {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	prefijo := "/remote.php/dav/files/" + d.usuario
	rel, ok := strings.CutPrefix(r.URL.Path, prefijo)
	if !ok {
		http.NotFound(w, r)
		return
	}
	rel = strings.Trim(rel, "/")
	padreExiste := func() bool { dir := path.Dir(rel); return dir == "." || d.carpetas[dir] }

	switch r.Method {
	case "PROPFIND":
		if r.Header.Get("Depth") != "0" && r.Header.Get("Depth") != "1" {
			w.WriteHeader(http.StatusForbidden) // Nextcloud no admite infinity
			return
		}
		if rel != "" && !d.carpetas[rel] && d.ficheros[rel] == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var b strings.Builder
		b.WriteString(`<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" xmlns:s="http://sabredav.org/ns" xmlns:oc="http://owncloud.org/ns">`)
		entrada := func(p string) {
			if d.carpetas[p] || p == "" {
				fmt.Fprintf(&b, `<d:response><d:href>%s</d:href><d:propstat><d:prop><d:resourcetype><d:collection/></d:resourcetype></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat><d:propstat><d:prop><oc:checksums/></d:prop><d:status>HTTP/1.1 404 Not Found</d:status></d:propstat></d:response>`, d.href(p, true))
				return
			}
			suma := ""
			if s := d.sumas[p]; s != "" {
				suma = "<oc:checksum>" + s + " MD5:00 ADLER32:00</oc:checksum>"
			}
			fmt.Fprintf(&b, `<d:response><d:href>%s</d:href><d:propstat><d:prop><d:resourcetype/><oc:checksums>%s</oc:checksums></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`, d.href(p, false), suma)
		}
		entrada(rel)
		if r.Header.Get("Depth") == "1" && (rel == "" || d.carpetas[rel]) {
			var hijos []string
			for p := range d.carpetas {
				if path.Dir(p) == rel || (rel == "" && path.Dir(p) == ".") {
					hijos = append(hijos, p)
				}
			}
			for p := range d.ficheros {
				if path.Dir(p) == rel || (rel == "" && path.Dir(p) == ".") {
					hijos = append(hijos, p)
				}
			}
			sort.Strings(hijos)
			for _, p := range hijos {
				entrada(p)
			}
		}
		b.WriteString(`</d:multistatus>`)
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, b.String())
	case "MKCOL":
		switch {
		case d.carpetas[rel] || d.ficheros[rel] != nil:
			w.WriteHeader(http.StatusMethodNotAllowed)
		case !padreExiste():
			w.WriteHeader(http.StatusConflict)
		default:
			d.carpetas[rel] = true
			w.WriteHeader(http.StatusCreated)
		}
	case http.MethodPut:
		if !padreExiste() {
			w.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(w, `<?xml version="1.0"?><d:error xmlns:d="DAV:" xmlns:s="http://sabredav.org/ns"><s:message>Parent node does not exist</s:message></d:error>`)
			return
		}
		b, _ := io.ReadAll(r.Body)
		d.puts++
		d.ficheros[rel] = b
		d.sumas[rel] = r.Header.Get("OC-Checksum")
		w.WriteHeader(http.StatusCreated)
	case http.MethodDelete:
		for p := range d.carpetas {
			if p == rel || strings.HasPrefix(p, rel+"/") {
				delete(d.carpetas, p)
			}
		}
		for p := range d.ficheros {
			if p == rel || strings.HasPrefix(p, rel+"/") {
				delete(d.ficheros, p)
				delete(d.sumas, p)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func TestReplicaEnNextcloud(t *testing.T) {
	ctx := context.Background()
	dav := nuevoDAV()
	srv := httptest.NewServer(dav)
	defer srv.Close()

	vault := t.TempDir()
	notas := map[string]string{
		"Inicio.md": "# Inicio",
		"Clientes/12345678Z - GARCÍA LÓPEZ, MARÍA/Pólizas/MAPFRE-AUT 0001 (auto)/MAPFRE-AUT 0001 (auto).md": "póliza",
		"Clientes/B1 - Talleres & Hijos+Cía @ #1/ficha.md":                                                  "nombre con caracteres que PHP y Go codifican distinto",
	}
	for rel, c := range notas {
		abs := filepath.Join(vault, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.Mkdir(filepath.Join(vault, ".obsidian"), 0o750); err != nil {
		t.Fatal(err)
	}
	cliente := &nextcloud.Cliente{URL: srv.URL + "/", Usuario: dav.usuario, Password: dav.password, Carpeta: "/correduria/eiac/"}
	rep := &app.Replicador{Dir: vault, Destino: cliente}

	res, err := rep.Replicar(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Subidos != 3 || !dav.carpetas["correduria"] || !dav.carpetas["correduria/eiac"] {
		t.Fatalf("primera réplica = %+v; carpetas %v", res, dav.carpetas)
	}
	for rel, c := range notas {
		if got := string(dav.ficheros["correduria/eiac/"+rel]); got != c {
			t.Errorf("%s en Nextcloud = %q, want %q", rel, got, c)
		}
		if !strings.HasPrefix(dav.sumas["correduria/eiac/"+rel], "SHA1:") {
			t.Errorf("%s sin OC-Checksum: %q", rel, dav.sumas["correduria/eiac/"+rel])
		}
	}

	// Segunda réplica: Listar entiende los hrefs y las sumas, no sube nada.
	res, err = rep.Replicar(ctx)
	if err != nil || res.Subidos != 0 || res.Iguales != 3 || res.Borrados != 0 || dav.puts != 3 {
		t.Errorf("réplica sin cambios = %+v, %v (PUT totales %d)", res, err, dav.puts)
	}

	// Lo que sobra en Nextcloud se borra; lo de fuera de la carpeta, no.
	dav.carpetas["correduria/eiac/Viejo"] = true
	dav.ficheros["correduria/eiac/Viejo/x.md"] = []byte("x")
	dav.ficheros["correduria/otro.md"] = []byte("fuera")
	if res, err = rep.Replicar(ctx); err != nil || res.Borrados != 1 {
		t.Errorf("réplica con sobrantes = %+v, %v", res, err)
	}
	if dav.carpetas["correduria/eiac/Viejo"] || dav.ficheros["correduria/otro.md"] == nil {
		t.Errorf("borrado incorrecto: carpetas %v", dav.carpetas)
	}
}

func TestNextcloudCredencialesIncorrectas(t *testing.T) {
	dav := nuevoDAV()
	srv := httptest.NewServer(dav)
	defer srv.Close()

	c := &nextcloud.Cliente{URL: srv.URL, Usuario: dav.usuario, Password: "mala", Carpeta: "eiac"}
	err := c.AsegurarRaiz(context.Background())
	if !errors.Is(err, ports.ErrInfraestructura) || !strings.Contains(err.Error(), "NEXTCLOUD_PASSWORD") {
		t.Errorf("error = %v", err)
	}
	if strings.Contains(err.Error(), "mala") {
		t.Error("el error no debe incluir la contraseña")
	}
}

func TestNextcloudMensajeDeError(t *testing.T) {
	dav := nuevoDAV()
	srv := httptest.NewServer(dav)
	defer srv.Close()

	c := &nextcloud.Cliente{URL: srv.URL, Usuario: dav.usuario, Password: dav.password, Carpeta: "eiac"}
	err := c.Subir(context.Background(), "no/existe.md", strings.NewReader("x"), 1, "00")
	if err == nil || !strings.Contains(err.Error(), "Parent node does not exist") || !strings.Contains(err.Error(), "409") {
		t.Errorf("error = %v", err)
	}
	if _, err := url.Parse(c.Nombre()); err != nil {
		t.Error(err)
	}
}

func TestNextcloudRutasFueraDeLaCarpeta(t *testing.T) {
	dav := nuevoDAV()
	srv := httptest.NewServer(dav)
	defer srv.Close()
	ctx := context.Background()

	for _, carpeta := range []string{"", "/", ".", "a/..", "../otro", "eiac//x"} {
		c := &nextcloud.Cliente{URL: srv.URL, Usuario: dav.usuario, Password: dav.password, Carpeta: carpeta}
		if err := c.AsegurarRaiz(ctx); err == nil || !strings.Contains(err.Error(), "NEXTCLOUD_DIR") {
			t.Errorf("Carpeta %q: error = %v", carpeta, err)
		}
	}
	c := &nextcloud.Cliente{URL: srv.URL, Usuario: dav.usuario, Password: dav.password, Carpeta: "eiac"}
	for _, rel := range []string{"", ".", "../fuera.md", "a/../../fuera.md"} {
		if err := c.Borrar(ctx, rel); err == nil {
			t.Errorf("Borrar(%q) debe fallar", rel)
		}
		if err := c.Subir(ctx, rel, strings.NewReader("x"), 1, "00"); err == nil {
			t.Errorf("Subir(%q) debe fallar", rel)
		}
		if err := c.CrearCarpeta(ctx, rel); err == nil {
			t.Errorf("CrearCarpeta(%q) debe fallar", rel)
		}
	}
	dav.mu.Lock()
	defer dav.mu.Unlock()
	if len(dav.ficheros) != 0 {
		t.Errorf("no debe haber tocado el servidor: %v", dav.ficheros)
	}
}

func TestNextcloudURL(t *testing.T) {
	c := &nextcloud.Cliente{URL: "https://servicio:secreta@nube.example.com", Usuario: "u", Password: "p", Carpeta: "eiac"}
	if err := c.Validar(); err == nil {
		t.Error("una URL con credenciales debe rechazarse")
	}
	if strings.Contains(c.Nombre(), "secreta") {
		t.Errorf("Nombre() muestra la contraseña: %s", c.Nombre())
	}
	if err := (&nextcloud.Cliente{URL: "nube.example.com", Usuario: "u", Carpeta: "eiac"}).Validar(); err == nil {
		t.Error("una URL sin esquema debe rechazarse")
	}
}

func TestNextcloudNoSigueRedirecciones(t *testing.T) {
	var metodos []string
	var mu sync.Mutex
	destino := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		metodos = append(metodos, r.Method)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer destino.Close()
	origen := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destino.URL+r.URL.Path, http.StatusMovedPermanently)
	}))
	defer origen.Close()

	c := &nextcloud.Cliente{URL: origen.URL, Usuario: "u", Password: "p", Carpeta: "eiac"}
	err := c.Subir(context.Background(), "a.md", strings.NewReader("x"), 1, "00")
	if err == nil || !strings.Contains(err.Error(), "301") || !strings.Contains(err.Error(), "NEXTCLOUD_URL") {
		t.Errorf("error = %v; un PUT redirigido no debe darse por subido", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(metodos) != 0 {
		t.Errorf("no debe seguir la redirección: %v", metodos)
	}
}
