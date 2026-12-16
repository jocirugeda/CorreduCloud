package platform

import (
	"slices"
	"testing"
)

func TestCanalesNextcloud(t *testing.T) {
	for _, tc := range []struct {
		canales, markdownDir string
		want                 []string
		err                  bool
	}{
		{"", "", []string{CanalObsidian}, false},
		{"", "/data/md", []string{CanalObsidian, CanalMarkdown}, false},
		{"markdown", "/data/md", []string{CanalMarkdown}, false},
		{" Obsidian , markdown, obsidian ", "", []string{CanalObsidian, CanalMarkdown}, false},
		{"wiki", "", nil, true},
		{" , ", "", nil, true},
	} {
		got, err := Config{NextcloudCanales: tc.canales, MarkdownDir: tc.markdownDir}.CanalesNextcloud()
		if (err != nil) != tc.err || !slices.Equal(got, tc.want) {
			t.Errorf("NEXTCLOUD_CANALES=%q MARKDOWN_DIR=%q: %v, %v; want %v", tc.canales, tc.markdownDir, got, err, tc.want)
		}
	}
}
