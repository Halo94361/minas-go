package config

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadMissingReturnsDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Version != Version {
		t.Fatalf("Version = %d, want %d", cfg.Version, Version)
	}
	if len(cfg.Devices) != 0 {
		t.Fatalf("Devices = %v, want empty", cfg.Devices)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := Default()
	cfg.UpsertDevice(Device{Name: "书房", Host: "192.168.56.100"})
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.Active != "书房" {
		t.Fatalf("Active = %q, want 书房", got.Active)
	}
	device, err := got.ActiveDevice()
	if err != nil {
		t.Fatalf("ActiveDevice() error = %v", err)
	}
	want := Device{
		Name:       "书房",
		Host:       "192.168.56.100",
		LuCIPort:   DefaultLuCIPort,
		WebDAVPort: DefaultWebDAVPort,
	}
	if !reflect.DeepEqual(device, want) {
		t.Fatalf("device = %+v, want %+v", device, want)
	}
}

func TestNormalizeDefaultsNameAndPorts(t *testing.T) {
	cfg := Default()
	cfg.UpsertDevice(Device{Host: "192.168.56.100"})
	device, err := cfg.ActiveDevice()
	if err != nil {
		t.Fatalf("ActiveDevice() error = %v", err)
	}
	if device.Name != "192.168.56.100" {
		t.Fatalf("Name = %q, want host fallback", device.Name)
	}
	if device.LuCIPort != 443 || device.WebDAVPort != 5000 {
		t.Fatalf("ports = %d/%d, want 443/5000", device.LuCIPort, device.WebDAVPort)
	}
}

func TestUpsertSetActiveRemove(t *testing.T) {
	cfg := Default()
	cfg.UpsertDevice(Device{Name: "A", Host: "192.168.56.100"})
	cfg.UpsertDevice(Device{Name: "B", Host: "192.168.56.101", LuCIPort: 8443})
	cfg.UpsertDevice(Device{Name: "A", Host: "192.168.56.102"})
	if len(cfg.Devices) != 2 {
		t.Fatalf("Devices length = %d, want 2", len(cfg.Devices))
	}
	if err := cfg.SetActive("B"); err != nil {
		t.Fatalf("SetActive() error = %v", err)
	}
	if err := cfg.SetActive("missing"); !errors.Is(err, ErrActiveDeviceNotFound) {
		t.Fatalf("SetActive(missing) error = %v, want ErrActiveDeviceNotFound", err)
	}
	if !cfg.RemoveDevice("B") {
		t.Fatal("RemoveDevice(B) = false, want true")
	}
	if cfg.Active != "A" {
		t.Fatalf("Active = %q, want A", cfg.Active)
	}
	if cfg.RemoveDevice("B") {
		t.Fatal("RemoveDevice(B) second = true, want false")
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name string
		cfg  *Config
	}{
		{name: "duplicate name", cfg: &Config{Version: Version, Devices: []Device{
			{Name: "A", Host: "192.168.0.1", LuCIPort: 443, WebDAVPort: 5000},
			{Name: "A", Host: "192.168.0.2", LuCIPort: 443, WebDAVPort: 5000},
		}}},
		{name: "invalid port", cfg: &Config{Version: Version, Devices: []Device{
			{Name: "A", Host: "192.168.0.1", LuCIPort: 70000, WebDAVPort: 5000},
		}}},
		{name: "missing active", cfg: &Config{Version: Version, Active: "missing", Devices: []Device{
			{Name: "A", Host: "192.168.0.1", LuCIPort: 443, WebDAVPort: 5000},
		}}},
		{name: "bad version", cfg: &Config{Version: 99}},
	}
	for _, tc := range cases {
		if err := tc.cfg.Validate(); err == nil {
			t.Errorf("%s: Validate() = nil, want error", tc.name)
		}
	}
}

func TestActiveDeviceErrors(t *testing.T) {
	if _, err := Default().ActiveDevice(); !errors.Is(err, ErrNoDevice) {
		t.Fatalf("ActiveDevice() on empty error = %v, want ErrNoDevice", err)
	}
	cfg := Default()
	cfg.Devices = []Device{
		{Name: "A", Host: "192.168.0.1", LuCIPort: 443, WebDAVPort: 5000},
		{Name: "B", Host: "192.168.0.2", LuCIPort: 443, WebDAVPort: 5000},
	}
	if _, err := cfg.ActiveDevice(); err == nil {
		t.Fatal("ActiveDevice() with multiple devices and no active = nil, want error")
	}
}

func TestAppearanceZeroValuesSurviveSaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := Default()
	a := DefaultAppearance()
	a.GlowStrength = 0
	a.WashOpacity = 0
	a.CardOpacity = 0
	a.BlurRadius = 0
	cfg.Appearance = &a
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.Appearance == nil || *got.Appearance != a {
		t.Fatalf("Appearance = %+v, want %+v", got.Appearance, a)
	}
}
