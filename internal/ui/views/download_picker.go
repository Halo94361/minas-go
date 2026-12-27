package views

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
)

func (sh *Shell) pickDownloadDirectory(initialDir string) (string, bool, error) {
	if sh.downloadDirPicker != nil {
		return sh.downloadDirPicker("选择下载保存位置", initialDir)
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:             "选择下载保存位置",
		DefaultPath:       initialDir,
		ButtonLabel:       "选择文件夹",
		Directory:         true,
		CreateDirectories: true,
	})
	if err != nil {
		return "", false, err
	}
	if len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
		return "", false, nil
	}
	return strings.TrimSpace(paths[0]), true, nil
}

func downloadSubmitSummary(res app.DownloadSubmitResult) string {
	var parts []string
	if len(res.Tasks) > 0 {
		parts = append(parts, fmt.Sprintf("新下载 %d 个文件", len(res.Tasks)))
	} else {
		parts = append(parts, "没有新文件需要下载")
	}
	skipSame, skipQueue := 0, 0
	for _, item := range res.Skipped {
		if item.Reason == app.DownloadSkipQueued {
			skipQueue++
		} else {
			skipSame++
		}
	}
	if skipSame > 0 {
		parts = append(parts, fmt.Sprintf("跳过同名同大小 %d 个", skipSame))
	}
	if skipQueue > 0 {
		parts = append(parts, fmt.Sprintf("队列中已有 %d 个", skipQueue))
	}
	if len(res.Renamed) > 0 {
		part := fmt.Sprintf("同名大小不同已重命名 %d 个（%s → %s", len(res.Renamed), res.Renamed[0].OriginalName, res.Renamed[0].NewName)
		if len(res.Renamed) > 1 {
			part += " 等"
		}
		part += "）"
		parts = append(parts, part)
	}
	return strings.Join(parts, " · ")
}

func (sh *Shell) fileRequestDownload(m *filesModel, entries []app.FileEntry) {
	transfer := sh.transferService
	if transfer == nil {
		components.Toast("传输服务未初始化")
		return
	}
	specs := make([]app.FileDownloadSpec, 0, len(entries))
	hasFolder := false
	for _, entry := range entries {
		if strings.TrimSpace(entry.Path) == "" {
			continue
		}
		if entry.IsDir {
			hasFolder = true
		}
		specs = append(specs, app.FileDownloadSpec{
			Path: entry.Path, Name: entry.Name, SizeBytes: entry.SizeBytes, IsDir: entry.IsDir,
		})
	}
	if len(specs) == 0 {
		components.Toast("请选择要下载的文件或文件夹")
		return
	}
	if m.downloadPicking.Peek() {
		return
	}
	m.downloadPicking.Set(true)
	c := ui.Current()

	go func() {
		finish := func(action func()) {
			c.Post(func() {
				m.downloadPicking.Set(false)
				if action != nil {
					action()
				}
			})
		}
		defer func() {
			if r := recover(); r != nil {
				finish(func() { components.Toast(fmt.Sprintf("打开下载目录选择器失败: %v", r)) })
			}
		}()

		dirCtx, cancelDir := context.WithTimeout(context.Background(), 10*time.Second)
		initialDir, err := transfer.DownloadDirectory(dirCtx)
		cancelDir()
		if err != nil {
			finish(func() { components.Toast("读取下载目录失败：" + err.Error()) })
			return
		}

		chosenDir, ok, err := sh.pickDownloadDirectory(initialDir)
		if err != nil {
			finish(func() { components.Toast("选择下载目录失败：" + err.Error()) })
			return
		}
		if !ok || strings.TrimSpace(chosenDir) == "" {
			finish(nil)
			return
		}
		chosenDir = strings.TrimSpace(chosenDir)

		saveCtx, cancelSave := context.WithTimeout(context.Background(), 15*time.Second)
		saveErr := transfer.SaveDownloadDirectory(saveCtx, chosenDir)
		cancelSave()
		if saveErr != nil {
			finish(func() { components.Toast("保存下载目录失败：" + saveErr.Error()) })
			return
		}

		if hasFolder {
			c.Post(func() { components.Toast("正在读取文件夹内容并加入下载队列…") })
		}
		submitCtx, cancelSubmit := context.WithTimeout(context.Background(), 3*time.Minute)
		result, submitErr := transfer.SubmitDownload(submitCtx, specs, chosenDir)
		cancelSubmit()
		finish(func() {
			if submitErr != nil {
				components.Toast("加入下载队列失败：" + submitErr.Error())
				return
			}
			if len(result.Tasks) == 0 && len(result.Skipped) == 0 {
				components.Toast("所选文件夹为空，已在目标位置创建目录")
				return
			}
			msg := downloadSubmitSummary(result)
			if len(result.Tasks) > 0 {
				components.ToastAction(msg, "查看任务", func() { sh.page.Set("tasks") })
			} else {
				components.Toast(msg)
			}
		})
	}()
}
