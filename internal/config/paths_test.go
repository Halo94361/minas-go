package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPortablePathsOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(DataDirEnv, dir)
	paths, err := PortablePaths()
	if err != nil {
		t.Fatalf("PortablePaths() error = %v", err)
	}
	if paths.Root != dir {
		t.Fatalf("Root = %q, want %q", paths.Root, dir)
	}
	if want := filepath.Join(dir, "config.json"); paths.ConfigFile != want {
		t.Fatalf("ConfigFile = %q, want %q", paths.ConfigFile, want)
	}
	if want := filepath.Join(dir, "cache"); paths.CacheDir != want {
		t.Fatalf("CacheDir = %q, want %q", paths.CacheDir, want)
	}
	if want := filepath.Join(dir, "logs"); paths.LogDir != want {
		t.Fatalf("LogDir = %q, want %q", paths.LogDir, want)
	}
}

func TestPortablePathsDefaultUsesExecutableDir(t *testing.T) {
	t.Setenv(DataDirEnv, "")
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable() error = %v", err)
	}
	abs, err := filepath.Abs(exe)
	if err != nil {
		t.Fatalf("filepath.Abs() error = %v", err)
	}
	paths, err := PortablePaths()
	if err != nil {
		t.Fatalf("PortablePaths() error = %v", err)
	}
	if want := filepath.Dir(abs); paths.Root != want {
		t.Fatalf("Root = %q, want executable dir %q", paths.Root, want)
	}
}

func TestDefaultCertDirOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(CertDirEnv, dir)
	if got := DefaultCertDir(); got != dir {
		t.Fatalf("DefaultCertDir() = %q, want %q", got, dir)
	}
}

func TestEnsureDirs(t *testing.T) {
	dir := t.TempDir()
	paths := Paths{
		Root:     dir,
		CacheDir: filepath.Join(dir, "cache"),
		LogDir:   filepath.Join(dir, "logs"),
	}
	if err := paths.EnsureCacheDir(); err != nil {
		t.Fatalf("EnsureCacheDir() error = %v", err)
	}
	if err := paths.EnsureLogDir(); err != nil {
		t.Fatalf("EnsureLogDir() error = %v", err)
	}
	for _, name := range []string{"cache", "logs"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || !info.IsDir() {
			t.Fatalf("目录 %s 不存在: info=%v err=%v", name, info, err)
		}
	}
}
