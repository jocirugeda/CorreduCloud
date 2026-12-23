package platform

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
)

// Config es la configuración del back-end, tomada de variables de entorno.
type Config struct {
	DBDSN        string // DB_DSN
	EIACInbox    string // EIAC_INBOX: buzón de entrada de ficheros EIAC
	EIACXSDDir   string // EIAC_XSD_DIR: XSD oficiales (v06/, v07_1/)
	EIACMaxBytes int64  // EIAC_MAX_MB: tamaño máximo de un fichero EIAC
	VaultDir     string // VAULT_DIR: vault de Obsidian (también los datos de salud)

	// Réplica del vault en Nextcloud (ADR 0003). Sin NEXTCLOUD_URL no se replica.
	NextcloudURL      string // NEXTCLOUD_URL: raíz de Nextcloud, p. ej. https://nube.example.com
	NextcloudUser     string // NEXTCLOUD_USER: usuario de servicio
	NextcloudPassword string // NEXTCLOUD_PASSWORD: contraseña de aplicación del usuario
	NextcloudDir      string // NEXTCLOUD_DIR: carpeta de destino en sus ficheros (por defecto eiac)

	// Versión en Markdown puro del vault (ADR 0004). Sin MARKDOWN_DIR no se
	// genera ni se replica.
	MarkdownDir      string // MARKDOWN_DIR: directorio local donde se genera
	NextcloudMDDir   string // NEXTCLOUD_MD_DIR: carpeta de Nextcloud (por defecto markEiac)
	NextcloudCanales string // NEXTCLOUD_CANALES: "obsidian", "markdown", "contactos", "ia_local" separados por comas

	// Agenda de contactos por CardDAV (F6, ADR 0005).
	NextcloudContactosLibreta string // NEXTCLOUD_CONTACTOS_LIBRETA: URI de la libreta (por defecto correducloud)
	NextcloudContactosGrupo   string // NEXTCLOUD_CONTACTOS_GRUPO: grupo con el que se comparte (opcional)
	// ContactosConfigurados: NEXTCLOUD_CONTACTOS_LIBRETA está definida. Solo
	// entonces el canal contactos entra en los canales por defecto: la
	// agenda publica datos personales y debe activarse a sabiendas.
	ContactosConfigurados bool

	// Wiki de la cartera para una IA local (canal IA_LOCAL, ADR 0006). Sin
	// IA_LOCAL_DIR no se genera.
	IALocalDir        string // IA_LOCAL_DIR: directorio local donde se genera
	IALocalPrivacidad string // IA_LOCAL_PRIVACIDAD: minimizada (por defecto) o seudonimizada
	// NEXTCLOUD_IA_DIR: carpeta de Nextcloud donde se replica la wiki con el
	// canal ia_local de NEXTCLOUD_CANALES (sin definir: ia-local; definida y
	// vacía: sin carpeta, y pedir el canal es un error), para sincronizarla
	// con el cliente de escritorio en el puesto de la IA.
	NextcloudIADir string
}

// ReplicaNextcloud indica si está configurada la réplica del vault en Nextcloud.
func (c Config) ReplicaNextcloud() bool { return c.NextcloudURL != "" }

// Canales de publicación en Nextcloud.
const (
	CanalObsidian  = "obsidian"  // el vault tal cual, en NEXTCLOUD_DIR
	CanalMarkdown  = "markdown"  // la versión Markdown puro, en NEXTCLOUD_MD_DIR
	CanalContactos = "contactos" // la agenda de contactos, por CardDAV en NEXTCLOUD_CONTACTOS_LIBRETA
	// CanalIALocal es la wiki para la IA local (IA_LOCAL_DIR, ADR 0006). Con
	// IA_LOCAL_DIR siempre se genera; solo se replica en NEXTCLOUD_IA_DIR si
	// NEXTCLOUD_CANALES lo pide expresamente (ADR 0008): con la variable
	// vacía no entra, porque lleva datos de la cartera aunque minimizados.
	// El compose del MVP lo pide a sabiendas.
	CanalIALocal = "ia_local"
)

// canalesNextcloud es la lista de canales para los mensajes de error.
const canalesNextcloud = "obsidian, markdown, contactos, ia_local"

// Niveles de IA_LOCAL_PRIVACIDAD.
const (
	PrivacidadMinimizada    = "minimizada"
	PrivacidadSeudonimizada = "seudonimizada"
)

// CanalesNextcloud devuelve los canales que se replican: los de
// NEXTCLOUD_CANALES o, si no se indica, obsidian, markdown si hay
// MARKDOWN_DIR y contactos si hay DB_DSN y NEXTCLOUD_CONTACTOS_LIBRETA.
func (c Config) CanalesNextcloud() ([]string, error) {
	if strings.TrimSpace(c.NextcloudCanales) == "" {
		out := []string{CanalObsidian}
		if c.MarkdownDir != "" {
			out = append(out, CanalMarkdown)
		}
		if c.DBDSN != "" && c.ContactosConfigurados {
			out = append(out, CanalContactos)
		}
		return out, nil
	}
	var out []string
	vistos := map[string]bool{}
	for _, v := range strings.Split(c.NextcloudCanales, ",") {
		v = strings.ToLower(strings.TrimSpace(v))
		switch {
		case v == "":
			continue
		case !CanalValido(v):
			return nil, fmt.Errorf("NEXTCLOUD_CANALES: canal desconocido %q (%s)", v, canalesNextcloud)
		case vistos[v]:
			continue
		}
		vistos[v] = true
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, errors.New("NEXTCLOUD_CANALES: ningún canal")
	}
	return out, nil
}

// CanalValido indica si v es un canal de publicación en Nextcloud.
func CanalValido(v string) bool {
	return v == CanalObsidian || v == CanalMarkdown || v == CanalContactos || v == CanalIALocal
}

// ErrConfig indica una variable de entorno obligatoria ausente o inválida.
var ErrConfig = errors.New("configuración inválida")

// LoadConfig lee la configuración con los valores por defecto documentados en
// .env.example.
func LoadConfig() (Config, error) {
	c := Config{
		DBDSN:      os.Getenv("DB_DSN"),
		EIACInbox:  os.Getenv("EIAC_INBOX"),
		EIACXSDDir: valorOr("EIAC_XSD_DIR", "xsd"),
		VaultDir:   os.Getenv("VAULT_DIR"),

		NextcloudURL:      os.Getenv("NEXTCLOUD_URL"),
		NextcloudUser:     os.Getenv("NEXTCLOUD_USER"),
		NextcloudPassword: os.Getenv("NEXTCLOUD_PASSWORD"),
		NextcloudDir:      valorOr("NEXTCLOUD_DIR", "eiac"),
		MarkdownDir:       os.Getenv("MARKDOWN_DIR"),
		NextcloudMDDir:    valorOr("NEXTCLOUD_MD_DIR", "markEiac"),
		NextcloudCanales:  os.Getenv("NEXTCLOUD_CANALES"),

		NextcloudContactosLibreta: valorOr("NEXTCLOUD_CONTACTOS_LIBRETA", "correducloud"),
		NextcloudContactosGrupo:   strings.TrimSpace(os.Getenv("NEXTCLOUD_CONTACTOS_GRUPO")),

		IALocalDir:        os.Getenv("IA_LOCAL_DIR"),
		IALocalPrivacidad: strings.ToLower(strings.TrimSpace(valorOr("IA_LOCAL_PRIVACIDAD", PrivacidadMinimizada))),
		NextcloudIADir:    valorDefinidoOr("NEXTCLOUD_IA_DIR", "ia-local"),
	}
	if c.IALocalPrivacidad != PrivacidadMinimizada && c.IALocalPrivacidad != PrivacidadSeudonimizada {
		return c, fmt.Errorf("%w: IA_LOCAL_PRIVACIDAD debe ser %s o %s", ErrConfig, PrivacidadMinimizada, PrivacidadSeudonimizada)
	}
	c.ContactosConfigurados = strings.TrimSpace(os.Getenv("NEXTCLOUD_CONTACTOS_LIBRETA")) != ""
	mb, err := strconv.ParseInt(valorOr("EIAC_MAX_MB", "100"), 10, 64)
	if err != nil || mb <= 0 {
		return c, fmt.Errorf("%w: EIAC_MAX_MB debe ser un entero positivo", ErrConfig)
	}
	c.EIACMaxBytes = mb << 20
	return c, nil
}

// Requerir comprueba que las variables indicadas tienen valor.
func (c Config) Requerir(nombres ...string) error {
	valores := map[string]string{
		"DB_DSN":       c.DBDSN,
		"EIAC_INBOX":   c.EIACInbox,
		"EIAC_XSD_DIR": c.EIACXSDDir,
		"VAULT_DIR":    c.VaultDir,

		"NEXTCLOUD_URL":      c.NextcloudURL,
		"NEXTCLOUD_USER":     c.NextcloudUser,
		"NEXTCLOUD_PASSWORD": c.NextcloudPassword,
		"NEXTCLOUD_DIR":      c.NextcloudDir,
		"MARKDOWN_DIR":       c.MarkdownDir,
		"NEXTCLOUD_MD_DIR":   c.NextcloudMDDir,
		"IA_LOCAL_DIR":       c.IALocalDir,
	}
	var faltan []error
	for _, n := range nombres {
		if valores[n] == "" {
			faltan = append(faltan, fmt.Errorf("%w: falta %s", ErrConfig, n))
		}
	}
	return errors.Join(faltan...)
}

// NewLogger crea el logger JSON del back-end.
func NewLogger(w io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, nil))
}

// valorDefinidoOr es como valorOr, pero una variable definida y vacía vale
// "" (desactivada), como CORREDU_NC_IA_DIR= en el hook de Nextcloud.
func valorDefinidoOr(nombre, porDefecto string) string {
	if v, ok := os.LookupEnv(nombre); ok {
		return strings.TrimSpace(v)
	}
	return porDefecto
}

func valorOr(nombre, porDefecto string) string {
	if v := os.Getenv(nombre); v != "" {
		return v
	}
	return porDefecto
}
