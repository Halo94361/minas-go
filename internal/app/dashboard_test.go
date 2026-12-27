package app

import (
	"testing"
	"time"

	"minas-go/internal/config"
	"minas-go/internal/nas"
)

func TestParseRate(t *testing.T) {
	cases := []struct {
		input string
		want  float64
	}{
		{"207 B/s", 207},
		{"137 B/s", 137},
		{"1.5 KB/s", 1536},
		{"2 MB/s", 2 * 1024 * 1024},
		{"0 B/s", 0},
		{"", 0},
		{"bad", 0},
	}
	for _, tc := range cases {
		if got := parseRate(tc.input); got != tc.want {
			t.Errorf("parseRate(%q) = %v, want %v", tc.input, got, tc.want)
		}
	}
}

func TestParsePercentAndTemperature(t *testing.T) {
	if got := parsePercent("20%"); got != 20 {
		t.Fatalf("parsePercent = %v, want 20", got)
	}
	if got := parseTemperature("51℃"); got != 51 {
		t.Fatalf("parseTemperature = %v, want 51", got)
	}
	if got := parseTemperature("40"); got != 40 {
		t.Fatalf("parseTemperature(plain) = %v, want 40", got)
	}
	if got := parseUint("4080"); got != 4080 {
		t.Fatalf("parseUint = %v, want 4080", got)
	}
}

func TestBuildSnapshot(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	device := config.Device{Name: "NAS", Host: "192.168.56.100", LuCIPort: 443}
	cert := nas.CertInfo{NotAfter: now.Add(24 * time.Hour)}
	storageInfo := nas.StorageInfo{InternalPool: []nas.StoragePoolInfo{{
		PoolID:    1,
		PoolName:  "存储空间",
		PoolType:  "cfs",
		Status:    "normal",
		TotalSize: nas.ByteSize(16_000),
		UsedSize:  nas.ByteSize(4_000),
		Disks: []nas.DiskInfo{
			{Slot: 1, Dev: "sda", Model: "WDC", Type: "HDD", State: "inuse", Health: "normal", Temperature: "40", TotalSize: nas.ByteSize(8_000), UsedSize: nas.ByteSize(2_000), RunTime: "4080"},
			{Slot: 2, Dev: "sdb", Model: "WDC", Type: "HDD", State: "inuse", Health: "normal", Temperature: "39", TotalSize: nas.ByteSize(8_000), UsedSize: nas.ByteSize(2_000), RunTime: "4080"},
		},
	}}}
	status := nas.DeviceStatus{
		CPU:        nas.CPUStatus{Temp: "51℃", Use: "3%"},
		DeviceInfo: nas.DeviceInfo{Model: "RP05"},
		Fan:        nas.FanStatus{Mode: "standard", RPM: "1710"},
		Net:        nas.NetStatus{Download: "207 B/s", Upload: "137 B/s"},
		UPS:        nas.UPSStatus{Health: "health", Status: "enable"},
	}
	version := nas.SystemVersion{Version: "1.0.10.499", Channel: "release", AutoUpgrade: true}
	snapshot := buildSnapshot(device, cert, storageInfo, status, version, now)
	if snapshot.DeviceName != "NAS" || snapshot.DeviceModel != "RP05" || snapshot.Version != "1.0.10.499" {
		t.Fatalf("snapshot identity = %+v", snapshot)
	}
	if !snapshot.Certificate.NeedsRenewal || snapshot.Certificate.DaysRemaining != 1 {
		t.Fatalf("certificate = %+v", snapshot.Certificate)
	}
	if snapshot.Storage.TotalBytes != 16_000 || snapshot.Storage.UsedBytes != 4_000 || snapshot.Storage.FreeBytes != 12_000 {
		t.Fatalf("storage totals = %+v", snapshot.Storage)
	}
	if snapshot.Storage.UsedPercent != 25 || snapshot.Storage.HealthScore != 100 {
		t.Fatalf("storage derived = percent %v score %d", snapshot.Storage.UsedPercent, snapshot.Storage.HealthScore)
	}
	if len(snapshot.Storage.Pools) != 1 || len(snapshot.Storage.Disks) != 2 {
		t.Fatalf("storage items = pools %d disks %d", len(snapshot.Storage.Pools), len(snapshot.Storage.Disks))
	}
	if snapshot.Status.CPUUsePercent != 3 || snapshot.Status.DownloadBytesPerSec != 207 || snapshot.Status.UploadBytesPerSec != 137 {
		t.Fatalf("runtime status = %+v", snapshot.Status)
	}
	if snapshot.Network.DownloadBytesPerSec != 207 || snapshot.Network.UploadBytesPerSec != 137 {
		t.Fatalf("network sample = %+v", snapshot.Network)
	}
}

func TestDiskHealthScore(t *testing.T) {
	if got := diskHealthScore(nil); got != 0 {
		t.Fatalf("empty disks score = %d, want 0", got)
	}
	if got := diskHealthScore([]DiskInfo{{Health: "normal", TemperatureC: 40}}); got != 100 {
		t.Fatalf("normal disk score = %d, want 100", got)
	}
	if got := diskHealthScore([]DiskInfo{{Health: "warning", TemperatureC: 52}}); got >= 70 {
		t.Fatalf("warning disk score = %d, want below 70", got)
	}
}
