package components

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

func TestAccessCardHelpersAndInteraction(t *testing.T) {
	if MaskSecret("abc", false) != "••••••••" || MaskSecret("abc", true) != "abc" || MaskSecret("", true) != "—" {
		t.Fatal("MaskSecret behavior wrong")
	}
	summary := EnabledSambaSummary(app.AccessInfo{
		SambaAccounts: []app.SambaAccountSummary{
			{Username: "mine", Enabled: true, Dirs: []string{"/pool0/data/BACKUP_DATA"}},
			{Username: "off", Enabled: false, Dirs: []string{"/pool0/data/x"}},
		},
	})
	if summary != "已开启账号：mine · 共 1 个共享目录" {
		t.Fatalf("summary = %q", summary)
	}
	offSummary := EnabledSambaSummary(app.AccessInfo{SambaAccounts: []app.SambaAccountSummary{{Username: "off", Enabled: false}}})
	if offSummary != "SMB 账号均未开启，可在设备网络邻居设置中开启" {
		t.Fatalf("off summary = %q", offSummary)
	}

	sample := app.AccessInfo{
		LANIP:          "192.168.56.100",
		SMBUncPath:     `\\192.168.56.100`,
		WebDAVURL:      "https://192.168.56.100:5000/",
		WebDAVUsername: "u123456",
		WebDAVPassword: "secret123",
		SambaAccounts: []app.SambaAccountSummary{
			{Username: "mine", Enabled: true, Dirs: []string{"/pool0/data/BACKUP_DATA"}},
		},
	}
	opened := 0
	tt := ui.NewTester(func() {
		AccessCard(func() app.AccessInfo { return sample }, func() { opened++ })
	}, 1080, 500)
	defer tt.Close()
	tt.Frame()

	for _, text := range []string{"局域网快捷访问", `\\192.168.56.100`, "https://192.168.56.100:5000/", "密码 ••••••••", "已开启账号：mine · 共 1 个共享目录"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q in %q", text, tt.Texts())
		}
	}
	if err := tt.Click("显示"); err != nil {
		t.Fatalf("click 显示: %v", err)
	}
	tt.Frame()
	if !tt.HasText("密码 secret123") {
		t.Fatalf("password should show after 显示: %q", tt.Texts())
	}
	if err := tt.Click("隐藏"); err != nil {
		t.Fatalf("click 隐藏: %v", err)
	}
	tt.Frame()
	if !tt.HasText("密码 ••••••••") {
		t.Fatalf("password should mask after 隐藏: %q", tt.Texts())
	}

	if err := tt.Click("打开共享"); err != nil {
		t.Fatalf("click 打开共享: %v", err)
	}
	if opened != 1 {
		t.Fatalf("onOpenSMB called %d times", opened)
	}

	if err := tt.Click("复制 SMB 路径"); err != nil {
		t.Fatalf("click 复制 SMB 路径: %v", err)
	}
	tt.Frame()
	if !tt.HasText("已复制 SMB 路径") {
		t.Fatalf("copy toast missing: %q", tt.Texts())
	}
}
