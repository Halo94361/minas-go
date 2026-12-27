package components

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/theme"
)

// MaskSecret 对密码做固定长度掩码，显隐开关打开时返回原文。
func MaskSecret(secret string, visible bool) string {
	if strings.TrimSpace(secret) == "" {
		return "—"
	}
	if visible {
		return secret
	}
	return "••••••••"
}

// EnabledSambaSummary 汇总 SMB 账号开启状态与共享目录数量。
func EnabledSambaSummary(info app.AccessInfo) string {
	if info.SMBError != "" {
		return "SMB 状态查询失败，可尝试直接打开共享或复制路径手动访问"
	}
	enabledUsers := make([]string, 0)
	dirCount := 0
	totalAccounts := len(info.SambaAccounts)
	for _, a := range info.SambaAccounts {
		if !a.Enabled {
			continue
		}
		if a.Username != "" {
			enabledUsers = append(enabledUsers, a.Username)
		}
		dirCount += len(a.Dirs)
	}
	if len(enabledUsers) == 0 {
		if totalAccounts == 0 {
			return "未查询到 SMB 账号，可打开共享根目录查看设备共享列表"
		}
		return "SMB 账号均未开启，可在设备网络邻居设置中开启"
	}
	shown := enabledUsers
	if len(shown) > 3 {
		shown = shown[:3]
	}
	names := strings.Join(shown, "、")
	if len(enabledUsers) > 3 {
		names += fmt.Sprintf(" 等 %d 人", len(enabledUsers))
	}
	return fmt.Sprintf("已开启账号：%s · 共 %d 个共享目录", names, dirCount)
}

// AccessCard 展示局域网 SMB 与 WebDAV 连接信息并提供打开、复制与密码显隐操作。
// 紧凑纵向排布，适合与硬盘状态卡并排放在同一行。
func AccessCard(info func() app.AccessInfo, onOpenSMB func(), options ...CardOption) ui.Element {
	showPassword := ui.NewSignal(false)
	return cardShell(options, func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Space2)).Children(func() {
			ui.Text("局域网快捷访问").Style(s.FontSize(theme.FontBody), theme.EmphasisWeight(s.Bold))
			ui.Text(func() string {
				ip := info().LANIP
				if ip == "" {
					return "内网 IP 读取中"
				}
				return "内网 IP " + ip
			}).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Space1)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Space2), s.Wrap(true)).Children(func() {
				ui.Text("SMB").Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				ui.Text(func() string {
					unc := info().SMBUncPath
					if unc == "" || unc == `\\` {
						return "—"
					}
					return unc
				}).Style(s.FontSize(theme.FontSubtitle), theme.EmphasisWeight(s.Bold), s.Grow(1), s.MinWidth(0))
				SoftButton("打开共享", func() {
					if onOpenSMB != nil {
						onOpenSMB()
					}
				}).Disabled(func() bool { return info().LANIP == "" })
				SoftButton("复制 SMB 路径", func() {
					unc := info().SMBUncPath
					if unc != "" && unc != `\\` {
						CopyText(unc, "SMB 路径")
					}
				})
			})
			ui.Text(func() string { return EnabledSambaSummary(info()) }).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Space1)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Space2), s.Wrap(true)).Children(func() {
				ui.Text("WebDAV").Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				ui.Text(func() string {
					u := info().WebDAVURL
					if u == "" {
						return "—"
					}
					return u
				}).Style(s.FontSize(theme.FontLabel), theme.EmphasisWeight(s.Bold), s.Grow(1), s.MinWidth(0))
				SoftButton("复制 WebDAV 地址", func() {
					if u := info().WebDAVURL; u != "" {
						CopyText(u, "WebDAV 地址")
					}
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Space2), s.Wrap(true)).Children(func() {
				ui.Text(func() string {
					u := info().WebDAVUsername
					if u == "" {
						return "账号 —"
					}
					return "账号 " + u
				}).Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.TextMuted))
				ui.Text(func() string { return "密码 " + MaskSecret(info().WebDAVPassword, showPassword.Get()) }).
					Style(s.FontSize(theme.FontCaption), s.TextColor(s.Palette.Text))
				textActionButton(func() string {
					if showPassword.Get() {
						return "隐藏"
					}
					return "显示"
				}, func() { showPassword.Update(func(v bool) bool { return !v }) })
				textActionButton(func() string { return "复制密码" }, func() {
					if pw := info().WebDAVPassword; pw != "" {
						CopyText(pw, "WebDAV 密码")
					}
				})
			})
		})
	})
}

func textActionButton(label func() string, onClick func()) ui.Element {
	return ui.ButtonBase().Label(label).Style(
		s.Padding(theme.Space1, theme.Space2),
		s.Radius(theme.RadiusSmall),
		s.NoShrink(true),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.FontSize(theme.FontCaption), theme.EmphasisWeight(s.Bold), s.TextColor(s.Palette.Accent))
	})
}
