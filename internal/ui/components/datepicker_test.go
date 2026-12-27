package components

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestDateJumpPickerDayPickReopenAndClose(t *testing.T) {
	marksDay := time.Date(2026, 12, 10, 0, 0, 0, 0, time.Local)
	targetDay := time.Date(2026, 12, 15, 0, 0, 0, 0, time.Local)
	picked := []time.Time{}

	tt := ui.NewTester(func() {
		DateJumpPicker(DateJumpOptions{
			Label:   "选择日期",
			Marks:   func() []time.Time { return []time.Time{marksDay, targetDay} },
			Initial: func() time.Time { return targetDay },
			OnPick:  func(tm time.Time) { picked = append(picked, tm) },
		})
	}, 700, 600)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("选择日期"); err != nil {
		t.Fatalf("click 选择日期: %v", err)
	}
	tt.Frame()
	if !tt.HasText("圆点表示当天有内容") || !tt.HasText("12月") || !tt.HasText("2026年") {
		t.Fatalf("calendar popover did not open in Chinese day view: %q", tt.Texts())
	}

	if err := tt.Click("2026年12月15日"); err != nil {
		t.Fatalf("click target day cell: %v (%q)", err, tt.Texts())
	}
	tt.Frame()
	if len(picked) != 1 || !picked[0].Equal(targetDay) {
		t.Fatalf("picked = %v, want [%v]", picked, targetDay)
	}
	if tt.HasText("圆点表示当天有内容") {
		t.Fatal("popover should close after picking a day")
	}

	if err := tt.Click("选择日期"); err != nil {
		t.Fatalf("reopen 选择日期: %v", err)
	}
	tt.Frame()
	if err := tt.Click("2026年12月15日"); err != nil {
		t.Fatalf("click target day second time: %v", err)
	}
	tt.Frame()
	if len(picked) != 2 || !picked[1].Equal(targetDay) {
		t.Fatalf("second pick = %v", picked)
	}
}

func TestDateJumpPickerQuickYearAndMonthSelection(t *testing.T) {
	initial := time.Date(2026, 5, 20, 0, 0, 0, 0, time.Local)
	picked := []time.Time{}

	tt := ui.NewTester(func() {
		DateJumpPicker(DateJumpOptions{
			Initial: func() time.Time { return initial },
			OnPick:  func(tm time.Time) { picked = append(picked, tm) },
		})
	}, 800, 700)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("选择日期"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	// 日视图点击「上月」翻月后再翻回
	if err := tt.Click("上月"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("4月") {
		t.Fatalf("上月 should show April: %q", tt.Texts())
	}

	// 通过年份按钮进入 12 年网格，选择 2024 后进入月网格，再选择 10 月回到日视图
	if err := tt.Click("选择年份"); err != nil {
		t.Fatalf("click 选择年份: %v", err)
	}
	tt.Frame()
	if !tt.HasText("2016 – 2027") {
		t.Fatalf("year grid range header missing: %q", tt.Texts())
	}
	if err := tt.Click("上一组年份"); err != nil {
		t.Fatalf("click 上一组年份: %v", err)
	}
	tt.Frame()
	// 从 2016 组退回 2004–2015 再进入 2024 也可以直接用下一组，这里先点下一组年份回到含 2024 的组
	if err := tt.Click("下一组年份"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("2024"); err != nil {
		t.Fatalf("click year tile 2024: %v (%q)", err, tt.Texts())
	}
	tt.Frame()
	// 选择年份后进入月份网格，标题显示 2024年
	if err := tt.Click("10月"); err != nil {
		t.Fatalf("click month tile 10月: %v (%q)", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("10月") || !tt.HasText("2024年") {
		t.Fatalf("expected October 2024 day grid: %q", tt.Texts())
	}
	if err := tt.Click("2024年10月15日"); err != nil {
		t.Fatalf("click 2024-10-15 cell: %v", err)
	}
	tt.Frame()
	if len(picked) != 1 || picked[0].Year() != 2024 || picked[0].Month() != 10 || picked[0].Day() != 15 {
		t.Fatalf("picked from quick year/month flow = %v", picked)
	}

	// 月份按钮直达月份网格并通过上一年切换年份
	if err := tt.Click("选择日期"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("选择月份"); err != nil {
		t.Fatalf("click 选择月份: %v", err)
	}
	tt.Frame()
	if err := tt.Click("上一年"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("6月"); err != nil {
		t.Fatalf("click 6月 tile: %v", err)
	}
	tt.Frame()
	if err := tt.Click("今天"); err != nil {
		t.Fatalf("click 今天 footer button: %v", err)
	}
	tt.Frame()
	if len(picked) != 2 {
		t.Fatalf("今天 button should invoke OnPick once: %v", picked)
	}
}
