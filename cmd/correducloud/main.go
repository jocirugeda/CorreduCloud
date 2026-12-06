// Command correducloud es el back-end de integración EIAC → Nextcloud.
//
// Subcomandos previstos: serve | worker | bootstrap-nextcloud | reprocess.
package main

import (
	"fmt"
	"os"
)

const usage = `uso: correducloud <subcomando>

subcomandos:
  serve                 API REST de administración
  worker                publicador de la outbox hacia Nextcloud
  bootstrap-nextcloud   crea carpetas, etiquetas, libreta y calendarios
  reprocess             reprocesa un fichero EIAC`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("falta el subcomando\n%s", usage)
	}

	switch args[0] {
	case "serve", "worker", "bootstrap-nextcloud", "reprocess":
		return fmt.Errorf("subcomando %q: pendiente de implementar", args[0])
	default:
		return fmt.Errorf("subcomando desconocido %q\n%s", args[0], usage)
	}
}
