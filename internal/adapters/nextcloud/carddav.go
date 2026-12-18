package nextcloud

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// Libreta es una libreta de direcciones CardDAV de un usuario de Nextcloud
// (/remote.php/dav/addressbooks/users/<usuario>/<libreta>/): la agenda de
// contactos de CorreduCloud (F6). La app Contactos la muestra como una
// libreta más; cada grupo (CATEGORIES) agrupa a un tomador con las personas
// de sus pólizas.
type Libreta struct {
	URL           string // raíz de Nextcloud
	Usuario       string
	Password      string
	Libreta       string       // URI de la libreta, p. ej. "correducloud"
	NombreVisible string       // displayname al crearla
	Grupo         string       // "": sin compartir; si no, se comparte de solo lectura con este grupo
	HTTP          *http.Client // nil: cliente con timeout de 2 minutos
}

var _ ports.AgendaContactos = (*Libreta)(nil)

// Nombre implementa ports.AgendaContactos.
func (l *Libreta) Nombre() string {
	raiz := strings.TrimRight(l.URL, "/")
	if u, err := url.Parse(raiz); err == nil {
		raiz = u.Redacted()
	}
	return raiz + " contactos/" + l.Usuario + "/" + l.Libreta
}

// Validar comprueba la configuración.
func (l *Libreta) Validar() error {
	if err := l.http().Validar(); err != nil {
		return err
	}
	if l.Libreta == "" || strings.ContainsAny(l.Libreta, "/\\") || rutaValida(l.Libreta) != nil {
		return fmt.Errorf("Nextcloud: NEXTCLOUD_CONTACTOS_LIBRETA %q debe ser un nombre sin barras", l.Libreta) //nolint:staticcheck // nombre propio
	}
	if strings.ContainsAny(l.Grupo, "/\\") {
		return fmt.Errorf("Nextcloud: NEXTCLOUD_CONTACTOS_GRUPO %q no puede llevar barras", l.Grupo) //nolint:staticcheck // nombre propio
	}
	return nil
}

// http es el cliente WebDAV que hace las peticiones (la carpeta no se usa).
func (l *Libreta) http() *Cliente {
	return &Cliente{URL: l.URL, Usuario: l.Usuario, Password: l.Password, Carpeta: "-", HTTP: l.HTTP}
}

// urlLibreta es la URL de la libreta, con barra final.
func (l *Libreta) urlLibreta() string {
	return strings.TrimRight(l.URL, "/") + "/remote.php/dav/addressbooks/users/" +
		url.PathEscape(l.Usuario) + "/" + url.PathEscape(l.Libreta) + "/"
}

const (
	nsCard = "urn:ietf:params:xml:ns:carddav"
	nsOC   = "http://owncloud.org/ns"
)

const propfindLibreta = `<?xml version="1.0" encoding="utf-8"?>
<d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/></d:prop></d:propfind>`

// AsegurarLibreta implementa ports.AgendaContactos: crea la libreta si no
// existe (MKCOL extendido, RFC 5689) y, con Grupo, la comparte de solo
// lectura con ese grupo.
func (l *Libreta) AsegurarLibreta(ctx context.Context) error {
	c := l.http()
	u := l.urlLibreta()
	res, err := c.peticion(ctx, "PROPFIND", u, strings.NewReader(propfindLibreta), map[string]string{"Depth": "0"})
	if err != nil {
		return err
	}
	switch res.StatusCode {
	case http.StatusMultiStatus:
		var ms struct {
			Respuestas []struct {
				Tipos []struct {
					Libreta *struct{} `xml:"urn:ietf:params:xml:ns:carddav addressbook"`
				} `xml:"DAV: propstat>prop>resourcetype"`
			} `xml:"DAV: response"`
		}
		err := xml.NewDecoder(res.Body).Decode(&ms)
		res.Body.Close() //nolint:errcheck,gosec // respuesta ya leída
		if err != nil {
			return fmt.Errorf("%w: Nextcloud: respuesta PROPFIND de la libreta ilegible: %v", ports.ErrInfraestructura, err)
		}
		esLibreta := false
		for _, r := range ms.Respuestas {
			for _, t := range r.Tipos {
				esLibreta = esLibreta || t.Libreta != nil
			}
		}
		if !esLibreta {
			return fmt.Errorf("%w: Nextcloud: %s existe pero no es una libreta de direcciones", ports.ErrInfraestructura, l.Libreta)
		}
	case http.StatusNotFound:
		res.Body.Close() //nolint:errcheck,gosec // sin cuerpo útil
		if err := l.crear(ctx, c, u); err != nil {
			return err
		}
	default:
		defer res.Body.Close() //nolint:errcheck // respuesta ya leída
		return c.errorHTTP("PROPFIND", "libreta "+l.Libreta, res)
	}
	if l.Grupo != "" {
		return l.compartir(ctx, c, u)
	}
	return nil
}

func (l *Libreta) crear(ctx context.Context, c *Cliente, u string) error {
	nombre := l.NombreVisible
	if nombre == "" {
		nombre = l.Libreta
	}
	var cuerpo strings.Builder
	cuerpo.WriteString(`<?xml version="1.0" encoding="utf-8"?>
<d:mkcol xmlns:d="DAV:" xmlns:card="` + nsCard + `"><d:set><d:prop>` +
		`<d:resourcetype><d:collection/><card:addressbook/></d:resourcetype><d:displayname>`)
	_ = xml.EscapeText(&cuerpo, []byte(nombre))
	cuerpo.WriteString(`</d:displayname></d:prop></d:set></d:mkcol>`)
	res, err := c.peticion(ctx, "MKCOL", u, strings.NewReader(cuerpo.String()), nil)
	if err != nil {
		return err
	}
	defer res.Body.Close() //nolint:errcheck // respuesta ya leída
	// 405: ya existe (otra sincronización la ha creado entretanto).
	if res.StatusCode != http.StatusCreated && res.StatusCode != http.StatusMethodNotAllowed {
		return c.errorHTTP("MKCOL", "libreta "+l.Libreta, res)
	}
	return nil
}

// compartir comparte la libreta con el grupo (protocolo de compartición de
// Nextcloud, oc:share): sin oc:read-write, de solo lectura. Es idempotente.
func (l *Libreta) compartir(ctx context.Context, c *Cliente, u string) error {
	var href strings.Builder
	_ = xml.EscapeText(&href, []byte("principal:principals/groups/"+url.PathEscape(l.Grupo)))
	cuerpo := `<?xml version="1.0" encoding="utf-8"?>
<o:share xmlns:d="DAV:" xmlns:o="` + nsOC + `"><o:set><d:href>` + href.String() + `</d:href></o:set></o:share>`
	res, err := c.peticion(ctx, "POST", u, strings.NewReader(cuerpo), nil)
	if err != nil {
		return err
	}
	defer res.Body.Close() //nolint:errcheck // respuesta ya leída
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusNoContent {
		return c.errorHTTP("POST share", "libreta "+l.Libreta+" con el grupo "+l.Grupo, res)
	}
	return nil
}

// La consulta pide de cada tarjeta solo el UID y la huella (Sabre recorta
// address-data a esas propiedades); el filtro vacío las devuelve todas.
var reportTarjetas = `<?xml version="1.0" encoding="utf-8"?>
<card:addressbook-query xmlns:d="DAV:" xmlns:card="` + nsCard + `">
<d:prop><d:getetag/><card:address-data><card:prop name="UID"/><card:prop name="X-CORREDUCLOUD-SHA"/></card:address-data></d:prop>
<card:filter/>
</card:addressbook-query>`

type multistatusTarjetas struct {
	Respuestas []struct {
		Href      string `xml:"DAV: href"`
		Propstats []struct {
			Estado string `xml:"DAV: status"`
			Prop   struct {
				ETag  string `xml:"DAV: getetag"`
				Datos string `xml:"urn:ietf:params:xml:ns:carddav address-data"`
			} `xml:"DAV: prop"`
		} `xml:"DAV: propstat"`
	} `xml:"DAV: response"`
}

// ListarTarjetas implementa ports.AgendaContactos.
func (l *Libreta) ListarTarjetas(ctx context.Context) ([]ports.TarjetaRemota, error) {
	c := l.http()
	u := l.urlLibreta()
	res, err := c.peticion(ctx, "REPORT", u, strings.NewReader(reportTarjetas), map[string]string{"Depth": "1"})
	if err != nil {
		return nil, err
	}
	defer res.Body.Close() //nolint:errcheck // respuesta ya leída
	if res.StatusCode != http.StatusMultiStatus {
		return nil, c.errorHTTP("REPORT", "libreta "+l.Libreta, res)
	}
	var ms multistatusTarjetas
	if err := xml.NewDecoder(res.Body).Decode(&ms); err != nil {
		return nil, fmt.Errorf("%w: Nextcloud: respuesta REPORT de la libreta ilegible: %v", ports.ErrInfraestructura, err)
	}
	var out []ports.TarjetaRemota
	for _, r := range ms.Respuestas {
		if u, err := l.urlTarjeta(r.Href); err != nil {
			return nil, err
		} else if u == "" {
			continue // la propia libreta
		}
		t := ports.TarjetaRemota{Href: r.Href}
		ok := false
		for _, ps := range r.Propstats {
			if !strings.Contains(ps.Estado, " 200 ") {
				continue
			}
			ok = true
			t.ETag = ps.Prop.ETag
			t.UID, t.Huella = propiedadesVCard(ps.Prop.Datos)
		}
		if ok {
			out = append(out, t)
		}
	}
	return out, nil
}

// propiedadesVCard extrae el UID y la huella de CorreduCloud de una vCard.
func propiedadesVCard(v string) (uid, huella string) {
	v = strings.ReplaceAll(v, "\r\n", "\n")
	v = strings.ReplaceAll(v, "\n ", "")
	v = strings.ReplaceAll(v, "\n\t", "")
	for _, l := range strings.Split(v, "\n") {
		nombre, valor, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		nombre, _, _ = strings.Cut(nombre, ";")
		if _, sin, ok := strings.Cut(nombre, "."); ok { // grupo "item1.UID"
			nombre = sin
		}
		switch strings.ToUpper(nombre) {
		case "UID":
			uid = strings.TrimSpace(valor)
		case "X-CORREDUCLOUD-SHA":
			huella = strings.TrimSpace(valor)
		}
	}
	return uid, huella
}

// urlTarjeta convierte el href de una tarjeta en su URL, comprobando que
// está directamente dentro de la libreta: la sincronización nunca toca nada
// fuera de ella.
func (l *Libreta) urlTarjeta(href string) (string, error) {
	base, err := url.Parse(l.urlLibreta())
	if err != nil {
		return "", err
	}
	h, err := url.Parse(href)
	if err != nil {
		return "", fmt.Errorf("%w: Nextcloud: href %q inválido", ports.ErrInfraestructura, href)
	}
	h = base.ResolveReference(h)
	nombre, ok := strings.CutPrefix(h.Path, base.Path)
	if h.Host != base.Host || !ok {
		return "", fmt.Errorf("%w: Nextcloud: %q está fuera de la libreta", ports.ErrInfraestructura, href)
	}
	if nombre == "" {
		return "", nil // la propia libreta
	}
	if strings.Contains(nombre, "/") || rutaValida(nombre) != nil {
		return "", fmt.Errorf("%w: Nextcloud: href %q no es una tarjeta de la libreta", ports.ErrInfraestructura, href)
	}
	return base.String() + url.PathEscape(nombre), nil
}

// GuardarTarjeta implementa ports.AgendaContactos. Una tarjeta nueva se crea
// como <uid>.vcf solo si no existe (If-None-Match).
func (l *Libreta) GuardarTarjeta(ctx context.Context, href, uid, vcard string) error {
	c := l.http()
	var u string
	cabeceras := map[string]string{"Content-Type": "text/vcard; charset=utf-8"}
	if href == "" {
		if uid == "" || strings.ContainsAny(uid, "/\\") || rutaValida(uid) != nil {
			return fmt.Errorf("Nextcloud: UID de tarjeta inválido %q", uid) //nolint:staticcheck // nombre propio
		}
		u = l.urlLibreta() + url.PathEscape(uid+".vcf")
		cabeceras["If-None-Match"] = "*"
	} else {
		var err error
		if u, err = l.urlTarjeta(href); err != nil {
			return err
		}
		if u == "" {
			return fmt.Errorf("%w: Nextcloud: %q es la libreta, no una tarjeta", ports.ErrInfraestructura, href)
		}
	}
	req, err := c.nueva(ctx, http.MethodPut, u, strings.NewReader(vcard))
	if err != nil {
		return err
	}
	for k, v := range cabeceras {
		req.Header.Set(k, v)
	}
	res, err := c.hacer(req)
	if err != nil {
		return err
	}
	defer res.Body.Close() //nolint:errcheck // respuesta ya leída
	if res.StatusCode != http.StatusCreated && res.StatusCode != http.StatusNoContent && res.StatusCode != http.StatusOK {
		return c.errorHTTP("PUT", uid, res)
	}
	return nil
}

// BorrarTarjeta implementa ports.AgendaContactos. Una tarjeta que ya no
// existe no es un error.
func (l *Libreta) BorrarTarjeta(ctx context.Context, href string) error {
	c := l.http()
	u, err := l.urlTarjeta(href)
	if err != nil {
		return err
	}
	if u == "" {
		return fmt.Errorf("%w: Nextcloud: %q es la libreta, no una tarjeta", ports.ErrInfraestructura, href)
	}
	res, err := c.peticion(ctx, http.MethodDelete, u, nil, nil)
	if err != nil {
		return err
	}
	defer res.Body.Close() //nolint:errcheck // respuesta ya leída
	if res.StatusCode != http.StatusNoContent && res.StatusCode != http.StatusOK && res.StatusCode != http.StatusNotFound {
		return c.errorHTTP("DELETE", href, res)
	}
	return nil
}
