package views

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

// readmeMockService 的 SystemService 实现：供设置页截图展示合成电源与风扇/UPS 状态。
func (m *readmeMockService) SystemStatus(ctx context.Context) (app.DeviceSystemStatus, error) {
	return defaultFakeSystemStatus(), nil
}
func (m *readmeMockService) RefreshSystemStatus(ctx context.Context) (app.DeviceSystemStatus, error) {
	return defaultFakeSystemStatus(), nil
}
func (m *readmeMockService) PowerControl(ctx context.Context, action app.PowerAction) error {
	return nil
}
func (m *readmeMockService) SubscribeSystemStatus(fn func(app.DeviceSystemStatus)) func() {
	fn(defaultFakeSystemStatus())
	return func() {}
}

func defaultFakeSystemStatus() app.DeviceSystemStatus {
	st := app.DefaultDeviceSystemStatus()
	st.Power = "on"
	st.FanMode = "standard"
	st.FanRPM = "1120"
	st.UPSStatus = "enable"
	st.UPSHealth = "health"
	st.UpdatedAt = time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	return st
}

type fakeSystemBackend struct {
	mu         sync.Mutex
	snap       app.DeviceSystemStatus
	powerCalls []app.PowerAction
	powerErr   error
	refreshCnt int
	listeners  map[int]func(app.DeviceSystemStatus)
	nextID     int
}

func newFakeSystemBackend() *fakeSystemBackend {
	return &fakeSystemBackend{snap: defaultFakeSystemStatus(), listeners: map[int]func(app.DeviceSystemStatus){}}
}

func (f *fakeSystemBackend) SystemStatus(ctx context.Context) (app.DeviceSystemStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snap, nil
}

func (f *fakeSystemBackend) RefreshSystemStatus(ctx context.Context) (app.DeviceSystemStatus, error) {
	f.mu.Lock()
	f.refreshCnt++
	snap := f.snap
	f.mu.Unlock()
	return snap, nil
}

func (f *fakeSystemBackend) PowerControl(ctx context.Context, action app.PowerAction) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.powerCalls = append(f.powerCalls, action)
	if f.powerErr != nil {
		return f.powerErr
	}
	if action == app.PowerActionOff {
		snap := app.DeviceSystemStatus{Code: app.DeviceCodeShuttingDown, Label: "关机中", Busy: true, UpdatedAt: time.Now()}
		f.snap = snap
		for _, fn := range f.listeners {
			fn(snap)
		}
	}
	return nil
}

func (f *fakeSystemBackend) SubscribeSystemStatus(fn func(app.DeviceSystemStatus)) func() {
	f.mu.Lock()
	f.nextID++
	id := f.nextID
	f.listeners[id] = fn
	snap := f.snap
	f.mu.Unlock()
	fn(snap)
	return func() {
		f.mu.Lock()
		delete(f.listeners, id)
		f.mu.Unlock()
	}
}

func (f *fakeSystemBackend) setStatus(snap app.DeviceSystemStatus) {
	f.mu.Lock()
	f.snap = snap
	listeners := make([]func(app.DeviceSystemStatus), 0, len(f.listeners))
	for _, fn := range f.listeners {
		listeners = append(listeners, fn)
	}
	f.mu.Unlock()
	for _, fn := range listeners {
		fn(snap)
	}
}

func TestSettingsPowerPanelConfirmAndBusyDisable(t *testing.T) {
	sys := newFakeSystemBackend()
	shell := NewShell(&fakeDashboardService{})
	shell.systemService = sys
	tt := ui.NewTester(shell.Home, 1400, 1050)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("设备状态与电源") && tt.HasExactText("重启设备") }, 200*time.Millisecond, "system power panel shown in settings")
	waitCondition(t, tt, func() bool { return tt.HasExactText("1120 RPM") || tt.HasText("1120 RPM") }, 200*time.Millisecond, "fan status shown in power panel")

	if err := tt.Click("重启设备"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	sys.mu.Lock()
	if len(sys.powerCalls) != 0 {
		sys.mu.Unlock()
		t.Fatal("cancel reboot dialog must not call PowerControl")
	}
	sys.mu.Unlock()

	if err := tt.Click("关闭设备"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("确认关机"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		sys.mu.Lock()
		defer sys.mu.Unlock()
		return len(sys.powerCalls) == 1 && sys.powerCalls[0] == app.PowerActionOff
	}, 200*time.Millisecond, "confirmed power off called with PowerActionOff")
	waitCondition(t, tt, func() bool { return shell.systemStatus.Peek().Code == app.DeviceCodeShuttingDown }, 200*time.Millisecond, "shutdown status pushed to shell after power off")
	// 关机中电源按钮禁用，点击重启不再弹确认框。
	if err := tt.Click("重启设备"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasExactText("重启设备？") {
		t.Fatal("disabled reboot button must not open confirm dialog while shutting down")
	}
}

func TestBusyStatusBannerAndFilesWriteDisable(t *testing.T) {
	files := newFakeFileBackend()
	transfer := &fakeTransferBackend{}
	shell := NewShell(struct {
		app.DashboardService
		app.FileService
		app.TransferService
	}{files, files, transfer})
	sys := newFakeSystemBackend()
	shell.systemService = sys

	tt := ui.NewTester(shell.Home, 1585, 1067)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("note.txt") }, 200*time.Millisecond, "files ready")
	if err := tt.Click("note.txt"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("添加收藏") }, 200*time.Millisecond, "detail panel favorite button visible")

	busy := app.DeviceSystemStatus{Code: app.DeviceCodeUpgrade, Label: "设备升级中", Busy: true, CanWrite: false, CanPower: false}
	sys.setStatus(busy)
	waitCondition(t, tt, func() bool {
		return shell.systemStatus.Peek().Code == app.DeviceCodeUpgrade && tt.HasText("文件写入")
	}, 200*time.Millisecond, "busy banner shown with file write warning")

	// 禁用态点击「上传」不会打开上传冲突弹窗，写操作 handler 也被守卫拦截。
	if err := tt.Click("上传"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if shell.filesModel.uploadOpen.Peek() {
		t.Fatal("upload dialog must not open while device busy")
	}
	if err := tt.Click("添加收藏"); err != nil {
		t.Fatal(err)
	}
	files.mu.Lock()
	favCalls := len(files.favActions)
	files.mu.Unlock()
	if favCalls != 0 {
		t.Fatal("fileSetFavorite must be blocked during busy state")
	}

	// 恢复正常后横幅消失、写入守卫放行。
	sys.setStatus(defaultFakeSystemStatus())
	waitCondition(t, tt, func() bool { return !tt.HasText("文件写入") }, 200*time.Millisecond, "busy banner hidden after recovery")
	if err := tt.Click("添加收藏"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		files.mu.Lock()
		defer files.mu.Unlock()
		return len(files.favActions) == 1
	}, 200*time.Millisecond, "favorite write allowed again after recovery")
}
