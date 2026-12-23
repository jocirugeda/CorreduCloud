package platform

import (
	"errors"
	"slices"
	"testing"
)

func TestCanalesNextcloud(t *testing.T) {
	for _, tc := range []struct {
		canales, markdownDir, dsn string
		want                      []string
		err                       bool
	}{
		{"", "", "", []string{CanalObsidian}, false},
		{"", "/data/md", "", []string{CanalObsidian, CanalMarkdown}, false},
		{"", "/data/md", "postgres://x", []string{CanalObsidian, CanalMarkdown, CanalContactos}, false},
		{"markdown", "/data/md", "", []string{CanalMarkdown}, false},
		{" Obsidian , markdown, obsidian ", "", "", []string{CanalObsidian, CanalMarkdown}, false},
		{"contactos", "", "", []string{CanalContactos}, false},
		{"obsidian, IA_LOCAL", "", "", []string{CanalObsidian, CanalIALocal}, false},
		{"wiki", "", "", nil, true},
		{" , ", "", "", nil, true},
	} {
		got, err := Config{NextcloudCanales: tc.canales, MarkdownDir: tc.markdownDir, DBDSN: tc.dsn, ContactosConfigurados: true}.CanalesNextcloud()
		if (err != nil) != tc.err || !slices.Equal(got, tc.want) {
			t.Errorf("NEXTCLOUD_CANALES=%q MARKDOWN_DIR=%q: %v, %v; want %v", tc.canales, tc.markdownDir, got, err, tc.want)
		}
	}
	// Sin NEXTCLOUD_CONTACTOS_LIBRETA, contactos no entra por defecto.
	if got, _ := (Config{DBDSN: "postgres://x"}).CanalesNextcloud(); !slices.Equal(got, []string{CanalObsidian}) {
		t.Errorf("contactos sin configurar: %v", got)
	}
}

func TestNextcloudIADir(t *testing.T) {
	t.Setenv("EIAC_MAX_MB", "")
	for valor, want := range map[string]string{"ia": "ia", "": ""} {
		t.Setenv("NEXTCLOUD_IA_DIR", valor)
		if c, err := LoadConfig(); err != nil || c.NextcloudIADir != want {
			t.Errorf("NEXTCLOUD_IA_DIR=%q: %q, %v", valor, c.NextcloudIADir, err)
		}
	}
}

func TestPrivacidadIALocal(t *testing.T) {
	t.Setenv("EIAC_MAX_MB", "")
	for valor, want := range map[string]string{
		"":               PrivacidadMinimizada,
		" Seudonimizada": PrivacidadSeudonimizada,
		"minimizada":     PrivacidadMinimizada,
	} {
		t.Setenv("IA_LOCAL_PRIVACIDAD", valor)
		cfg, err := LoadConfig()
		if err != nil || cfg.IALocalPrivacidad != want {
			t.Errorf("IA_LOCAL_PRIVACIDAD=%q: %q, %v (quiero %q)", valor, cfg.IALocalPrivacidad, err, want)
		}
	}
	t.Setenv("IA_LOCAL_PRIVACIDAD", "ninguna")
	if _, err := LoadConfig(); !errors.Is(err, ErrConfig) {
		t.Errorf("IA_LOCAL_PRIVACIDAD inválida: %v", err)
	}
}
