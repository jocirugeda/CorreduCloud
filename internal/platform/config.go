package platform

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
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
}

// ReplicaNextcloud indica si está configurada la réplica del vault en Nextcloud.
func (c Config) ReplicaNextcloud() bool { return c.NextcloudURL != "" }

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
	}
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

func valorOr(nombre, porDefecto string) string {
	if v := os.Getenv(nombre); v != "" {
		return v
	}
	return porDefecto
}
