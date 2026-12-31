package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"minas-go/internal/config"
)

func TestOpenWithSystemAppDownloadsCachesAndOpens(t *testing.T) {
	dir := t.TempDir()
	svc := NewWithPaths(config.Paths{Root: dir, ConfigFile: filepath.Join(dir, "config.json")})
	rootPath := "/home/u1/pool0/data"
	st := svc.fileState()
	st.mu.Lock()
	st.roots = []FileRoot{{Name: "存储空间", Path: rootPath, AliasRoot: "/home/u1", DataDir: "/pool0/data"}}
	st.rootsAt = time.Now()
	st.mu.Unlock()

	downloads := 0
	var openedPaths []string
	svc.filePreviewDownloader = func(ctx context.Context, devicePath, destPath string, size int64) error {
		downloads++
		if devicePath != rootPath+"/docs/report.pdf" {
			t.Errorf("downloader devicePath = %s", devicePath)
		}
		return os.WriteFile(destPath, make([]byte, size), 0o644)
	}
	svc.systemFileOpener = func(localPath string) error {
		openedPaths = append(openedPaths, localPath)
		return nil
	}

	entry := FileEntry{Path: rootPath + "/docs/report.pdf", Name: "report.pdf", SizeBytes: 120}
	ctx := context.Background()
	if err := svc.OpenWithSystemApp(ctx, entry); err != nil {
		t.Fatalf("first OpenWithSystemApp error = %v", err)
	}
	if downloads != 1 || len(openedPaths) != 1 {
		t.Fatalf("first open downloads=%d opened=%d", downloads, len(openedPaths))
	}
	if filepath.Base(openedPaths[0]) != "report.pdf" {
		t.Fatalf("opened path = %s", openedPaths[0])
	}
	if _, err := os.Stat(openedPaths[0]); err != nil {
		t.Fatalf("cached file not written: %v", err)
	}

	if err := svc.OpenWithSystemApp(ctx, entry); err != nil {
		t.Fatalf("second OpenWithSystemApp error = %v", err)
	}
	if downloads != 1 || len(openedPaths) != 2 {
		t.Fatalf("cache hit expected downloads=1 opened=2, got %d/%d", downloads, len(openedPaths))
	}

	entry.SizeBytes = 150
	if err := svc.OpenWithSystemApp(ctx, entry); err != nil {
		t.Fatalf("size-changed OpenWithSystemApp error = %v", err)
	}
	if downloads != 2 {
		t.Fatalf("size change should redownload, downloads=%d", downloads)
	}

	var appErr *AppError
	err := svc.OpenWithSystemApp(ctx, FileEntry{Path: "/etc/passwd", Name: "passwd"})
	if !errors.As(err, &appErr) || appErr.Code != "FILE_PATH" {
		t.Fatalf("outside-root error = %v, want AppError FILE_PATH", err)
	}
	if err := svc.OpenWithSystemApp(ctx, FileEntry{Path: rootPath, Name: "data", IsDir: true}); err == nil {
		t.Fatal("directory should be rejected")
	}
}
