// Command correducloud es el back-end de integración EIAC → vault de Obsidian.
//
// Subcomandos: ingest | serve | worker | bootstrap-vault | reprocess.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac/v06"
	"github.com/jocirugeda/CorreduCloud/internal/adapters/eiac/v071"
	"github.com/jocirugeda/CorreduCloud/internal/adapters/nextcloud"
	"github.com/jocirugeda/CorreduCloud/internal/adapters/postgres"
	"github.com/jocirugeda/CorreduCloud/internal/adapters/vault"
	"github.com/jocirugeda/CorreduCloud/internal/adapters/xsd"
	"github.com/jocirugeda/CorreduCloud/internal/app"
	"github.com/jocirugeda/CorreduCloud/internal/platform"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

const usage = `uso: correducloud <subcomando>

subcomandos:
  ingest                procesa los ficheros EIAC del buzón (EIAC_INBOX)
                        -vigilar: repite cada -intervalo (por defecto 1m)
  serve                 API REST de administración
  worker                publica la outbox en el vault de Obsidian (VAULT_DIR)
                        -una-vez: vacía la outbox y termina
                        -intervalo: espera entre pasadas (por defecto 5s)
                        con NEXTCLOUD_URL, replica además el vault en Nextcloud
  bootstrap-vault       crea la estructura del vault, su configuración y los paneles
  publish-nextcloud     replica el vault (VAULT_DIR) en Nextcloud por WebDAV
                        -vigilar: repite cada -intervalo (por defecto 5m)
  reprocess             reprocesa un fichero EIAC`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stderr)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("falta el subcomando\n%s", usage)
	}

	switch args[0] {
	case "ingest":
		return ingest(ctx, args[1:], stderr)
	case "worker":
		return worker(ctx, args[1:], stderr)
	case "bootstrap-vault":
		return bootstrapVault(ctx, args[1:], stderr)
	case "publish-nextcloud":
		return publishNextcloud(ctx, args[1:], stderr)
	case "serve", "reprocess":
		return fmt.Errorf("subcomando %q: pendiente de implementar", args[0])
	default:
		return fmt.Errorf("subcomando desconocido %q\n%s", args[0], usage)
	}
}

func ingest(ctx context.Context, args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("ingest", flag.ContinueOnError)
	fs.SetOutput(stderr)
	vigilar := fs.Bool("vigilar", false, "procesar el buzón periódicamente hasta recibir SIGINT/SIGTERM")
	intervalo := fs.Duration("intervalo", time.Minute, "intervalo entre pasadas con -vigilar")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := platform.LoadConfig()
	if err != nil {
		return err
	}
	// VAULT_DIR: destino de los adjuntos de los mensajes de siniestro.
	if err := cfg.Requerir("DB_DSN", "EIAC_INBOX", "VAULT_DIR"); err != nil {
		return err
	}
	log := platform.NewLogger(stderr)

	pool, err := postgres.Open(ctx, cfg.DBDSN)
	if err != nil {
		return err
	}
	defer pool.Close()

	buzon := &app.Buzon{
		Dir: cfg.EIACInbox,
		Ingesta: &app.Ingesta{
			Repo:      postgres.NewRepository(pool),
			Validador: xsd.Validator{Dir: cfg.EIACXSDDir},
			Lectores: []ports.EIACReader{
				v06.NewReader(), v06.NewLectorRecibos(), v06.NewLectorSiniestros(),
				v071.NewReader(), v071.NewLectorRecibos(), v071.NewLectorSiniestros(), v071.NewLectorMensajes(),
			},
			Vault:    vault.Store{Dir: cfg.VaultDir},
			MaxBytes: cfg.EIACMaxBytes,
			Log:      log,
		},
	}

	if *vigilar {
		log.InfoContext(ctx, "vigilando el buzón EIAC", "dir", cfg.EIACInbox, "intervalo", intervalo.String())
		return buzon.Vigilar(ctx, *intervalo)
	}
	res, err := buzon.ProcesarUnaVez(ctx)
	log.InfoContext(ctx, "buzón EIAC procesado", "dir", cfg.EIACInbox,
		"procesados", res.Procesados, "rechazados", res.Rechazados, "pendientes", res.Pendientes)
	return err
}

func worker(ctx context.Context, args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("worker", flag.ContinueOnError)
	fs.SetOutput(stderr)
	unaVez := fs.Bool("una-vez", false, "vaciar la outbox y terminar")
	intervalo := fs.Duration("intervalo", 5*time.Second, "espera entre pasadas sin eventos")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := platform.LoadConfig()
	if err != nil {
		return err
	}
	if err := cfg.Requerir("DB_DSN", "VAULT_DIR"); err != nil {
		return err
	}
	log := platform.NewLogger(stderr)

	pool, err := postgres.Open(ctx, cfg.DBDSN)
	if err != nil {
		return err
	}
	defer pool.Close()

	pub := &app.Publicador{
		Repo:  postgres.NewRepository(pool),
		Vault: vault.Store{Dir: cfg.VaultDir},
		Log:   log,
	}
	var rep *app.Replicador
	if cfg.ReplicaNextcloud() {
		if rep, err = replicadorNextcloud(cfg, log); err != nil {
			return err
		}
		pub.TrasPublicar = func(ctx context.Context) error { return replicar(ctx, rep, log) }
	}
	if *unaVez {
		res, err := pub.Vaciar(ctx)
		log.InfoContext(ctx, "outbox publicada", "vault", cfg.VaultDir,
			"eventos", res.Eventos, "publicados", res.Publicados, "fallidos", res.Fallidos)
		if err != nil || rep == nil {
			return err
		}
		return replicar(ctx, rep, log)
	}
	log.InfoContext(ctx, "publicando la outbox", "vault", cfg.VaultDir, "intervalo", intervalo.String())
	return pub.Vigilar(ctx, *intervalo)
}

func bootstrapVault(ctx context.Context, args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("bootstrap-vault", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := platform.LoadConfig()
	if err != nil {
		return err
	}
	if err := cfg.Requerir("VAULT_DIR"); err != nil {
		return err
	}
	log := platform.NewLogger(stderr)

	escritos, err := app.BootstrapVault(ctx, vault.Store{Dir: cfg.VaultDir})
	for _, f := range escritos {
		log.InfoContext(ctx, "fichero creado", "vault", cfg.VaultDir, "fichero", f)
	}
	if err != nil {
		return err
	}
	log.InfoContext(ctx, "vault preparado", "vault", cfg.VaultDir, "creados", len(escritos))
	return nil
}

func publishNextcloud(ctx context.Context, args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("publish-nextcloud", flag.ContinueOnError)
	fs.SetOutput(stderr)
	vigilar := fs.Bool("vigilar", false, "replicar periódicamente hasta recibir SIGINT/SIGTERM")
	intervalo := fs.Duration("intervalo", 5*time.Minute, "intervalo entre réplicas con -vigilar")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := platform.LoadConfig()
	if err != nil {
		return err
	}
	log := platform.NewLogger(stderr)
	rep, err := replicadorNextcloud(cfg, log)
	if err != nil {
		return err
	}
	if !*vigilar {
		return replicar(ctx, rep, log)
	}
	log.InfoContext(ctx, "replicando el vault en Nextcloud", "destino", rep.Destino.Nombre(), "intervalo", intervalo.String())
	for {
		if err := replicar(ctx, rep, log); err != nil && ctx.Err() == nil {
			log.ErrorContext(ctx, "réplica del vault con errores", "error", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(*intervalo):
		}
	}
}

// replicadorNextcloud monta la réplica del vault en Nextcloud (ADR 0003).
func replicadorNextcloud(cfg platform.Config, log *slog.Logger) (*app.Replicador, error) {
	if err := cfg.Requerir("VAULT_DIR", "NEXTCLOUD_URL", "NEXTCLOUD_USER", "NEXTCLOUD_PASSWORD", "NEXTCLOUD_DIR"); err != nil {
		return nil, err
	}
	return &app.Replicador{
		Dir: cfg.VaultDir,
		Destino: &nextcloud.Cliente{
			URL:      cfg.NextcloudURL,
			Usuario:  cfg.NextcloudUser,
			Password: cfg.NextcloudPassword,
			Carpeta:  cfg.NextcloudDir,
		},
		Log: log,
	}, nil
}

func replicar(ctx context.Context, rep *app.Replicador, log *slog.Logger) error {
	res, err := rep.Replicar(ctx)
	log.InfoContext(ctx, "vault replicado", "destino", rep.Destino.Nombre(),
		"ficheros", res.Ficheros, "subidos", res.Subidos, "iguales", res.Iguales,
		"carpetas", res.Carpetas, "borrados", res.Borrados, "fallidos", res.Fallidos)
	return err
}
