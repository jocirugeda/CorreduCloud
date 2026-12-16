package ports

import (
	"context"
	"io"
)

// EntradaRemota es un fichero o carpeta del destino de una réplica del vault,
// con su ruta relativa a la carpeta replicada ("Clientes/…/nota.md", con "/").
type EntradaRemota struct {
	Path    string
	Carpeta bool
	// SHA1 es la suma del contenido que guarda el destino (hexadecimal en
	// minúsculas), "" si no la conoce: entonces el fichero se vuelve a subir.
	SHA1 string
}

// DestinoReplica es un segundo canal de publicación: un almacén remoto en el
// que se replica el vault tal cual (ADR 0003). Las rutas son relativas a la
// carpeta replicada, con "/"; los fallos se envuelven en ErrInfraestructura.
type DestinoReplica interface {
	// Nombre identifica el destino en los logs (p. ej. la URL de Nextcloud).
	Nombre() string
	// AsegurarRaiz crea la carpeta replicada (y sus padres) si no existe.
	AsegurarRaiz(ctx context.Context) error
	// Listar devuelve todo lo que hay por debajo de la carpeta replicada.
	Listar(ctx context.Context) ([]EntradaRemota, error)
	// CrearCarpeta crea una carpeta cuyo padre ya existe.
	CrearCarpeta(ctx context.Context, rel string) error
	// Subir escribe un fichero completo (crea o sustituye) con su SHA-1, para
	// que el destino lo guarde y Listar lo devuelva.
	Subir(ctx context.Context, rel string, contenido io.Reader, tam int64, sha1 string) error
	// Borrar elimina un fichero o una carpeta con todo su contenido.
	Borrar(ctx context.Context, rel string) error
}
