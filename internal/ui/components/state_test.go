package components

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/ui/theme"
)

func TestStateComponentsSwitchAndRetry(t *testing.T) {
	mode := ui.NewSignal("loading")
	retried := 0
	tt := ui.NewTester(func() {
		ui.Show(func() bool { return mode.Get() == "loading" }, func() {
			LoadingState("正在加载相册", "读取时间线中")
		}, func() {
			ui.Show(func() bool { return mode.Get() == "error" }, func() {
				ErrorState("加载失败", "设备连接超时", "请检查网络", func() { retried++ })
			}, func() {
				EmptyState("暂无照片", "当前筛选下没有内容")
			})
		})
	}, 800, 500)
	defer tt.Close()

	for tt.HasText("正在加载相册") == false {
		tt.Frame()
	}
	if !tt.HasText("读取时间线中") {
		t.Fatalf("loading hint missing: %q", tt.Texts())
	}
	mode.Set("error")
	tt.Frame()
	if !tt.HasText("设备连接超时") {
		t.Fatalf("error text missing: %q", tt.Texts())
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatalf("click retry: %v", err)
	}
	if retried != 1 {
		t.Fatalf("retried = %d, want 1", retried)
	}
	mode.Set("empty")
	tt.Frame()
	if !tt.HasText("暂无照片") || !tt.HasText("当前筛选下没有内容") {
		t.Fatalf("empty state missing: %q", tt.Texts())
	}
}

func TestConfirmDialogConfirmAndCancel(t *testing.T) {
	open := ui.NewSignal(false)
	confirmed := 0
	tt := ui.NewTester(func() {
		SoftButton("打开确认", func() { open.Set(true) })
		ConfirmDialog(open, func() string { return "移入回收站" }, func() string { return "确定将 1 张照片移入回收站吗？" }, "移入回收站", func() { confirmed++ })
	}, 800, 600)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("打开确认"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("确定将 1 张照片移入回收站吗？") {
		t.Fatalf("confirm dialog message missing: %q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("click cancel: %v", err)
	}
	tt.Frame()
	if confirmed != 0 {
		t.Fatalf("cancel should not confirm, got %d", confirmed)
	}

	if err := tt.Click("打开确认"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("移入回收站"); err != nil {
		t.Fatalf("click confirm: %v", err)
	}
	tt.Frame()
	if confirmed != 1 {
		t.Fatalf("confirmed = %d, want 1", confirmed)
	}
}

func TestDangerButtonContrastAndClick(t *testing.T) {
	for _, pair := range [][2]style.Color{
		{theme.DangerBtnBg, theme.DangerBtnText},
		{theme.DangerBtnHoverBg, theme.DangerBtnText},
	} {
		r := contrastRatio(pair[0], pair[1])
		if r < 4.5 {
			t.Fatalf("danger button contrast = %.2f, want >= 4.5", r)
		}
	}
	clicked := 0
	tt := ui.NewTester(func() {
		DangerButton("删除选中", func() { clicked++ })
	}, 500, 300)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("删除选中"); err != nil {
		t.Fatal(err)
	}
	if clicked != 1 {
		t.Fatalf("clicked = %d, want 1", clicked)
	}
}
