package views

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

func newGlobalThemeTester(shell *Shell, w, h float32) (*ui.Tester, *ui.Signal[bool]) {
	effectiveDark := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		c := ui.Current()
		ui.Effect(func() {
			effectiveDark.Set(c.Theme().Dark)
		})
		shell.Home()
	}, w, h)
	return tt, effectiveDark
}

func TestGlobalThemeInSettingsAppliesToWholeWindow(t *testing.T) {
	service := &fakeDashboardService{snapshot: testSnapshot()}
	shell := NewShell(service, service)
	tt, effectiveDark := newGlobalThemeTester(shell, 1280, 960)
	defer tt.Close()

	tt.SetDark(false)
	waitForText(t, tt, "设备概览")
	if effectiveDark.Peek() {
		t.Fatalf("初始浅色系统下窗口应为浅色主题")
	}
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("点击设置导航失败: %v", err)
	}
	waitForText(t, tt, "主题模式")
	tt.Frame()

	if err := tt.Click("深色"); err != nil {
		t.Fatalf("点击深色主题失败: %v", err)
	}
	tt.Frame()
	if got := service.appearance.ThemeMode; got != app.ThemeModeDark {
		t.Fatalf("保存的主题模式 = %q, want dark", got)
	}
	if !effectiveDark.Peek() {
		t.Fatalf("选择深色后窗口主题应为深色")
	}
	if !tt.HasText("主题模式已保存") {
		t.Fatalf("缺少主题保存提示，当前文本: %q", tt.Texts())
	}

	if err := tt.Click("浅色"); err != nil {
		t.Fatalf("点击浅色主题失败: %v", err)
	}
	tt.Frame()
	if got := service.appearance.ThemeMode; got != app.ThemeModeLight {
		t.Fatalf("保存的主题模式 = %q, want light", got)
	}
	if effectiveDark.Peek() {
		t.Fatalf("选择浅色后窗口主题应为浅色")
	}

	if err := tt.Click("跟随系统"); err != nil {
		t.Fatalf("点击跟随系统失败: %v", err)
	}
	tt.Frame()
	if got := service.appearance.ThemeMode; got != app.ThemeModeSystem {
		t.Fatalf("保存的主题模式 = %q, want system", got)
	}
	tt.SetDark(true)
	if !effectiveDark.Peek() {
		t.Fatalf("跟随系统模式下系统切到深色后窗口主题应为深色")
	}
	tt.SetDark(false)
	if effectiveDark.Peek() {
		t.Fatalf("跟随系统模式下系统切到浅色后窗口主题应为浅色")
	}
}

func TestViewerThemeButtonUpdatesGlobalTheme(t *testing.T) {
	backend, _ := setupFakeAlbum(t)
	appearanceSvc := &fakeDashboardService{}
	shell := NewShell(backend, appearanceSvc)
	m := newAlbumModel()
	m.photos = map[string][]app.PhotoItem{"d:" + backend.days[0].Date: backend.dayPhotos[backend.days[0].Date]}
	m.setDays(backend.days)
	shell.albumModel = m
	shell.ensureViewer()
	shell.openPhotoViewer(m, backend.dayPhotos[backend.days[0].Date][0])

	tt, effectiveDark := newGlobalThemeTester(shell, 1280, 900)
	defer tt.Close()
	tt.SetDark(false)
	waitForText(t, tt, "主题: 跟随系统")
	tt.Frame()

	// system -> dark：窗口立即变深，持久化记录为 dark
	if err := tt.Click("主题: 跟随系统"); err != nil {
		t.Fatalf("点击主题切换按钮失败: %v", err)
	}
	waitForText(t, tt, "主题: 深色")
	tt.Frame()
	if !effectiveDark.Peek() || shell.appearance.Peek().ThemeMode != app.ThemeModeDark {
		t.Fatalf("切到深色后 ThemeMode=%q effectiveDark=%v", shell.appearance.Peek().ThemeMode, effectiveDark.Peek())
	}

	// 系统切到浅色时，强制深色保持深色
	tt.SetDark(false)
	if !effectiveDark.Peek() {
		t.Fatalf("强制深色模式下窗口应保持深色")
	}

	// dark -> light：即使系统为深色，窗口也变浅色
	tt.SetDark(true)
	if err := tt.Click("主题: 深色"); err != nil {
		t.Fatalf("点击深色主题按钮失败: %v", err)
	}
	waitForText(t, tt, "主题: 浅色")
	tt.Frame()
	if effectiveDark.Peek() || shell.appearance.Peek().ThemeMode != app.ThemeModeLight {
		t.Fatalf("切到浅色后 ThemeMode=%q effectiveDark=%v", shell.appearance.Peek().ThemeMode, effectiveDark.Peek())
	}

	// light -> system：系统当前为深色，窗口恢复为深色
	if err := tt.Click("主题: 浅色"); err != nil {
		t.Fatalf("点击浅色主题按钮失败: %v", err)
	}
	waitForText(t, tt, "主题: 跟随系统")
	tt.Frame()
	if !effectiveDark.Peek() || shell.appearance.Peek().ThemeMode != app.ThemeModeSystem {
		t.Fatalf("切回跟随系统后 ThemeMode=%q effectiveDark=%v", shell.appearance.Peek().ThemeMode, effectiveDark.Peek())
	}

	if len(appearanceSvc.saved) != 3 {
		t.Fatalf("持久化次数 = %d, want 3", len(appearanceSvc.saved))
	}
	for i, want := range []string{app.ThemeModeDark, app.ThemeModeLight, app.ThemeModeSystem} {
		if appearanceSvc.saved[i].ThemeMode != want {
			t.Fatalf("第 %d 次保存 ThemeMode=%q, want %q", i, appearanceSvc.saved[i].ThemeMode, want)
		}
	}
}
