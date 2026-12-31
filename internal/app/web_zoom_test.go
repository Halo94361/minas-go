package app

import (
	"context"
	"path/filepath"
	"testing"

	"minas-go/internal/config"
)

func TestWebZoomPersistenceAndConfigMerge(t *testing.T) {
	dir := t.TempDir()
	paths := config.Paths{Root: dir, ConfigFile: filepath.Join(dir, "config.json")}
	cfg := config.Default()
	cfg.DownloadDir = `D:\KeepDir`
	cfg.WebZoom = 65
	if err := config.Save(paths.ConfigFile, cfg); err != nil {
		t.Fatal(err)
	}
	svc := NewWithPaths(paths)
	ctx := context.Background()

	z, err := svc.WebZoom(ctx)
	if err != nil || z != 0.65 {
		t.Fatalf("WebZoom = %v err=%v, want 0.65", z, err)
	}
	if err := svc.SaveWebZoom(ctx, 0.7); err != nil {
		t.Fatalf("SaveWebZoom error = %v", err)
	}
	svc2 := NewWithPaths(paths)
	z2, err := svc2.WebZoom(ctx)
	if err != nil || z2 != 0.7 {
		t.Fatalf("reloaded WebZoom = %v err=%v, want 0.7", z2, err)
	}
	reloaded, err := config.Load(paths.ConfigFile)
	if err != nil || reloaded.DownloadDir != `D:\KeepDir` {
		t.Fatalf("SaveWebZoom dropped other config fields: %+v err=%v", reloaded, err)
	}

	// 越界收敛到 50% 与 200%。
	if err := svc2.SaveWebZoom(ctx, 0.2); err != nil {
		t.Fatal(err)
	}
	if z, _ := svc2.WebZoom(ctx); z != 0.5 {
		t.Fatalf("lower clamp = %v, want 0.5", z)
	}
	if err := svc2.SaveWebZoom(ctx, 3.0); err != nil {
		t.Fatal(err)
	}
	if z, _ := svc2.WebZoom(ctx); z != 2.0 {
		t.Fatalf("upper clamp = %v, want 2.0", z)
	}
}
