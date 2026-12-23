package render

import (
	"embed"
	"fmt"
	"io/fs"
	"strings"
)

//go:embed all:estaticos
var fsEstaticos embed.FS

// CarpetaConfiguracion es la configuración de Obsidian dentro del vault.
const CarpetaConfiguracion = ".obsidian"

// FicheroFijo es un fichero que bootstrap-vault escribe si no existe.
type FicheroFijo struct {
	Path      string // relativo a la raíz del vault
	Contenido []byte
}

// Estaticos devuelve los ficheros fijos del vault: Inicio.md, los paneles
// Bases de Paneles/ y la configuración mínima de .obsidian/, por ruta.
func Estaticos() ([]FicheroFijo, error) {
	var out []FicheroFijo
	err := fs.WalkDir(fsEstaticos, "estaticos", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fsEstaticos.ReadFile(p)
		if err != nil {
			return err
		}
		out = append(out, FicheroFijo{Path: strings.TrimPrefix(p, "estaticos/"), Contenido: b})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("leer ficheros fijos del vault: %w", err)
	}
	return out, nil
}

// EstaticosAnteriores son los SHA-256 de las versiones anteriores de los
// ficheros fijos que han cambiado. bootstrap-vault sustituye un fichero que
// coincide con una de ellas (nadie lo ha editado) por la versión actual; si
// no coincide, lo deja como está. Así un vault existente recibe los paneles
// nuevos sin perder los que un usuario haya adaptado.
//
// Al cambiar un fichero fijo, añade aquí el SHA-256 de la versión que se
// sustituye (la de main), o los vaults existentes conservarán la antigua.
var EstaticosAnteriores = map[string][]string{
	"Inicio.md": {
		"08265e9560abd45ad6a8f59461cd030a64be4ba95eb149892c997bab6078c389",
		"afd2934ebfc9a5beb49daaeb26750bab98705b2750ef8060fe72b266e7fafe83",
		"cedd427697ea05d3cb18a6f2301fb2c35c3f3cdf075ac7fdc3622e246e105120",
	},
	// ADR 0009: vistas nuevas para la versión Markdown puro partida.
	"Paneles/Vencimientos.base": {
		"849c74a6ccc5660afee63ca80540d6306c245ec09a9bbf17b66232172ba53e0d",
		"c825bf850f4c09bcb779ad19c6ebd38bb891a57a0eb5e86846b0f4670cdac307",
	},
	"Paneles/Recibos pendientes.base": {
		"b9e63cb5197ec39321fed10fd6862098293ee29863a2f2a9c48f14a0b5be3761",
	},
	"Paneles/Siniestros abiertos.base": {
		"3d5be3396870d84e073d3f61acca27c4875482f41374a56d10894b4852ded241",
	},
}
