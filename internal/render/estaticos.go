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
