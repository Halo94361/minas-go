package views

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

func TestOverviewWideAccessAndDiskShareRow(t *testing.T) {
	snapshot := testSnapshot()
	service := &fakeDashboardWithAccess{
		fakeDashboardService: &fakeDashboardService{snapshot: snapshot, sample: snapshot.Network},
		access: &fakeAccessService{info: app.AccessInfo{
			LANIP:          "192.168.56.100",
			SMBUncPath:     `\\192.168.56.100`,
			WebDAVURL:      "https://192.168.56.100:5000/",
			WebDAVUsername: "u123456",
			WebDAVPassword: "secret123",
		}},
	}
	shell := NewShell(service)
	tt := ui.NewTester(shell.Home, 1400, 1000)
	defer tt.Close()

	waitForText(t, tt, "设备概览")
	waitForText(t, tt, "局域网快捷访问")
	tt.Frame()

	accessTitle, okA := tt.Find("局域网快捷访问")
	diskTitle, okD := tt.Find("硬盘状态")
	if !okA || !okD {
		t.Fatalf("titles missing: access=%v disk=%v", okA, okD)
	}
	if accessTitle.X >= diskTitle.X {
		t.Fatalf("access card should sit left of disk status card: accessX=%.1f diskX=%.1f", accessTitle.X, diskTitle.X)
	}
	if math.Abs(float64(accessTitle.Y-diskTitle.Y)) > 4 {
		t.Fatalf("access card and disk status card should share the same row: accessY=%.1f diskY=%.1f", accessTitle.Y, diskTitle.Y)
	}
}
