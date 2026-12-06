// Command correducloud es el back-end de integración EIAC → vault de Obsidian.
//
// Subcomandos previstos: serve | worker | bootstrap-vault | reprocess.
package main

import (
	"fmt"
	"os"
)

const usage = `uso: correducloud <subcomando>

subcomandos:
  serve                 API REST de administración
  worker                publicador de la outbox hacia el vault de Obsidian
  bootstrap-vault       crea la estructura del vault, su configuración y los paneles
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
	case "serve", "worker", "bootstrap-vault", "reprocess":
		return fmt.Errorf("subcomando %q: pendiente de implementar", args[0])
	default:
		return fmt.Errorf("subcomando desconocido %q\n%s", args[0], usage)
	}
}
