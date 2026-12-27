package views

import "testing"

func TestUPSSummaryLabelsAndFallbacks(t *testing.T) {
	cases := []struct {
		health, status string
		want           string
	}{
		{"health", "enable", "健康 · 已连接"},
		{"", "", "未检测到"},
		{"abnormal", "enable", "健康异常 · 已连接"},
		{"unhealthy", "disable", "健康异常 · 未启用"},
		{"health", "off", "健康 · 未启用"},
	}
	for _, tc := range cases {
		if got := upsSummary(tc.health, tc.status); got != tc.want {
			t.Errorf("upsSummary(%q, %q) = %q, want %q", tc.health, tc.status, got, tc.want)
		}
	}
}
