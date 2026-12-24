// Command correducloud es el back-end de integración EIAC → vault de Obsidian.
//
// Subcomandos: ingest | serve | worker | bootstrap-vault | export-markdown |
// export-ia | publish-nextcloud | reprocess.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"strings"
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
	"github.com/jocirugeda/CorreduCloud/internal/render"
)

const usage = `uso: correducloud <subcomando>

subcomandos:
  ingest                procesa los ficheros EIAC del buzón (EIAC_INBOX)
                        -vigilar: repite cada -intervalo (por defecto 1m)
  serve                 API REST de administración
  worker                publica la outbox en el vault de Obsidian (VAULT_DIR)
                        -una-vez: vacía la outbox y termina
                        -intervalo: espera entre pasadas (por defecto 5s)
                        con MARKDOWN_DIR, genera además la versión Markdown puro
                        con NEXTCLOUD_URL, replica además en Nextcloud (NEXTCLOUD_CANALES)
                        con IA_LOCAL_DIR, genera además la wiki para la IA local
                        (y la replica si NEXTCLOUD_CANALES incluye ia_local)
  bootstrap-vault       crea la estructura del vault, su configuración y los paneles
  export-markdown       genera la versión Markdown puro del vault en MARKDOWN_DIR
  export-ia             genera en IA_LOCAL_DIR la wiki de la cartera para una IA local
                        (canal IA_LOCAL), con los datos personales minimizados
                        según IA_LOCAL_PRIVACIDAD (minimizada o seudonimizada)
                        -forzar: aunque borre más de la mitad del directorio
  publish-nextcloud     replica en Nextcloud por WebDAV el vault (NEXTCLOUD_DIR),
                        con MARKDOWN_DIR la versión Markdown puro (NEXTCLOUD_MD_DIR)
                        y, con DB_DSN, sincroniza por CardDAV la agenda de contactos
                        (NEXTCLOUD_CONTACTOS_LIBRETA)
                        y, con ia_local en NEXTCLOUD_CANALES, la wiki para la IA
                        local (NEXTCLOUD_IA_DIR)
                        -canal: solo obsidian, markdown, contactos o ia_local
                        -vigilar: repite cada -intervalo (por defecto 5m)
                        -forzar: aunque borre más de la mitad del destino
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
	case "export-markdown":
		return exportMarkdown(ctx, args[1:], stderr)
	case "export-ia":
		return exportIA(ctx, args[1:], stderr)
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

	repo := postgres.NewRepository(pool)
	pub := &app.Publicador{
		Repo:  repo,
		Vault: vault.Store{Dir: cfg.VaultDir},
		Log:   log,
	}
	var canales []canalPublicacion
	if cfg.ReplicaNextcloud() || cfg.MarkdownDir != "" || cfg.IALocalDir != "" {
		if canales, err = montarCanales(cfg, log, "", cfg.ReplicaNextcloud(), repo, repo); err != nil {
			return err
		}
		pub.TrasPublicar = func(ctx context.Context) error { return publicarCanales(ctx, canales, log) }
	}
	if *unaVez {
		res, err := pub.Vaciar(ctx)
		log.InfoContext(ctx, "outbox publicada", "vault", cfg.VaultDir,
			"eventos", res.Eventos, "publicados", res.Publicados, "fallidos", res.Fallidos)
		if len(canales) == 0 {
			return err
		}
		// También con fallos parciales: lo publicado se replica igualmente.
		return errors.Join(err, publicarCanales(ctx, canales, log))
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
		log.InfoContext(ctx, "fichero fijo escrito (nuevo o versión anterior sin editar)", "vault", cfg.VaultDir, "fichero", f)
	}
	if err != nil {
		return err
	}
	log.InfoContext(ctx, "vault preparado", "vault", cfg.VaultDir, "escritos", len(escritos))
	return nil
}

func publishNextcloud(ctx context.Context, args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("publish-nextcloud", flag.ContinueOnError)
	fs.SetOutput(stderr)
	vigilar := fs.Bool("vigilar", false, "replicar periódicamente hasta recibir SIGINT/SIGTERM")
	intervalo := fs.Duration("intervalo", 5*time.Minute, "intervalo entre réplicas con -vigilar")
	forzar := fs.Bool("forzar", false, "replicar aunque se borre más de la mitad de los ficheros del destino (y, en markdown e ia_local, del directorio local generado)")
	canal := fs.String("canal", "", "replicar solo este canal: obsidian, markdown, contactos o ia_local (por defecto, NEXTCLOUD_CANALES)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := platform.LoadConfig()
	if err != nil {
		return err
	}
	log := platform.NewLogger(stderr)
	if err := cfg.Requerir("NEXTCLOUD_URL"); err != nil {
		return err
	}
	// La agenda de contactos y la wiki de la IA se leen de la base de datos.
	var agenda ports.AgendaRepo
	var corpus ports.CorpusIARepo
	pedidos := []string{*canal}
	if *canal == "" {
		if nombres, err := cfg.CanalesNextcloud(); err == nil {
			pedidos = nombres
		}
	}
	conContactos := slices.Contains(pedidos, platform.CanalContactos)
	conIA := slices.Contains(pedidos, platform.CanalIALocal)
	if cfg.DBDSN != "" && (conContactos || conIA) {
		pool, err := postgres.Open(ctx, cfg.DBDSN)
		if err != nil {
			return err
		}
		defer pool.Close()
		repo := postgres.NewRepository(pool)
		if conContactos {
			agenda = repo
		}
		if conIA {
			corpus = repo
		}
	}
	canales, err := montarCanales(cfg, log, *canal, true, agenda, corpus)
	if err != nil {
		return err
	}
	for _, c := range canales {
		if c.contactos != nil {
			c.contactos.Forzar = *forzar
		}
		if c.ia != nil {
			c.ia.Forzar = *forzar
		}
		if c.rep != nil {
			c.rep.Forzar = *forzar
		}
		if c.exportar != nil {
			c.exportar.Forzar = *forzar
		}
	}
	if !*vigilar {
		return publicarCanales(ctx, canales, log)
	}
	log.InfoContext(ctx, "replicando en Nextcloud", "canales", len(canales), "intervalo", intervalo.String())
	for {
		if err := publicarCanales(ctx, canales, log); err != nil && ctx.Err() == nil {
			log.ErrorContext(ctx, "réplica del vault con errores", "error", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(*intervalo):
		}
	}
}

// canalPublicacion es un canal de publicación fuera de VAULT_DIR: el vault
// tal cual (obsidian, ADR 0003), su versión Markdown puro (markdown, ADR
// 0004), la agenda (contactos, ADR 0005) o la wiki para la IA local
// (ia_local, ADR 0006 y 0008). Los de ficheros se generan, si hace falta, y
// se replican en Nextcloud.
type canalPublicacion struct {
	nombre   string
	exportar *app.ExportadorMarkdown // canal markdown: genera MARKDOWN_DIR antes de replicar
	rep      *app.Replicador         // nil: solo se genera (sin NEXTCLOUD_URL o sin pedirlo)
	// canal contactos: sincroniza la agenda por CardDAV (F6, ADR 0005).
	contactos *app.SincronizadorContactos
	// canal ia_local: genera la wiki para la IA local (ADR 0006) antes de
	// replicarla, si se pide, en NEXTCLOUD_IA_DIR (ADR 0008).
	ia *app.ExportadorIA
}

// montarCanales prepara los canales configurados (o solo, si se indica). Sin
// conNextcloud solo monta la generación local (Markdown o wiki de la IA).
//
// La versión Markdown se genera siempre que haya MARKDOWN_DIR (y no se pida
// solo otro canal), aunque NEXTCLOUD_CANALES no la replique. Igual la wiki de
// la IA con IA_LOCAL_DIR y corpus: se genera siempre, y solo se replica si
// ia_local está en NEXTCLOUD_CANALES (o es solo).
//
// Los canales contactos e ia_local leen de la base de datos (agenda y
// corpus): sin ella (sin DB_DSN) es un error pedirlos.
func montarCanales(cfg platform.Config, log *slog.Logger, solo string, conNextcloud bool, agenda ports.AgendaRepo, corpus ports.CorpusIARepo) ([]canalPublicacion, error) {
	var nombres []string
	if solo != "" {
		if !platform.CanalValido(solo) {
			return nil, fmt.Errorf("-canal: %q no es obsidian, markdown, contactos ni ia_local", solo)
		}
		nombres = []string{solo}
	} else if conNextcloud {
		var err error
		if nombres, err = cfg.CanalesNextcloud(); err != nil {
			return nil, err
		}
	}
	replicar := map[string]bool{}
	for _, n := range nombres {
		replicar[n] = conNextcloud
	}
	if solo == "" {
		if cfg.MarkdownDir != "" && !slices.Contains(nombres, platform.CanalMarkdown) {
			nombres = append(nombres, platform.CanalMarkdown) // solo se genera
		}
		if cfg.IALocalDir != "" && corpus != nil && !slices.Contains(nombres, platform.CanalIALocal) {
			nombres = append(nombres, platform.CanalIALocal) // solo se genera
		}
	}
	// El vault hace falta para obsidian y para generar la versión Markdown.
	if slices.ContainsFunc(nombres, func(n string) bool { return n == platform.CanalObsidian || n == platform.CanalMarkdown }) {
		if err := cfg.Requerir("VAULT_DIR"); err != nil {
			return nil, err
		}
	}
	if conNextcloud && slices.ContainsFunc(nombres, func(n string) bool { return replicar[n] }) {
		if err := cfg.Requerir("NEXTCLOUD_URL", "NEXTCLOUD_USER", "NEXTCLOUD_PASSWORD"); err != nil {
			return nil, err
		}
		if err := carpetasDistintas(cfg, replicar); err != nil {
			return nil, err
		}
	}
	var canales []canalPublicacion
	for _, n := range nombres {
		c := canalPublicacion{nombre: n}
		var dir, carpeta, marca string
		switch n {
		case platform.CanalContactos:
			if !replicar[n] {
				continue
			}
			if agenda == nil {
				return nil, errors.New("canal contactos: falta DB_DSN (la agenda se lee de la base de datos)")
			}
			libreta := &nextcloud.Libreta{
				URL:           cfg.NextcloudURL,
				Usuario:       cfg.NextcloudUser,
				Password:      cfg.NextcloudPassword,
				Libreta:       cfg.NextcloudContactosLibreta,
				NombreVisible: "Clientes CorreduCloud",
				Grupo:         cfg.NextcloudContactosGrupo,
			}
			if err := libreta.Validar(); err != nil {
				return nil, err
			}
			avisarHTTP(log, cfg.NextcloudURL, libreta.Nombre())
			c.contactos = &app.SincronizadorContactos{Repo: agenda, Agenda: libreta, Log: log}
			canales = append(canales, c)
			continue
		case platform.CanalIALocal:
			if replicar[n] && cfg.NextcloudIADir == "" {
				return nil, errors.New("canal ia_local: NEXTCLOUD_IA_DIR está vacía (en el compose, CORREDU_NC_IA_DIR=); quita ia_local de NEXTCLOUD_CANALES o define la carpeta")
			}
			var err error
			if c, err = canalIA(cfg, corpus); err != nil {
				return nil, err
			}
			dir, carpeta, marca = cfg.IALocalDir, cfg.NextcloudIADir, app.MarcaIALocal
		case platform.CanalMarkdown:
			if err := cfg.Requerir("MARKDOWN_DIR"); err != nil {
				return nil, fmt.Errorf("canal markdown: %w", err)
			}
			c.exportar = &app.ExportadorMarkdown{Vault: cfg.VaultDir, Dir: cfg.MarkdownDir, Log: log}
			dir, carpeta, marca = cfg.MarkdownDir, cfg.NextcloudMDDir, app.MarcaMarkdownPuro
		default: // obsidian
			dir, carpeta, marca = cfg.VaultDir, cfg.NextcloudDir, ".obsidian"
		}
		if replicar[n] {
			destino := &nextcloud.Cliente{
				URL:      cfg.NextcloudURL,
				Usuario:  cfg.NextcloudUser,
				Password: cfg.NextcloudPassword,
				Carpeta:  carpeta,
			}
			if err := destino.Validar(); err != nil {
				return nil, err
			}
			avisarHTTP(log, cfg.NextcloudURL, destino.Nombre())
			c.rep = &app.Replicador{Dir: dir, Destino: destino, Log: log, Marca: marca}
		}
		if c.exportar != nil || c.rep != nil || c.ia != nil {
			canales = append(canales, c)
		}
	}
	return canales, nil
}

// avisarHTTP avisa si la contraseña de Nextcloud viajaría sin cifrar.
func avisarHTTP(log *slog.Logger, raiz, destino string) {
	if u, _ := url.Parse(raiz); u != nil && u.Scheme == "http" && !esLocal(u.Hostname()) {
		log.Warn("NEXTCLOUD_URL usa http: la contraseña viaja sin cifrar; usa https", "destino", destino)
	}
}

// carpetasDistintas comprueba que las carpetas de Nextcloud de los canales de
// ficheros que se replican no se solapen: cada réplica borraría lo de la otra.
func carpetasDistintas(cfg platform.Config, replicar map[string]bool) error {
	type carpeta struct{ variable, valor string }
	var usadas []carpeta
	for _, c := range []struct {
		canal string
		carpeta
	}{
		{platform.CanalObsidian, carpeta{"NEXTCLOUD_DIR", cfg.NextcloudDir}},
		{platform.CanalMarkdown, carpeta{"NEXTCLOUD_MD_DIR", cfg.NextcloudMDDir}},
		{platform.CanalIALocal, carpeta{"NEXTCLOUD_IA_DIR", cfg.NextcloudIADir}},
	} {
		if !replicar[c.canal] {
			continue
		}
		for _, u := range usadas {
			if carpetasSolapadas(u.valor, c.valor) {
				return fmt.Errorf("%s (%q) y %s (%q) deben ser carpetas distintas y no una dentro de otra: cada réplica borraría lo de la otra",
					u.variable, u.valor, c.variable, c.valor)
			}
		}
		usadas = append(usadas, c.carpeta)
	}
	return nil
}

// canalIA monta la generación del canal ia_local: la wiki se lee de la base
// de datos.
func canalIA(cfg platform.Config, corpus ports.CorpusIARepo) (canalPublicacion, error) {
	if err := cfg.Requerir("IA_LOCAL_DIR"); err != nil {
		return canalPublicacion{}, fmt.Errorf("canal ia_local: %w", err)
	}
	if corpus == nil {
		return canalPublicacion{}, errors.New("canal ia_local: falta DB_DSN (la wiki se lee de la base de datos)")
	}
	return canalPublicacion{nombre: platform.CanalIALocal, ia: &app.ExportadorIA{
		Repo:       corpus,
		Dir:        cfg.IALocalDir,
		Privacidad: render.PrivacidadIA(cfg.IALocalPrivacidad),
		Excluir:    []string{cfg.VaultDir, cfg.MarkdownDir, cfg.EIACInbox},
	}}, nil
}

// carpetasSolapadas indica si dos carpetas de Nextcloud son la misma o una
// está dentro de la otra. Compara las cadenas tal cual: es fiable porque
// Cliente.Validar (que se llama después) rechaza segmentos vacíos, "." y "..".
func carpetasSolapadas(a, b string) bool {
	a, b = strings.Trim(a, "/")+"/", strings.Trim(b, "/")+"/"
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

// publicarCanales genera y replica cada canal; un canal con errores no
// impide los demás.
func publicarCanales(ctx context.Context, canales []canalPublicacion, log *slog.Logger) error {
	var errs []error
	for _, c := range canales {
		if c.ia != nil {
			res, err := c.ia.Exportar(ctx)
			log.InfoContext(ctx, "wiki para la IA local generada", "dir", c.ia.Dir, "privacidad", c.ia.Privacidad,
				"ficheros", res.Ficheros, "clientes", res.Clientes, "polizas", res.Polizas,
				"escritos", res.Escritos, "bytes_escritos", res.BytesEscritos, "iguales", res.Iguales, "borrados", res.Borrados)
			switch {
			case errors.Is(err, app.ErrCorpusVacio):
				// Instalación nueva o BD equivocada: no se toca la wiki ni su
				// réplica, y no es un fallo que deba repetir la réplica de los
				// demás canales.
				log.WarnContext(ctx, "wiki para la IA local sin generar", "dir", c.ia.Dir, "motivo", err.Error())
				continue
			case err != nil:
				errs = append(errs, fmt.Errorf("canal %s: %w", c.nombre, err))
				continue // no se replica una wiki a medias
			}
		}
		if c.contactos != nil {
			res, err := c.contactos.Sincronizar(ctx)
			log.InfoContext(ctx, "agenda de contactos en Nextcloud", "libreta", c.contactos.Agenda.Nombre(),
				"personas", res.Personas, "subidas", res.Subidas, "iguales", res.Iguales,
				"borradas", res.Borradas, "fallidas", res.Fallidas)
			if err != nil {
				errs = append(errs, fmt.Errorf("canal %s: %w", c.nombre, err))
			}
			continue
		}
		if c.exportar != nil {
			res, err := c.exportar.Exportar(ctx)
			log.InfoContext(ctx, "versión Markdown generada", "dir", c.exportar.Dir,
				"notas", res.Notas, "ficheros", res.Ficheros, "escritos", res.Escritos, "bytes_escritos", res.BytesEscritos,
				"iguales", res.Iguales, "borrados", res.Borrados, "paneles", res.Paneles, "partes_paneles", res.PartesPaneles,
				"enlaces", res.Enlaces, "sin_resolver", res.SinResolver)
			if err != nil {
				errs = append(errs, fmt.Errorf("canal %s: %w", c.nombre, err))
				continue // no se replica una versión a medias
			}
		}
		if c.rep != nil {
			res, err := c.rep.Replicar(ctx)
			log.InfoContext(ctx, "réplica en Nextcloud", "canal", c.nombre, "destino", c.rep.Destino.Nombre(),
				"ficheros", res.Ficheros, "subidos", res.Subidos, "bytes_subidos", res.BytesSubidos, "iguales", res.Iguales,
				"carpetas", res.Carpetas, "borrados", res.Borrados, "fallidos", res.Fallidos)
			if err != nil {
				errs = append(errs, fmt.Errorf("canal %s: %w", c.nombre, err))
			}
		}
	}
	return errors.Join(errs...)
}

func exportMarkdown(ctx context.Context, args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("export-markdown", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := platform.LoadConfig()
	if err != nil {
		return err
	}
	if err := cfg.Requerir("VAULT_DIR", "MARKDOWN_DIR"); err != nil {
		return err
	}
	log := platform.NewLogger(stderr)
	canales, err := montarCanales(cfg, log, platform.CanalMarkdown, false, nil, nil)
	if err != nil {
		return err
	}
	return publicarCanales(ctx, canales, log)
}

func exportIA(ctx context.Context, args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("export-ia", flag.ContinueOnError)
	fs.SetOutput(stderr)
	forzar := fs.Bool("forzar", false, "generar aunque se borre más de la mitad de los ficheros de IA_LOCAL_DIR")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := platform.LoadConfig()
	if err != nil {
		return err
	}
	if err := cfg.Requerir("DB_DSN", "IA_LOCAL_DIR"); err != nil {
		return err
	}
	log := platform.NewLogger(stderr)
	pool, err := postgres.Open(ctx, cfg.DBDSN)
	if err != nil {
		return err
	}
	defer pool.Close()
	canales, err := montarCanales(cfg, log, platform.CanalIALocal, false, nil, postgres.NewRepository(pool))
	if err != nil {
		return err
	}
	canales[0].ia.Forzar = *forzar
	return publicarCanales(ctx, canales, log)
}

// esLocal indica si el host es la propia máquina o un contenedor de la misma
// red de Docker (sin punto en el nombre).
func esLocal(host string) bool {
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate()
	}
	return host == "localhost" || !strings.Contains(host, ".")
}
