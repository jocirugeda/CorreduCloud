// Package nextcloud publica el vault en Nextcloud por WebDAV (ADR 0003): es
// el destino de la réplica (ports.DestinoReplica) que lee la app Markdown
// Wiki.
package nextcloud

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

// Cliente es un cliente WebDAV de los ficheros de un usuario de Nextcloud
// (/remote.php/dav/files/<usuario>/), limitado a una carpeta.
//
// Se autentica con usuario y contraseña de aplicación (HTTP Basic, siempre
// sobre HTTPS fuera del entorno local). Sube cada fichero con la cabecera
// OC-Checksum: Nextcloud la comprueba, la guarda y la devuelve en
// oc:checksums, que es lo que permite saber qué ha cambiado sin estado local.
type Cliente struct {
	URL      string // raíz de Nextcloud, p. ej. https://nube.example.com
	Usuario  string
	Password string
	Carpeta  string       // carpeta replicada dentro de los ficheros del usuario, p. ej. "eiac"
	HTTP     *http.Client // nil: cliente con timeout de 2 minutos
}

var _ ports.DestinoReplica = (*Cliente)(nil)

// Nombre implementa ports.DestinoReplica. No incluye credenciales aunque la
// URL las traiga.
func (c *Cliente) Nombre() string {
	raiz := strings.TrimRight(c.URL, "/")
	if u, err := url.Parse(raiz); err == nil {
		raiz = u.Redacted()
	}
	return raiz + "/" + c.Usuario + "/" + c.carpeta()
}

// Validar comprueba la configuración: URL http(s) sin credenciales y una
// carpeta de destino sin segmentos vacíos, "." ni "..", para que la réplica
// nunca toque nada fuera de ella.
func (c *Cliente) Validar() error {
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("Nextcloud: NEXTCLOUD_URL debe ser una URL http(s)://host") //nolint:staticcheck // nombre propio
	}
	if u.User != nil {
		return fmt.Errorf("Nextcloud: NEXTCLOUD_URL no debe llevar credenciales: usa NEXTCLOUD_USER y NEXTCLOUD_PASSWORD") //nolint:staticcheck // nombre propio
	}
	if c.Usuario == "" {
		return fmt.Errorf("Nextcloud: falta NEXTCLOUD_USER") //nolint:staticcheck // nombre propio
	}
	if err := rutaValida(c.carpeta()); err != nil {
		return fmt.Errorf("Nextcloud: NEXTCLOUD_DIR %q: %w", c.Carpeta, err) //nolint:staticcheck // nombre propio
	}
	return nil
}

// rutaValida rechaza rutas vacías o con segmentos vacíos, "." o "..".
func rutaValida(rel string) error {
	if rel == "" {
		return errors.New("ruta vacía")
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("ruta %q con segmentos vacíos, \".\" o \"..\"", rel)
		}
	}
	return nil
}

// relValida comprueba una ruta relativa a la carpeta replicada antes de
// operar con ella.
func relValida(rel string) error {
	if err := rutaValida(rel); err != nil {
		return fmt.Errorf("%w: Nextcloud: %w", ports.ErrInfraestructura, err)
	}
	return nil
}

// AsegurarRaiz implementa ports.DestinoReplica: crea cada nivel de Carpeta
// que falte.
func (c *Cliente) AsegurarRaiz(ctx context.Context) error {
	if err := c.Validar(); err != nil {
		return fmt.Errorf("%w: %w", ports.ErrInfraestructura, err)
	}
	actual := ""
	for _, seg := range strings.Split(c.carpeta(), "/") {
		actual = path.Join(actual, seg)
		res, err := c.peticion(ctx, "PROPFIND", c.urlUsuario(actual), strings.NewReader(propfind), map[string]string{"Depth": "0"})
		if err != nil {
			return err
		}
		_ = res.Body.Close()
		switch {
		case res.StatusCode == http.StatusMultiStatus:
			continue
		case res.StatusCode != http.StatusNotFound:
			return c.errorHTTP("PROPFIND", actual, res)
		}
		if err := c.mkcol(ctx, c.urlUsuario(actual), actual); err != nil {
			return err
		}
	}
	return nil
}

// Listar implementa ports.DestinoReplica. Nextcloud no admite "Depth:
// infinity" por defecto: recorre las carpetas nivel a nivel.
func (c *Cliente) Listar(ctx context.Context) ([]ports.EntradaRemota, error) {
	var out []ports.EntradaRemota
	pendientes := []string{""}
	for len(pendientes) > 0 {
		dir := pendientes[0]
		pendientes = pendientes[1:]
		entradas, err := c.listarCarpeta(ctx, dir)
		if err != nil {
			return nil, err
		}
		for _, e := range entradas {
			out = append(out, e)
			if e.Carpeta {
				pendientes = append(pendientes, e.Path)
			}
		}
	}
	return out, nil
}

// CrearCarpeta implementa ports.DestinoReplica.
func (c *Cliente) CrearCarpeta(ctx context.Context, rel string) error {
	if err := relValida(rel); err != nil {
		return err
	}
	return c.mkcol(ctx, c.urlRel(rel), rel)
}

// Subir implementa ports.DestinoReplica.
func (c *Cliente) Subir(ctx context.Context, rel string, contenido io.Reader, tam int64, sha1 string) error {
	if err := relValida(rel); err != nil {
		return err
	}
	req, err := c.nueva(ctx, http.MethodPut, c.urlRel(rel), contenido)
	if err != nil {
		return err
	}
	req.ContentLength = tam
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("OC-Checksum", "SHA1:"+sha1)
	res, err := c.hacer(req)
	if err != nil {
		return err
	}
	defer res.Body.Close() //nolint:errcheck // respuesta ya leída
	// Solo 201/204: un 200 sería la respuesta a otra cosa (p. ej. un GET tras
	// una redirección), no un fichero guardado.
	if res.StatusCode != http.StatusCreated && res.StatusCode != http.StatusNoContent {
		return c.errorHTTP("PUT", rel, res)
	}
	return nil
}

// Borrar implementa ports.DestinoReplica. Lo borrado va a la papelera del
// usuario, que Nextcloud vacía según trashbin_retention_obligation.
func (c *Cliente) Borrar(ctx context.Context, rel string) error {
	if err := relValida(rel); err != nil {
		return err // nunca la carpeta replicada entera ni nada fuera de ella
	}
	res, err := c.peticion(ctx, http.MethodDelete, c.urlRel(rel), nil, nil)
	if err != nil {
		return err
	}
	defer res.Body.Close() //nolint:errcheck // respuesta ya leída
	if res.StatusCode != http.StatusNoContent && res.StatusCode != http.StatusOK && res.StatusCode != http.StatusNotFound {
		return c.errorHTTP("DELETE", rel, res)
	}
	return nil
}

// --- PROPFIND -----------------------------------------------------------------

const propfind = `<?xml version="1.0" encoding="UTF-8"?>
<d:propfind xmlns:d="DAV:" xmlns:oc="http://owncloud.org/ns">
  <d:prop><d:resourcetype/><oc:checksums/></d:prop>
</d:propfind>`

type multistatus struct {
	Respuestas []struct {
		Href      string `xml:"DAV: href"`
		Propstats []struct {
			Estado string `xml:"DAV: status"`
			Prop   struct {
				Tipo struct {
					Coleccion *struct{} `xml:"DAV: collection"`
				} `xml:"DAV: resourcetype"`
				Sumas []string `xml:"http://owncloud.org/ns checksums>checksum"`
			} `xml:"DAV: prop"`
		} `xml:"DAV: propstat"`
	} `xml:"DAV: response"`
}

// listarCarpeta devuelve el contenido directo de una carpeta (rel "" es la
// carpeta replicada).
func (c *Cliente) listarCarpeta(ctx context.Context, rel string) ([]ports.EntradaRemota, error) {
	res, err := c.peticion(ctx, "PROPFIND", c.urlRel(rel), strings.NewReader(propfind), map[string]string{"Depth": "1"})
	if err != nil {
		return nil, err
	}
	defer res.Body.Close() //nolint:errcheck // respuesta ya leída
	if res.StatusCode != http.StatusMultiStatus {
		return nil, c.errorHTTP("PROPFIND", rel, res)
	}
	var ms multistatus
	if err := xml.NewDecoder(res.Body).Decode(&ms); err != nil {
		return nil, fmt.Errorf("%w: Nextcloud: respuesta PROPFIND de %q ilegible: %v", ports.ErrInfraestructura, rel, err)
	}

	base, err := url.Parse(c.urlRel(""))
	if err != nil {
		return nil, err
	}
	// Se comparan rutas decodificadas: PHP (rawurlencode) y Go no codifican
	// igual algunos caracteres (@, +, !…).
	prefijo := strings.TrimRight(base.Path, "/") + "/"
	var out []ports.EntradaRemota
	for _, r := range ms.Respuestas {
		href, err := url.Parse(r.Href)
		if err != nil {
			return nil, fmt.Errorf("%w: Nextcloud: href %q inválido", ports.ErrInfraestructura, r.Href)
		}
		p, err := relativa(href.Path, prefijo)
		if err != nil {
			return nil, err
		}
		if p == "" || p == strings.Trim(rel, "/") {
			continue // la propia carpeta
		}
		e := ports.EntradaRemota{Path: p}
		for _, ps := range r.Propstats {
			if !strings.Contains(ps.Estado, " 200 ") {
				continue
			}
			e.Carpeta = e.Carpeta || ps.Prop.Tipo.Coleccion != nil
			for _, s := range ps.Prop.Sumas {
				if v := sumaSHA1(s); v != "" {
					e.SHA1 = v
				}
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// relativa quita a una ruta (ya decodificada) el prefijo de la carpeta
// replicada.
func relativa(ruta, prefijo string) (string, error) {
	if ruta+"/" == prefijo {
		return "", nil
	}
	resto, ok := strings.CutPrefix(ruta, prefijo)
	if !ok {
		return "", fmt.Errorf("%w: Nextcloud: %q está fuera de la carpeta replicada", ports.ErrInfraestructura, ruta)
	}
	resto = strings.TrimSuffix(resto, "/")
	if resto != "" {
		if err := rutaValida(resto); err != nil {
			return "", fmt.Errorf("%w: Nextcloud: href %q: %w", ports.ErrInfraestructura, ruta, err)
		}
	}
	return resto, nil
}

// sumaSHA1 extrae el SHA-1 de oc:checksum, que lleva varias sumas separadas
// por espacios ("SHA1:ab12… MD5:… ADLER32:…").
func sumaSHA1(s string) string {
	for _, campo := range strings.Fields(s) {
		if v, ok := strings.CutPrefix(campo, "SHA1:"); ok {
			return strings.ToLower(v)
		}
	}
	return ""
}

// --- HTTP ---------------------------------------------------------------------

func (c *Cliente) mkcol(ctx context.Context, u, rel string) error {
	res, err := c.peticion(ctx, "MKCOL", u, nil, nil)
	if err != nil {
		return err
	}
	defer res.Body.Close() //nolint:errcheck // respuesta ya leída
	// 405: ya existe (otra réplica la ha creado entretanto).
	if res.StatusCode != http.StatusCreated && res.StatusCode != http.StatusMethodNotAllowed {
		return c.errorHTTP("MKCOL", rel, res)
	}
	return nil
}

func (c *Cliente) peticion(ctx context.Context, metodo, u string, cuerpo io.Reader, cabeceras map[string]string) (*http.Response, error) {
	req, err := c.nueva(ctx, metodo, u, cuerpo)
	if err != nil {
		return nil, err
	}
	if cuerpo != nil {
		req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	}
	for k, v := range cabeceras {
		req.Header.Set(k, v)
	}
	return c.hacer(req)
}

func (c *Cliente) nueva(ctx context.Context, metodo, u string, cuerpo io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, metodo, u, cuerpo)
	if err != nil {
		return nil, fmt.Errorf("%w: Nextcloud: %v", ports.ErrInfraestructura, err)
	}
	req.SetBasicAuth(c.Usuario, c.Password)
	// Sin esta cabecera Nextcloud trata la petición como de navegador (CSRF).
	req.Header.Set("OCS-APIRequest", "true")
	return req, nil
}

func (c *Cliente) hacer(req *http.Request) (*http.Response, error) {
	cl := c.HTTP
	if cl == nil {
		cl = clientePorDefecto
	}
	res, err := cl.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: Nextcloud: %s %s: %v", ports.ErrInfraestructura, req.Method, req.URL.Redacted(), err)
	}
	return res, nil
}

// clientePorDefecto no sigue redirecciones: net/http convierte un PUT o un
// DELETE redirigido en GET, que respondería 200 sin haber hecho nada. Una
// redirección (p. ej. http → https) aparece como error con su código.
var clientePorDefecto = &http.Client{
	Timeout:       2 * time.Minute,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// errorHTTP resume una respuesta inesperada, con el mensaje de Sabre si lo hay.
func (c *Cliente) errorHTTP(metodo, rel string, res *http.Response) error {
	cuerpo, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	msg := strings.TrimSpace(string(cuerpo))
	var sabre struct {
		Mensaje string `xml:"http://sabredav.org/ns message"`
	}
	if xml.NewDecoder(bytes.NewReader(cuerpo)).Decode(&sabre) == nil && sabre.Mensaje != "" {
		msg = sabre.Mensaje
	}
	err := fmt.Errorf("Nextcloud: %s %q: %s", metodo, rel, res.Status) //nolint:staticcheck // nombre propio
	if msg != "" {
		err = fmt.Errorf("%w: %s", err, msg)
	}
	if loc := res.Header.Get("Location"); loc != "" && res.StatusCode >= 300 && res.StatusCode < 400 {
		err = fmt.Errorf("%w: redirige a %s: corrige NEXTCLOUD_URL", err, loc)
	}
	if res.StatusCode == http.StatusUnauthorized {
		err = errors.Join(err, errors.New("revisa NEXTCLOUD_USER y NEXTCLOUD_PASSWORD (contraseña de aplicación)"))
	}
	return fmt.Errorf("%w: %w", ports.ErrInfraestructura, err)
}

// --- URLs ---------------------------------------------------------------------

func (c *Cliente) carpeta() string { return strings.Trim(c.Carpeta, "/") }

// urlUsuario es la URL de una ruta dentro de los ficheros del usuario.
func (c *Cliente) urlUsuario(rel string) string {
	u := strings.TrimRight(c.URL, "/") + "/remote.php/dav/files/" + url.PathEscape(c.Usuario) + "/"
	return u + escaparRuta(rel)
}

// urlRel es la URL de una ruta relativa a la carpeta replicada.
func (c *Cliente) urlRel(rel string) string {
	return c.urlUsuario(path.Join(c.carpeta(), rel))
}

func escaparRuta(p string) string {
	segs := strings.Split(strings.Trim(p, "/"), "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.Join(segs, "/")
}
