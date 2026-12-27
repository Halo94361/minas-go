package views

import (
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

func TestSettingsBackgroundModesAndPersistence(t *testing.T) {
	service := &fakeDashboardService{snapshot: testSnapshot()}
	shell := NewShell(service, service)
	tt := ui.NewTester(shell.Home, 1180, 960)
	defer tt.Close()

	waitForText(t, tt, "设备概览")
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("点击设置导航失败: %v", err)
	}
	tt.Frame()
	for _, text := range []string{"主题模式", "跟随系统", "背景壁纸", "界面字体", "玻璃与遮罩", "极光光晕", "系统壁纸", "自定义图片", "纯色背景", "光晕强度", "卡片不透明度", "毛玻璃模糊半径", "恢复默认外观"} {
		if !tt.HasText(text) {
			t.Errorf("设置页缺少文本 %q，当前文本: %q", text, tt.Texts())
		}
	}
	if tt.HasText("图片路径") {
		t.Errorf("非自定义图片模式下仍显示图片路径栏，当前文本: %q", tt.Texts())
	}

	if err := tt.Click("自定义图片"); err != nil {
		t.Fatalf("点击自定义图片模式失败: %v", err)
	}
	tt.Frame()
	if service.appearance.Background != app.BackgroundImage {
		t.Fatalf("保存的背景模式 = %q, want %q", service.appearance.Background, app.BackgroundImage)
	}
	if !tt.HasText("图片路径") {
		t.Fatalf("自定义图片模式下未显示图片路径栏，当前文本: %q", tt.Texts())
	}

	if err := tt.Focus("壁纸图片路径"); err != nil {
		t.Fatalf("聚焦壁纸路径输入框失败: %v", err)
	}
	tt.Type("D:/Pictures/wall.png")
	if err := tt.Click("应用图片"); err != nil {
		t.Fatalf("点击应用图片失败: %v", err)
	}
	tt.Frame()
	last := service.saved[len(service.saved)-1]
	if last.Wallpaper != "D:/Pictures/wall.png" {
		t.Fatalf("保存的壁纸路径 = %q, want D:/Pictures/wall.png", last.Wallpaper)
	}
	if !tt.HasText("壁纸已更新并保存") {
		t.Fatalf("缺少壁纸更新提示，当前文本: %q", tt.Texts())
	}

	service.imgErr = errors.New("解码失败")
	if err := tt.Click("应用图片"); err != nil {
		t.Fatalf("再次点击应用图片失败: %v", err)
	}
	tt.Frame()
	foundErrorText := false
	for _, text := range tt.Texts() {
		if strings.Contains(text, "壁纸图片读取失败") {
			foundErrorText = true
			break
		}
	}
	if !foundErrorText {
		t.Fatalf("壁纸读取失败时缺少错误提示，当前文本: %q", tt.Texts())
	}
	service.imgErr = nil

	if err := tt.Click("系统壁纸"); err != nil {
		t.Fatalf("点击系统壁纸模式失败: %v", err)
	}
	tt.Frame()
	if tt.HasText("图片路径") {
		t.Errorf("切回系统壁纸后图片路径栏仍显示，当前文本: %q", tt.Texts())
	}

	for i := 0; i < 4; i++ {
		tt.Scroll(ui.Point{X: 600, Y: 600}, 0, 300)
		tt.Frame()
	}
	if err := tt.Click("恢复默认外观"); err != nil {
		t.Fatalf("点击恢复默认外观失败: %v", err)
	}
	tt.Frame()
	if service.appearance.Background != app.BackgroundGlow {
		t.Fatalf("恢复默认后的背景模式 = %q, want %q", service.appearance.Background, app.BackgroundGlow)
	}
	if !tt.HasText("已恢复默认外观并保存") {
		t.Fatalf("缺少恢复默认提示，当前文本: %q", tt.Texts())
	}
}

func TestSettingsFontSelection(t *testing.T) {
	service := &fakeDashboardService{snapshot: testSnapshot()}
	shell := NewShell(service, service)
	tt := ui.NewTester(shell.Home, 1180, 960)
	defer tt.Close()

	waitForText(t, tt, "设备概览")
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("点击设置导航失败: %v", err)
	}
	tt.Frame()
	for _, text := range []string{"界面字体", "MiSans", "MiSans VF", "思源黑体", "微软雅黑 UI", "等线", "选择界面字体", "选择字体文件"} {
		if !tt.HasText(text) {
			t.Errorf("字体面板缺少文本 %q，当前文本: %q", text, tt.Texts())
		}
	}

	if err := tt.Click("思源黑体"); err != nil {
		t.Fatalf("点击思源黑体预设失败: %v", err)
	}
	tt.Frame()
	last := service.saved[len(service.saved)-1]
	if !strings.Contains(last.FontFamily, "Noto Sans SC") {
		t.Fatalf("保存的字体栈 = %q, 应包含 Noto Sans SC", last.FontFamily)
	}
	if !tt.HasText("字体已应用并保存") {
		t.Fatalf("缺少字体切换保存提示，当前文本: %q", tt.Texts())
	}

	if err := tt.Click("MiSans"); err != nil {
		t.Fatalf("点击 MiSans 预设失败: %v", err)
	}
	tt.Frame()
	last = service.saved[len(service.saved)-1]
	if !strings.HasPrefix(last.FontFamily, "MiSans") {
		t.Fatalf("保存的字体栈 = %q, 应以 MiSans 开头", last.FontFamily)
	}
	if shell.appearance.Peek().FontFamily == "" {
		t.Fatal("Shell 外观 signal 未同步字体")
	}
}

func TestSettingsFontWeightSelectionAndRootInheritance(t *testing.T) {
	service := &fakeDashboardService{snapshot: testSnapshot()}
	shell := NewShell(service, service)
	tt := ui.NewTester(shell.Home, 1180, 960)
	defer tt.Close()

	waitForText(t, tt, "设备概览")
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("点击设置导航失败: %v", err)
	}
	tt.Frame()

	for i := 0; i < 4; i++ {
		if err := tt.Click("半粗"); err == nil {
			break
		}
		tt.Scroll(ui.Point{X: 600, Y: 500}, 0, 150)
		tt.Frame()
	}
	tt.Frame()
	if got := shell.appearance.Peek().FontWeight; got != app.FontWeightSemibold {
		t.Fatalf("字重 signal = %d, want %d", got, app.FontWeightSemibold)
	}
	last := service.saved[len(service.saved)-1]
	if last.FontWeight != app.FontWeightSemibold {
		t.Fatalf("保存的字重 = %d, want %d", last.FontWeight, app.FontWeightSemibold)
	}
	if !tt.HasText("字重已应用并保存") {
		t.Fatalf("缺少字重保存提示: %q", tt.Texts())
	}

	if err := tt.Click("细体"); err != nil {
		t.Fatalf("点击细体失败: %v", err)
	}
	tt.Frame()
	if got := shell.appearance.Peek().FontWeight; got != app.FontWeightLight {
		t.Fatalf("细体字重 signal = %d, want %d", got, app.FontWeightLight)
	}

	// 切到概览页验证全局字重继续生效且根节点仍保留字体栈
	if err := tt.Click("概览"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := shell.appearance.Peek().FontWeight; got != app.FontWeightLight {
		t.Fatalf("切换页面后字重丢失: %d", got)
	}
}
