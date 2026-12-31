package views

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

func (sh *Shell) filesDetailPanel(m *filesModel) {
	components.Panel(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2)).Children(func() {
			ui.Text(func() string {
				if m.detailSig.Get().Entry.IsDir {
					return "文件夹详情"
				}
				return "文件详情"
			}).Style(style.FontSize(theme.FontBody), theme.EmphasisWeight(style.Bold), style.Grow(1))
			ui.Text(func() string { return fileCategoryBadgeLabel(m.detailSig.Get().Entry.Category) }).
				Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
			components.SecondaryButton("关闭", m.clearDetail)
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(theme.BorderWidthThin), style.Background(style.Palette.Border), style.NoShrink(true))
		ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space3)).Children(func() {
				ui.Text(func() string { return m.detailSig.Get().Entry.Name }).
					Style(style.FontSize(theme.FontSubtitle), theme.EmphasisWeight(style.Bold), style.TextColor(style.Palette.Text)).
					Tooltip(func() string { return m.detailSig.Get().Entry.Name })
				sh.filesPreviewBox(m)
				ui.Show(func() bool { return m.detailSig.Get().Loading }, func() {
					ui.Text("正在读取详细信息…").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
				})
				ui.Show(func() bool {
					d := m.detailSig.Get()
					return !d.Loading && d.ErrText != ""
				}, func() {
					ui.Text(func() string { return "读取详情失败: " + m.detailSig.Get().ErrText }).
						Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.Danger))
				})
				filesDetailFields(m)
				filesDetailActions(sh, m)
			})
		})
	}, sh.cardGlassOptions()...).Style(style.Height(style.Fill), style.MinHeight(0))
}

func (sh *Shell) filesPreviewBox(m *filesModel) {
	ui.Show(func() bool { return m.previewSig.Get().Loading }, func() {
		ui.Box().Style(
			style.Width(style.Fill), style.Height(theme.FilePreviewHeight),
			style.Radius(theme.RadiusMedium), style.Background(theme.ThumbPlaceholder),
			style.Align(style.Center), style.Justify(style.Center),
		).Children(func() {
			ui.Text("正在加载预览…").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
		})
	})
	ui.Show(func() bool {
		p := m.previewSig.Get()
		return !p.Loading && p.ErrText != "" && p.Kind == ""
	}, func() {
		ui.Text(func() string { return "预览失败: " + m.previewSig.Get().ErrText }).
			Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.Danger))
	})
	ui.Show(func() bool {
		p := m.previewSig.Get()
		return !p.Loading && p.Kind == "image" && p.Bitmap != nil
	}, func() {
		ui.Box().Style(
			style.Width(style.Fill), style.Height(theme.FilePreviewHeight),
			style.Radius(theme.RadiusMedium), style.Background(theme.ThumbPlaceholder),
			style.Overflow(style.Clip),
		).Tooltip("双击打开图片查看器").OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 {
				sh.openFileImageViewer(m, m.detailSig.Peek().Entry)
			}
		}).Children(func() {
			ui.Image(func() ui.ImageSource {
				p := m.previewSig.Get()
				if p.Bitmap == nil {
					return nil
				}
				return p.Bitmap
			}).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(style.Fill))
		})
	})
	ui.Show(func() bool {
		p := m.previewSig.Get()
		return !p.Loading && p.Kind == "text"
	}, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space1)).Children(func() {
			// 固定高度的 TextArea 只排版可视段落，离屏段落用估算高度；直接给定高度，不套内层 ScrollView。
			ui.TextArea(m.previewTextSig).ReadOnly(true).Style(
				style.Width(style.Fill), style.Height(theme.FilePreviewHeight),
				style.MinWidth(0), style.MinHeight(0), style.NoShrink(true),
				style.Padding(theme.Space2), style.Radius(theme.RadiusMedium),
				style.Background(theme.ThumbPlaceholder),
				style.BorderWidth(theme.BorderWidthThin), style.BorderColor(theme.CardBorder),
				style.Focused(style.BorderColor(theme.CardBorder)),
				style.FontSize(theme.FontCaption), style.TextColor(style.Palette.Text),
			)
			ui.Show(func() bool { return m.previewSig.Get().Truncated }, func() {
				ui.Text("文本内容较长，仅显示前 256 KB").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
			})
		})
	})
	ui.Show(func() bool {
		p := m.previewSig.Get()
		return !p.Loading && (p.Kind == "media" || p.Kind == "document" || p.Kind == "unsupported" || p.Kind == "folder")
	}, func() {
		ui.Box().Style(
			style.Width(style.Fill), style.Height(theme.FilePreviewHeight),
			style.Radius(theme.RadiusMedium), style.Background(theme.ThumbPlaceholder),
			style.Align(style.Center), style.Justify(style.Center), style.Padding(theme.Space3),
		).Children(func() {
			ui.Text(func() string {
				switch m.previewSig.Get().Kind {
				case "media":
					return "媒体文件，可外部在线播放或用系统默认程序打开"
				case "document":
					return "文档文件，可用系统默认程序打开查看"
				case "folder":
					return "文件夹"
				default:
					return "该类型暂不支持内联预览，可用系统默认程序打开"
				}
			}).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center))
		})
	})
}

func filesDetailFields(m *filesModel) {
	field := func(label string, value func() string) {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(theme.Space3)).Children(func() {
			ui.Text(label).Style(style.Width(theme.FileDetailLabelWidth), style.NoShrink(true), style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
			ui.Text(value).Style(style.Grow(1), style.MinWidth(0), style.FontSize(theme.FontLabel), style.TextColor(style.Palette.Text))
		})
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space2)).Children(func() {
		field("大小", func() string {
			d := m.detailSig.Get()
			if d.Detail.SizeBytes > 0 {
				return components.FormatBytes(d.Detail.SizeBytes)
			}
			if d.Entry.IsDir {
				return fmt.Sprintf("%d 项", d.Entry.Children)
			}
			return components.FormatBytes(d.Entry.SizeBytes)
		})
		field("修改时间", func() string {
			d := m.detailSig.Get()
			if d.Detail.ModifiedMillis > 0 {
				return fileTimeLabel(d.Detail.ModifiedMillis, d.Detail.ModifiedAt)
			}
			return fileTimeLabel(d.Entry.ModifiedMillis, d.Entry.ModifiedAt)
		})
		ui.Show(func() bool { return m.detailSig.Get().Detail.IsDir }, func() {
			field("子文件夹", func() string { return fmt.Sprintf("%d 个", m.detailSig.Get().Detail.DirCount) })
			field("文件", func() string { return fmt.Sprintf("%d 个", m.detailSig.Get().Detail.FileCount) })
		})
		ui.Show(func() bool { return m.detailSig.Get().Detail.CreateMillis > 0 }, func() {
			field("创建时间", func() string {
				d := m.detailSig.Get()
				return fileTimeLabel(d.Detail.CreateMillis, d.Detail.CreateAt)
			})
		})
		ui.Show(func() bool { return strings.TrimSpace(m.detailSig.Get().Detail.Owner) != "" }, func() {
			field("所有者", func() string { return m.detailSig.Get().Detail.Owner })
		})
		field("路径", func() string {
			d := m.detailSig.Get()
			if d.Detail.Path != "" {
				return d.Detail.Path
			}
			return d.Entry.Path
		})
	})
}

func filesDetailActions(sh *Shell, m *filesModel) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space2)).Children(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(theme.BorderWidthThin), style.Background(style.Palette.Border), style.NoShrink(true))
		ui.Row().Style(style.Width(style.Fill), style.Gap(theme.Space2), style.Wrap(true)).Children(func() {
			ui.Show(func() bool { return m.detailSig.Get().Entry.IsDir }, func() {
				components.SoftButton("打开文件夹", func() {
					if entry := m.detailSig.Peek().Entry; entry.Path != "" {
						m.openPath(entry.Path)
					}
				})
				components.SecondaryButton("下载", func() {
					if entry := m.detailSig.Peek().Entry; entry.Path != "" {
						sh.fileRequestDownload(m, []app.FileEntry{entry})
					}
				})
			}, func() {
				components.SoftButton("下载", func() {
					if entry := m.detailSig.Peek().Entry; entry.Path != "" {
						sh.fileRequestDownload(m, []app.FileEntry{entry})
					}
				})
				ui.Show(func() bool {
					cat := m.detailSig.Get().Entry.Category
					return cat == "video" || cat == "audio"
				}, func() {
					components.SecondaryButton("外部播放", func() {
						if entry := m.detailSig.Peek().Entry; entry.Path != "" {
							sh.fileOpenExternal(entry)
						}
					})
				})
				ui.Show(func() bool {
					switch m.detailSig.Get().Entry.Category {
					case "document", "audio", "other", "archive":
						return true
					default:
						return false
					}
				}, func() {
					components.SecondaryButton("用系统程序打开", func() {
						if entry := m.detailSig.Peek().Entry; entry.Path != "" {
							sh.fileOpenWithSystem(entry)
						}
					})
				})
			})
			ui.Show(func() bool { return isImageFileEntry(m.detailSig.Get().Entry) }, func() {
				components.SecondaryButton("大图查看", func() {
					sh.openFileImageViewer(m, m.detailSig.Peek().Entry)
				})
			})
			components.SecondaryButtonDynamic(func() string {
				if m.detailSig.Get().Entry.Favorite {
					return "取消收藏"
				}
				return "添加收藏"
			}, func() {
				if entry := m.detailSig.Peek().Entry; entry.Path != "" {
					sh.fileSetFavorite(m, []app.FileEntry{entry}, !entry.Favorite)
				}
			})
			components.SecondaryButton("重命名", func() {
				if entry := m.detailSig.Peek().Entry; entry.Path != "" {
					sh.filePromptRename(m, entry)
				}
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(theme.Space2), style.Wrap(true)).Children(func() {
			components.SecondaryButton("复制到…", func() {
				if entry := m.detailSig.Peek().Entry; entry.Path != "" {
					sh.filePickDestination(m, "copy", []app.FileEntry{entry})
				}
			})
			components.SecondaryButton("移动到…", func() {
				if entry := m.detailSig.Peek().Entry; entry.Path != "" {
					sh.filePickDestination(m, "move", []app.FileEntry{entry})
				}
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(theme.BorderWidthThin), style.Background(style.Palette.Border), style.NoShrink(true))
		ui.Row().Style(style.Width(style.Fill)).Children(func() {
			components.DangerButton("移入回收站", func() {
				if entry := m.detailSig.Peek().Entry; entry.Path != "" {
					sh.fileRequestTrash(m, []app.FileEntry{entry})
				}
			})
		})
	})
}
