package config

import (
	"path/filepath"
	"testing"
)

func TestWebZoomNormalizeAndSaveRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := Default()
	cfg.DownloadDir = `D:\Downloads`
	cfg.WebZoom = 65
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.WebZoom != 65 || loaded.DownloadDir != `D:\Downloads` {
		t.Fatalf("loaded WebZoom/DownloadDir = %d %q", loaded.WebZoom, loaded.DownloadDir)
	}

	for in, want := range map[int]int{0: 80, -10: 80, 30: 50, 45: 50, 50: 50, 80: 80, 200: 200, 250: 200} {
		c := Default()
		c.WebZoom = in
		c.Normalize()
		if c.WebZoom != want {
			t.Fatalf("Normalize WebZoom %d = %d, want %d", in, c.WebZoom, want)
		}
	}
}
