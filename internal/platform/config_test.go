package platform

import (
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
