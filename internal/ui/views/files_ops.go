package views

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

func (sh *Shell) runFileAction(label string, fn func(context.Context) error, after func()) {
	c := ui.Current()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		err := fn(ctx)
		c.Post(func() {
			if err != nil {
				components.Toast(label + "失败：" + err.Error())
				return
			}
			components.Toast(label + "成功")
			if after != nil {
				after()
			}
		})
	}()
}

func (sh *Shell) fileSelectAllCurrent(m *filesModel) {
	if m.trashModeSig.Peek() {
		for _, item := range m.trash {
			m.selected.Set(m.trashKey(item), true)
		}
		return
	}
	for _, entry := range m.entries {
		m.selected.Set(m.entryKey(entry), true)
	}
}

func (sh *Shell) fileOpenExternal(entry app.FileEntry) {
	svc := sh.fileService
	if svc == nil {
		return
	}
	c := ui.Current()
	components.Toast("正在调用外部播放器…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err := svc.OpenExternalFile(ctx, entry)
		c.Post(func() {
			if err != nil {
				components.Toast("打开外部播放器失败：" + err.Error())
				return
			}
			components.Toast("已调用外部播放器")
		})
	}()
}

func (sh *Shell) filePickUpload(m *filesModel, svc app.FileService) {
	if sh.transferService == nil {
		components.Toast("传输服务未初始化")
		return
	}
	if !m.trashModeSig.Peek() && strings.TrimSpace(m.path) == "" {
		components.Toast("请先进入目标目录")
		return
	}
	c := ui.Current()
	go func() {
		defer func() {
			if r := recover(); r != nil {
				c.Post(func() { components.Toast(fmt.Sprintf("打开文件对话框失败: %v", r)) })
			}
		}()
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "选择上传文件", Multiple: true})
		c.Post(func() {
			if err != nil {
				components.Toast("选择文件失败：" + err.Error())
				return
			}
			if len(paths) == 0 {
				return
			}
			m.uploadPaths = append([]string(nil), paths...)
			m.uploadOpen.Set(true)
		})
	}()
}

func (sh *Shell) pickUploadFolder() (string, bool, error) {
	if sh.uploadDirPicker != nil {
		return sh.uploadDirPicker("选择要上传的文件夹")
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:       "选择要上传的文件夹",
		ButtonLabel: "选择文件夹",
		Directory:   true,
	})
	if err != nil {
		return "", false, err
	}
	if len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
		return "", false, nil
	}
	return strings.TrimSpace(paths[0]), true, nil
}

func (sh *Shell) fileCanUploadHere(m *filesModel) bool {
	if !sh.checkFileWriteAllowed() {
		return false
	}
	if sh.transferService == nil {
		components.Toast("传输服务未初始化")
		return false
	}
	if m.trashModeSig.Peek() {
		components.Toast("回收站模式下不能上传文件，请先返回文件目录")
		return false
	}
	if m.sourceModeSig.Peek() != "files" || m.searchActiveSig.Peek() {
		components.Toast("请先切回「文件」目录视图并退出搜索后再上传")
		return false
	}
	if strings.TrimSpace(m.path) == "" {
		components.Toast("请先进入目标目录")
		return false
	}
	return true
}

func (sh *Shell) filePickUploadFolder(m *filesModel) {
	if !sh.fileCanUploadHere(m) {
		return
	}
	c := ui.Current()
	go func() {
		defer func() {
			if r := recover(); r != nil {
				c.Post(func() { components.Toast(fmt.Sprintf("打开文件夹对话框失败: %v", r)) })
			}
		}()
		dir, ok, err := sh.pickUploadFolder()
		c.Post(func() {
			if err != nil {
				components.Toast("选择文件夹失败：" + err.Error())
				return
			}
			if !ok || strings.TrimSpace(dir) == "" {
				return
			}
			m.uploadPaths = []string{strings.TrimSpace(dir)}
			m.uploadOpen.Set(true)
		})
	}()
}

func (sh *Shell) fileDropUpload(m *filesModel, paths []string) {
	if len(paths) == 0 {
		return
	}
	m.dropHoverSig.Set(false)
	if !sh.fileCanUploadHere(m) {
		return
	}
	m.uploadPaths = append([]string(nil), paths...)
	m.uploadOpen.Set(true)
}

func (sh *Shell) fileOpenWithSystem(entry app.FileEntry) {
	svc := sh.fileService
	if svc == nil || strings.TrimSpace(entry.Path) == "" {
		return
	}
	c := ui.Current()
	components.Toast("正在准备本地副本并调用系统默认程序…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		err := svc.OpenWithSystemApp(ctx, entry)
		c.Post(func() {
			if err != nil {
				components.Toast("打开文件失败：" + err.Error())
				return
			}
			components.Toast("已调用系统默认程序打开")
		})
	}()
}

func (sh *Shell) fileSubmitUpload(m *filesModel, policy string) {
	transfer := sh.transferService
	paths := append([]string(nil), m.uploadPaths...)
	m.uploadOpen.Set(false)
	m.uploadPaths = nil
	if transfer == nil || len(paths) == 0 {
		return
	}
	dest := m.path
	c := ui.Current()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		tasks, err := transfer.SubmitUpload(ctx, paths, dest, policy)
		c.Post(func() {
			if err != nil {
				components.Toast("加入上传队列失败：" + err.Error())
				return
			}
			if len(tasks) == 0 {
				components.Toast("没有需要上传的文件，空文件夹已在后台创建")
				return
			}
			components.ToastAction(fmt.Sprintf("已加入 %d 个文件到上传队列", len(tasks)), "查看任务", func() {
				sh.page.Set("tasks")
			})
		})
	}()
}

func (sh *Shell) filePromptNewFolder(m *filesModel) {
	m.nameAction = "mkdir"
	m.nameTarget = ""
	m.nameParent = m.path
	m.nameTitleS.Set("新建文件夹")
	m.nameInput.Set("")
	m.nameHintS.Set("")
	m.nameOpen.Set(true)
}

func (sh *Shell) filePromptRename(m *filesModel, entry app.FileEntry) {
	m.nameAction = "rename"
	m.nameTarget = entry.Path
	m.nameParent = entry.Parent
	m.nameTitleS.Set("重命名")
	m.nameInput.Set(entry.Name)
	m.nameHintS.Set("")
	m.nameOpen.Set(true)
}

func (sh *Shell) fileConfirmName(m *filesModel, svc app.FileService) {
	if !sh.checkFileWriteAllowed() {
		return
	}
	name := strings.TrimSpace(m.nameInput.Peek())
	if name == "" {
		m.nameHintS.Set("名称不能为空")
		return
	}
	action := m.nameAction
	target := m.nameTarget
	parent := m.nameParent
	m.nameOpen.Set(false)
	sh.runFileAction(map[string]string{"mkdir": "新建文件夹", "rename": "重命名"}[action], func(ctx context.Context) error {
		switch action {
		case "mkdir":
			return svc.CreateFolder(ctx, parent, name)
		case "rename":
			return svc.Rename(ctx, target, name)
		default:
			return fmt.Errorf("未知操作")
		}
	}, func() {
		m.clearDetail()
		m.refresh()
	})
}

func (sh *Shell) fileRequestTrash(m *filesModel, entries []app.FileEntry) {
	var targets []app.FileEntry
	for _, entry := range entries {
		if !entry.IsDir && strings.TrimSpace(entry.Path) == "" {
			continue
		}
		targets = append(targets, entry)
	}
	if len(targets) == 0 {
		components.Toast("请选择要移入回收站的文件")
		return
	}
	m.confirmEntries = targets
	m.trashConfirmOpen.Set(true)
}

func (sh *Shell) fileExecuteTrash(m *filesModel) {
	if !sh.checkFileWriteAllowed() {
		return
	}
	targets := append([]app.FileEntry(nil), m.confirmEntries...)
	m.trashConfirmOpen.Set(false)
	svc := sh.fileService
	if svc == nil || len(targets) == 0 {
		return
	}
	paths := make([]string, 0, len(targets))
	for _, entry := range targets {
		paths = append(paths, entry.Path)
	}
	sh.runFileAction("移入回收站", func(ctx context.Context) error {
		return svc.MoveToTrash(ctx, paths)
	}, func() {
		m.selected.Clear()
		m.clearDetail()
		m.setSelectMode(false)
		m.refresh()
	})
}

func (sh *Shell) fileRequestPermanentDelete(m *filesModel, entries []app.FileEntry) {
	if len(entries) == 0 {
		return
	}
	m.confirmEntries = append([]app.FileEntry(nil), entries...)
	m.deleteConfirmOpen.Set(true)
}

func (sh *Shell) fileExecutePermanentDelete(m *filesModel) {
	if !sh.checkFileWriteAllowed() {
		return
	}
	targets := append([]app.FileEntry(nil), m.confirmEntries...)
	m.deleteConfirmOpen.Set(false)
	svc := sh.fileService
	if svc == nil || len(targets) == 0 {
		return
	}
	paths := make([]string, 0, len(targets))
	for _, entry := range targets {
		paths = append(paths, entry.Path)
	}
	sh.runFileAction("永久删除", func(ctx context.Context) error {
		return svc.DeletePermanently(ctx, paths)
	}, func() {
		m.selected.Clear()
		m.clearDetail()
		m.setSelectMode(false)
		m.refresh()
	})
}

func trashRequestForItems(items []app.TrashItem) app.TrashRequest {
	grouped := map[string][]string{}
	var order []string
	for _, item := range items {
		if item.TrashID == "" {
			continue
		}
		if _, ok := grouped[item.TrashID]; !ok {
			order = append(order, item.TrashID)
		}
		grouped[item.TrashID] = append(grouped[item.TrashID], item.Name)
	}
	var req app.TrashRequest
	for _, id := range order {
		req.Selections = append(req.Selections, app.TrashSelection{TrashID: id, Names: grouped[id]})
	}
	return req
}

func (sh *Shell) fileRequestRestore(m *filesModel, toDir bool) {
	items := m.selectedTrashItems()
	if len(items) == 0 {
		components.Toast("请选择要恢复的条目")
		return
	}
	req := trashRequestForItems(items)
	if toDir {
		sh.openDirPicker(m, "restoreTo", nil, req)
		return
	}
	m.confirmTrash = req
	m.restoreConfirmOpen.Set(true)
}

func (sh *Shell) fileExecuteRestore(m *filesModel, toDir bool, dest string) {
	if !sh.checkFileWriteAllowed() {
		return
	}
	req := m.confirmTrash
	m.confirmTrash = app.TrashRequest{}
	m.restoreConfirmOpen.Set(false)
	m.dirPickOpen.Set(false)
	svc := sh.fileService
	if svc == nil {
		return
	}
	sh.runFileAction("恢复", func(ctx context.Context) error {
		if toDir {
			return svc.RestoreTrashTo(ctx, req, dest)
		}
		return svc.RestoreTrash(ctx, req)
	}, func() {
		m.selected.Clear()
		m.setSelectMode(false)
		m.beginTrashLoad()
		m.trashTick.Update(func(n int) int { return n + 1 })
	})
}

func (sh *Shell) fileRequestTrashDelete(m *filesModel) {
	items := m.selectedTrashItems()
	if len(items) == 0 {
		components.Toast("请选择要彻底删除的条目")
		return
	}
	m.confirmTrash = trashRequestForItems(items)
	m.purgeConfirmOpen.Set(true)
}

func (sh *Shell) fileExecuteTrashDelete(m *filesModel) {
	if !sh.checkFileWriteAllowed() {
		return
	}
	req := m.confirmTrash
	m.confirmTrash = app.TrashRequest{}
	m.purgeConfirmOpen.Set(false)
	svc := sh.fileService
	if svc == nil {
		return
	}
	sh.runFileAction("彻底删除", func(ctx context.Context) error {
		return svc.DeleteTrash(ctx, req)
	}, func() {
		m.selected.Clear()
		m.setSelectMode(false)
		m.beginTrashLoad()
		m.trashTick.Update(func(n int) int { return n + 1 })
	})
}

func (sh *Shell) fileRequestEmptyTrash(m *filesModel) {
	m.emptyTrashOpen.Set(true)
}

func (sh *Shell) fileExecuteEmptyTrash(m *filesModel) {
	if !sh.checkFileWriteAllowed() {
		return
	}
	m.emptyTrashOpen.Set(false)
	svc := sh.fileService
	if svc == nil {
		return
	}
	sh.runFileAction("清空回收站", func(ctx context.Context) error {
		return svc.EmptyTrash(ctx)
	}, func() {
		m.selected.Clear()
		m.setSelectMode(false)
		m.beginTrashLoad()
		m.trashTick.Update(func(n int) int { return n + 1 })
	})
}

func (sh *Shell) openDirPicker(m *filesModel, mode string, targets []app.FileEntry, trashReq app.TrashRequest) {
	start := m.path
	if strings.TrimSpace(start) == "" && len(m.roots) > 0 {
		start = m.roots[0].Path
	}
	m.dirPickMode = mode
	m.dirPickTargets = append([]app.FileEntry(nil), targets...)
	m.dirPickTrash = trashReq
	m.dirPickParent.Set(start)
	m.dirPickEntries.Set(nil)
	m.dirPickMeta.Set(fileListMeta{Loading: true})
	m.dirPickTick.Update(func(n int) int { return n + 1 })
	m.dirPickOpen.Set(true)
}

func (sh *Shell) filePickDestination(m *filesModel, action string, entries []app.FileEntry) {
	if len(entries) == 0 {
		components.Toast("请选择要操作的文件")
		return
	}
	sh.openDirPicker(m, action, entries, app.TrashRequest{})
}

func (sh *Shell) fileConfirmDestination(m *filesModel, svc app.FileService, dest string) {
	if !sh.checkFileWriteAllowed() {
		return
	}
	mode := m.dirPickMode
	targets := append([]app.FileEntry(nil), m.dirPickTargets...)
	trashReq := m.dirPickTrash
	m.dirPickOpen.Set(false)
	if mode == "restoreTo" {
		m.confirmTrash = trashReq
		sh.fileExecuteRestore(m, true, dest)
		return
	}
	paths := make([]string, 0, len(targets))
	for _, entry := range targets {
		paths = append(paths, entry.Path)
	}
	label := map[string]string{"copy": "复制", "move": "移动"}[mode]
	if label == "" {
		return
	}
	sh.runFileAction(label, func(ctx context.Context) error {
		if mode == "copy" {
			return svc.Copy(ctx, paths, dest)
		}
		return svc.Move(ctx, paths, dest)
	}, func() {
		m.selected.Clear()
		m.clearDetail()
		m.setSelectMode(false)
		m.refresh()
	})
}

func (sh *Shell) fileContextMenu(m *filesModel, menu *ui.Menu, entry app.FileEntry) {
	key := m.entryKey(entry)
	targets := []app.FileEntry{entry}
	if m.selectMode.Peek() && m.selected.PeekHas(key) {
		if selected := m.selectedEntries(); len(selected) > 0 {
			targets = selected
		}
	}
	suffix := ""
	if len(targets) > 1 {
		suffix = fmt.Sprintf(" %d 项", len(targets))
	}
	if len(targets) == 1 {
		if entry.IsDir {
			menu.Item("打开文件夹").OnClick(func() { m.openPath(entry.Path) })
			menu.Item("详情").OnClick(func() { m.setDetail(entry) })
		} else {
			if isImageFileEntry(entry) && !m.trashModeSig.Peek() {
				menu.Item("打开大图").OnClick(func() { sh.openFileImageViewer(m, entry) })
			}
			menu.Item("查看预览").OnClick(func() { m.setDetail(entry) })
		}
	}
	menu.Item("下载" + suffix).OnClick(func() { sh.fileRequestDownload(m, targets) })
	allFavorite := len(targets) > 0
	for _, target := range targets {
		if !target.Favorite {
			allFavorite = false
			break
		}
	}
	if allFavorite {
		menu.Item("取消收藏" + suffix).OnClick(func() { sh.fileSetFavorite(m, targets, false) })
	} else {
		menu.Item("添加收藏" + suffix).OnClick(func() { sh.fileSetFavorite(m, targets, true) })
	}
	if m.sourceModeSig.Peek() == "recent" {
		menu.Item("从最近打开移除" + suffix).OnClick(func() { sh.fileDeleteOpenHistory(m, targets) })
	}
	if len(targets) == 1 {
		menu.Item("重命名").OnClick(func() { sh.filePromptRename(m, entry) })
	}
	menu.Item("复制到…").OnClick(func() { sh.filePickDestination(m, "copy", targets) })
	menu.Item("移动到…").OnClick(func() { sh.filePickDestination(m, "move", targets) })
	menu.Separator()
	menu.Item("移入回收站" + suffix).Danger().OnClick(func() { sh.fileRequestTrash(m, targets) })
	menu.Item("永久删除" + suffix).Danger().OnClick(func() { sh.fileRequestPermanentDelete(m, targets) })
	if m.selectMode.Peek() {
		menu.Separator()
		if m.selected.PeekHas(key) {
			menu.Item("取消选择此项").OnClick(func() { m.selected.Delete(key) })
		} else {
			menu.Item("选择此项").OnClick(func() { m.selected.Set(key, true) })
		}
		menu.Item("清除全部选择").OnClick(func() { m.selected.Clear() })
	}
}

func (sh *Shell) trashContextMenu(m *filesModel, menu *ui.Menu, item app.TrashItem) {
	key := m.trashKey(item)
	targets := []app.TrashItem{item}
	if m.selectMode.Peek() && m.selected.PeekHas(key) {
		if selected := m.selectedTrashItems(); len(selected) > 0 {
			targets = selected
		}
	}
	req := trashRequestForItems(targets)
	suffix := ""
	if len(targets) > 1 {
		suffix = fmt.Sprintf(" %d 项", len(targets))
	}
	menu.Item("恢复到原位置" + suffix).OnClick(func() {
		m.confirmTrash = req
		m.restoreConfirmOpen.Set(true)
	})
	menu.Item("恢复到目录…").OnClick(func() {
		sh.openDirPicker(m, "restoreTo", nil, req)
	})
	menu.Separator()
	menu.Item("彻底删除" + suffix).Danger().OnClick(func() {
		m.confirmTrash = req
		m.purgeConfirmOpen.Set(true)
	})
}

type dirPickReq struct {
	Open   bool
	Parent string
	Tick   int
}

type dirPickResult struct {
	Parent  string
	Entries []app.FileEntry
	ErrText string
}

func (sh *Shell) filesDialogs(m *filesModel, svc app.FileService) {
	// 名称输入弹窗（新建文件夹、重命名）
	ui.Dialog(m.nameOpen, func(panel ui.Element) {
		ui.Text(func() string { return m.nameTitleS.Get() }).Style(style.FontSize(theme.FontSubtitle), theme.EmphasisWeight(style.Bold))
		input := ui.TextInput(m.nameInput)
		input.Placeholder("输入名称")
		input.OnSubmit(func() { sh.fileConfirmName(m, svc) })
		input.Label("名称输入框")
		input.Style(
			style.Width(style.Fill),
			style.Padding(theme.Space2, theme.Space3),
			style.Radius(theme.RadiusSmall),
			style.BorderWidth(theme.BorderWidthThin),
			style.BorderColor(theme.CardBorder),
			style.Background(theme.ThumbPlaceholder),
		)
		ui.Text(func() string { return m.nameHintS.Get() }).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.Danger))
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space2)).Children(func() {
			ui.Box().Style(style.Grow(1))
			components.SoftButton("确定", func() { sh.fileConfirmName(m, svc) })
			components.SoftButton("取消", func() { m.nameOpen.Set(false) })
		})
	})

	// 上传冲突策略
	ui.Dialog(m.uploadOpen, func(panel ui.Element) {
		ui.Text("选择同名文件处理方式").Style(style.FontSize(theme.FontSubtitle), theme.EmphasisWeight(style.Bold))
		ui.Text(func() string {
			return fmt.Sprintf("已选择 %d 个本地文件或文件夹，上传到当前目录（文件夹自动递归展开）。", len(m.uploadPaths))
		}).
			Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
		ui.Row().Style(style.Width(style.Fill), style.Gap(theme.Space2), style.Wrap(true)).Children(func() {
			components.SoftButton("同名跳过", func() { sh.fileSubmitUpload(m, app.TransferConflictSkip) })
			components.SoftButton("自动重命名", func() { sh.fileSubmitUpload(m, app.TransferConflictRename) })
			components.DangerButton("覆盖目标", func() { sh.fileSubmitUpload(m, app.TransferConflictOverwrite) })
			components.StaticPill("取消", false, func() { m.uploadOpen.Set(false) })
		})
	})

	// 确认弹窗
	components.ConfirmDialog(m.trashConfirmOpen, func() string { return "移入回收站" }, func() string {
		if len(m.confirmEntries) == 1 {
			return fmt.Sprintf("确定将「%s」移入回收站吗？回收站保留 30 天，可在回收站中恢复。", m.confirmEntries[0].Name)
		}
		return fmt.Sprintf("确定将选中的 %d 项移入回收站吗？回收站保留 30 天，可在回收站中恢复。", len(m.confirmEntries))
	}, "移入回收站", func() { sh.fileExecuteTrash(m) })

	components.ConfirmDialog(m.deleteConfirmOpen, func() string { return "永久删除" }, func() string {
		if len(m.confirmEntries) == 1 {
			return fmt.Sprintf("确定永久删除「%s」吗？此操作无法恢复。", m.confirmEntries[0].Name)
		}
		return fmt.Sprintf("确定永久删除选中的 %d 项吗？此操作无法恢复。", len(m.confirmEntries))
	}, "永久删除", func() { sh.fileExecutePermanentDelete(m) })

	ui.AlertDialog(m.restoreConfirmOpen, "恢复选中项", func() string {
		count := 0
		for _, sel := range m.confirmTrash.Selections {
			count += len(sel.Names)
		}
		return fmt.Sprintf("将选中的 %d 项恢复到原来的位置。", count)
	}, ui.AlertButton{Label: "取消"}, ui.AlertButton{Label: "恢复", OnClick: func() {
		sh.fileExecuteRestore(m, false, "")
	}})

	ui.AlertDialog(m.purgeConfirmOpen, "彻底删除回收站条目", func() string {
		count := 0
		for _, sel := range m.confirmTrash.Selections {
			count += len(sel.Names)
		}
		return fmt.Sprintf("将彻底删除选中的 %d 项，此操作无法恢复。", count)
	}, ui.AlertButton{Label: "取消"}, ui.AlertButton{Label: "彻底删除", Destructive: true, OnClick: func() {
		sh.fileExecuteTrashDelete(m)
	}})

	ui.AlertDialog(m.emptyTrashOpen, "清空回收站", "回收站中的所有条目将被永久删除，此操作无法恢复。",
		ui.AlertButton{Label: "取消"}, ui.AlertButton{Label: "清空回收站", Destructive: true, OnClick: func() {
			sh.fileExecuteEmptyTrash(m)
		}})

	ui.AlertDialog(m.clearOpenHistoryOpen, "清空最近打开记录", "仅从最近打开列表移除全部记录，不会删除设备上的文件。",
		ui.AlertButton{Label: "取消"}, ui.AlertButton{Label: "确认清空记录", Destructive: true, OnClick: func() {
			sh.fileClearOpenHistory(m, svc)
		}})

	// 目录选择弹窗
	dirAsync := ui.NewAsync(func() dirPickReq {
		return dirPickReq{Open: m.dirPickOpen.Get(), Parent: m.dirPickParent.Get(), Tick: m.dirPickTick.Get()}
	}, func(ctx context.Context, req dirPickReq) (dirPickResult, error) {
		if !req.Open || req.Parent == "" {
			return dirPickResult{Parent: req.Parent}, nil
		}
		page, err := svc.List(ctx, app.FileQuery{Parent: req.Parent, OrderBy: "name", PageSize: 300})
		if err != nil {
			return dirPickResult{Parent: req.Parent, ErrText: err.Error()}, nil
		}
		dirs := make([]app.FileEntry, 0, len(page.Entries))
		for _, entry := range page.Entries {
			if entry.IsDir {
				dirs = append(dirs, entry)
			}
		}
		return dirPickResult{Parent: req.Parent, Entries: dirs}, nil
	})
	ui.WatchFunc(func() dirPickResult { return dirAsync.Get() }, func(res dirPickResult, _ dirPickResult) {
		if !m.dirPickOpen.Peek() || res.Parent != m.dirPickParent.Peek() {
			return
		}
		if res.ErrText != "" {
			m.dirPickMeta.Set(fileListMeta{Ready: true, ErrText: res.ErrText})
			m.dirPickEntries.Set([]app.FileEntry{})
			return
		}
		m.dirPickMeta.Set(fileListMeta{Ready: true})
		m.dirPickEntries.Set(res.Entries)
	}, nil)
	ui.Dialog(m.dirPickOpen, func(panel ui.Element) {
		title := map[string]string{"copy": "选择复制到的目录", "move": "选择移动到的目录", "restoreTo": "选择恢复到的目录"}[m.dirPickMode]
		if title == "" {
			title = "选择目录"
		}
		ui.Text(title).Style(style.FontSize(theme.FontSubtitle), theme.EmphasisWeight(style.Bold))
		ui.Text(func() string { return m.dirPickParent.Get() }).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
		ui.Row().Style(style.Width(style.Fill), style.Gap(theme.Space2)).Children(func() {
			components.StaticPill("上一级", false, func() {
				parent := m.dirPickParent.Peek()
				if root, ok := m.rootForPath(parent); ok && path.Clean(parent) != root.Path {
					m.dirPickParent.Set(path.Dir(parent))
					m.dirPickMeta.Set(fileListMeta{Loading: true})
					m.dirPickTick.Update(func(n int) int { return n + 1 })
				}
			})
			components.StaticPill("选择当前目录", true, func() {
				sh.fileConfirmDestination(m, svc, m.dirPickParent.Peek())
			})
			components.StaticPill("取消", false, func() { m.dirPickOpen.Set(false) })
		})
		ui.Show(func() bool { return m.dirPickMeta.Get().ErrText != "" }, func() {
			ui.Text(func() string { return "读取目录失败: " + m.dirPickMeta.Get().ErrText }).Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.Danger))
		})
		ui.ScrollView().Style(style.Width(style.Fill), style.Height(theme.FilePreviewHeight*2)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space1)).Children(func() {
				ui.Show(func() bool { return len(m.dirPickEntries.Get()) == 0 }, func() {
					ui.Text("当前目录没有子文件夹").Style(style.FontSize(theme.FontCaption), style.TextColor(style.Palette.TextMuted))
				})
				ui.For(func() []app.FileEntry {
					return m.dirPickEntries.Get()
				}, func(entry app.FileEntry) string { return entry.Path }, func(entry app.FileEntry) {
					e := entry
					components.StaticPill(e.Name, false, func() {
						m.dirPickParent.Set(e.Path)
						m.dirPickMeta.Set(fileListMeta{Loading: true})
						m.dirPickTick.Update(func(n int) int { return n + 1 })
					})
				})
			})
		})
	})
}
