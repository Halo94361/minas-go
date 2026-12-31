package views

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/config"
)

func TestNewShellBindsRealServicesAndRendersPowerPanel(t *testing.T) {
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "config.json")
	// 不配置任何设备，确保所有可能触发的后台刷新在 clientForDevice 配置检查阶段直接返回，不访问网络。
	cfg := config.Default()
	if err := config.Save(cfgFile, cfg); err != nil {
		t.Fatal(err)
	}
	svc := app.NewWithPaths(config.Paths{Root: dir, ConfigFile: cfgFile})
	shell := NewShell(svc, svc)
	if shell.fileService == nil || shell.transferService == nil || shell.albumService == nil ||
		shell.systemService == nil || shell.accessService == nil || shell.webHostService == nil {
		t.Fatalf("real Services binding incomplete: file=%v transfer=%v album=%v system=%v access=%v web=%v",
			shell.fileService != nil, shell.transferService != nil, shell.albumService != nil,
			shell.systemService != nil, shell.accessService != nil, shell.webHostService != nil)
	}

	tt := ui.NewTester(shell.Home, 1400, 1050)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("设备状态与电源") && tt.HasExactText("重启设备") },
		200*time.Millisecond, "settings power panel rendered with real app.Services")
}
