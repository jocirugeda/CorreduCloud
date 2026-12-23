package main

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/jocirugeda/CorreduCloud/internal/app"
	"github.com/jocirugeda/CorreduCloud/internal/platform"
	"github.com/jocirugeda/CorreduCloud/internal/ports"
)

type corpusFalso struct{}

func (corpusFalso) CorpusIA(context.Context) (ports.CorpusIA, error) { return ports.CorpusIA{}, nil }

func cfgCanales(canales string) platform.Config {
	return platform.Config{
		DBDSN:             "postgres://x",
		VaultDir:          "/data/vault",
		MarkdownDir:       "/data/markdown",
		IALocalDir:        "/data/ia",
		IALocalPrivacidad: platform.PrivacidadMinimizada,
		NextcloudURL:      "http://nextcloud",
		NextcloudUser:     "correducloud",
		NextcloudPassword: "x",
		NextcloudDir:      "eiac",
		NextcloudMDDir:    "markEiac",
		NextcloudIADir:    "ia-local",
		NextcloudCanales:  canales,
	}
}

// resumen describe cada canal: nombre, si genera y la carpeta a la que replica.
func resumen(cs []canalPublicacion) string {
	var b strings.Builder
	for _, c := range cs {
		b.WriteString(c.nombre)
		if c.exportar != nil || c.ia != nil {
			b.WriteString("+gen")
		}
		if c.rep != nil {
			b.WriteString(">" + strings.TrimPrefix(c.rep.Destino.Nombre(), "http://nextcloud/correducloud/"))
			if c.ia != nil && c.rep.Marca != app.MarcaIALocal {
				b.WriteString("(marca " + c.rep.Marca + ")")
			}
		}
		b.WriteString(" ")
	}
	return strings.TrimSpace(b.String())
}

func TestMontarCanalesIALocal(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, tc := range []struct {
		nombre       string
		canales      string
		solo         string
		conNextcloud bool
		want         string
	}{
		{"por defecto la wiki solo se genera", "", "", true, "obsidian>eiac markdown+gen>markEiac ia_local+gen"},
		{"ia_local en NEXTCLOUD_CANALES se replica", "obsidian,ia_local", "", true, "obsidian>eiac ia_local+gen>ia-local markdown+gen"},
		{"sin Nextcloud solo se genera", "ia_local", "", false, "markdown+gen ia_local+gen"},
		{"-canal ia_local", "", platform.CanalIALocal, true, "ia_local+gen>ia-local"},
		{"export-ia", "", platform.CanalIALocal, false, "ia_local+gen"},
	} {
		got, err := montarCanales(cfgCanales(tc.canales), log, tc.solo, tc.conNextcloud, nil, corpusFalso{})
		if err != nil {
			t.Errorf("%s: %v", tc.nombre, err)
			continue
		}
		if r := resumen(got); r != tc.want {
			t.Errorf("%s: %q; want %q", tc.nombre, r, tc.want)
		}
	}
}

func TestMontarCanalesIALocalErrores(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	// Sin base de datos no hay wiki que replicar.
	if _, err := montarCanales(cfgCanales("ia_local"), log, "", true, nil, nil); err == nil || !strings.Contains(err.Error(), "DB_DSN") {
		t.Errorf("sin corpus: %v", err)
	}
	// La carpeta de la wiki no puede solaparse con la de otro canal replicado.
	cfg := cfgCanales("markdown,ia_local")
	cfg.NextcloudIADir = "markEiac/ia"
	if _, err := montarCanales(cfg, log, "", true, nil, corpusFalso{}); err == nil || !strings.Contains(err.Error(), "NEXTCLOUD_IA_DIR") {
		t.Errorf("carpetas solapadas: %v", err)
	}
	// Si no se replica markdown, la misma carpeta no choca con nada.
	cfg.NextcloudCanales = "obsidian,ia_local"
	if _, err := montarCanales(cfg, log, "", true, nil, corpusFalso{}); err != nil {
		t.Errorf("sin solape real: %v", err)
	}
	// Carpeta desactivada (CORREDU_NC_IA_DIR=) con el canal pedido: error,
	// no una réplica sin compartir; sin pedirlo, solo se genera.
	cfg = cfgCanales("obsidian,ia_local")
	cfg.NextcloudIADir = ""
	if _, err := montarCanales(cfg, log, "", true, nil, corpusFalso{}); err == nil || !strings.Contains(err.Error(), "NEXTCLOUD_IA_DIR") {
		t.Errorf("carpeta vacía: %v", err)
	}
	cfg.NextcloudCanales = "obsidian"
	if got, err := montarCanales(cfg, log, "", true, nil, corpusFalso{}); err != nil || resumen(got) != "obsidian>eiac markdown+gen ia_local+gen" {
		t.Errorf("carpeta vacía sin pedir el canal: %q, %v", resumen(got), err)
	}
	// La wiki no necesita VAULT_DIR.
	cfg = cfgCanales("")
	cfg.VaultDir, cfg.MarkdownDir = "", ""
	if _, err := montarCanales(cfg, log, platform.CanalIALocal, true, nil, corpusFalso{}); err != nil {
		t.Errorf("sin VAULT_DIR: %v", err)
	}
}
