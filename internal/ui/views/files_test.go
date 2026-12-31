package views

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"path"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
)

type fakeFileBackend struct {
	*fakeDashboardService
	mu             sync.Mutex
	queries        []app.FileQuery
	searchCalls    []app.FileSearchQuery
	createdFolders []string
	renamed        [][2]string
	copies         [][2]string
	moves          [][2]string
	trashed        [][]string
	removed        [][]string
	restored       []app.TrashRequest
	restoredTo     []string
	trashDeleted   []app.TrashRequest
	emptied        bool
	externalOpened []string
	trashItems     []app.TrashItem
	dirEntries     map[string][]app.FileEntry
	previewByName  map[string]app.FilePreview
	originalCalls  []string
	searchResult   app.FilePage
	favoriteItems  []app.FileEntry
	searchHistory  []string
	openHistory    []app.FileEntry
	favActions     []favoriteAction
	clearHistoryN  int
	delOpenCalls   [][]string
	systemOpened   []string
}

var testPNG = func() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}()

func newFakeFileBackend() *fakeFileBackend {
	return &fakeFileBackend{
		fakeDashboardService: &fakeDashboardService{},
		trashItems: []app.TrashItem{{
			Name: "old.txt", Parent: "/home/u1/pool0/data", FullPath: "/home/u1/pool0/data/old.txt",
			TrashID: "priv_1", SizeBytes: 12, DeletedMillis: time.Date(2026, 12, 26, 10, 0, 0, 0, time.Local).UnixMilli(),
			Category: "text",
		}},
	}
}

func (f *fakeFileBackend) Roots(ctx context.Context) ([]app.FileRoot, error) {
	return []app.FileRoot{{Name: "存储空间", AliasRoot: "/home/u1", DataDir: "/pool0/data", Path: "/home/u1/pool0/data"}}, nil
}

func (f *fakeFileBackend) List(ctx context.Context, query app.FileQuery) (app.FilePage, error) {
	f.mu.Lock()
	f.queries = append(f.queries, query)
	f.mu.Unlock()
	root := "/home/u1/pool0/data"
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	dirKey := strings.TrimRight(query.Parent, "/")
	if f.dirEntries != nil {
		if entries, ok := f.dirEntries[dirKey]; ok {
			copied := append([]app.FileEntry(nil), entries...)
			return app.FilePage{Entries: copied, TotalSize: uint64(len(copied))}, nil
		}
	}
	switch dirKey {
	case root:
		entries := []app.FileEntry{
			{Name: "docs", Parent: root, Path: path.Join(root, "docs"), IsDir: true, Children: 3, ModifiedMillis: now.UnixMilli(), ModifiedAt: now, Category: "folder"},
			{Name: "note.txt", Parent: root, Path: path.Join(root, "note.txt"), SizeBytes: 12, ModifiedMillis: now.Add(-time.Hour).UnixMilli(), ModifiedAt: now.Add(-time.Hour), Category: "text"},
			{Name: "photo.jpg", Parent: root, Path: path.Join(root, "photo.jpg"), SizeBytes: 1024, ModifiedMillis: now.Add(-2 * time.Hour).UnixMilli(), ModifiedAt: now.Add(-2 * time.Hour), Category: "image"},
			{Name: "clip.mp4", Parent: root, Path: path.Join(root, "clip.mp4"), SizeBytes: 2048, ModifiedMillis: now.Add(-3 * time.Hour).UnixMilli(), ModifiedAt: now.Add(-3 * time.Hour), Category: "video"},
		}
		return app.FilePage{Entries: entries, TotalSize: uint64(len(entries))}, nil
	case path.Join(root, "docs"):
		entries := []app.FileEntry{
			{Name: "inner.md", Parent: path.Join(root, "docs"), Path: path.Join(root, "docs", "inner.md"), SizeBytes: 64, ModifiedMillis: now.UnixMilli(), ModifiedAt: now, Category: "text"},
		}
		return app.FilePage{Entries: entries, TotalSize: 1}, nil
	default:
		return app.FilePage{Entries: []app.FileEntry{}}, nil
	}
}

func (f *fakeFileBackend) Detail(ctx context.Context, filePath string) (app.FileDetail, error) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	return app.FileDetail{
		Path: filePath, Type: "file", SizeBytes: 12, ModifiedMillis: now.UnixMilli(), ModifiedAt: now,
		Owner: "u1", Category: "text",
	}, nil
}

func (f *fakeFileBackend) Search(ctx context.Context, query app.FileSearchQuery) (app.FilePage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.searchCalls = append(f.searchCalls, query)
	page := f.searchResult
	page.Entries = append([]app.FileEntry(nil), f.searchResult.Entries...)
	return page, nil
}

func (f *fakeFileBackend) CreateFolder(ctx context.Context, parent, name string) error {
	f.mu.Lock()
	f.createdFolders = append(f.createdFolders, path.Join(parent, name))
	f.mu.Unlock()
	return nil
}

func (f *fakeFileBackend) Rename(ctx context.Context, filePath, newName string) error {
	f.mu.Lock()
	f.renamed = append(f.renamed, [2]string{filePath, newName})
	f.mu.Unlock()
	return nil
}

func (f *fakeFileBackend) Copy(ctx context.Context, paths []string, destDir string) error {
	f.mu.Lock()
	for _, p := range paths {
		f.copies = append(f.copies, [2]string{p, destDir})
	}
	f.mu.Unlock()
	return nil
}

func (f *fakeFileBackend) Move(ctx context.Context, paths []string, destDir string) error {
	f.mu.Lock()
	for _, p := range paths {
		f.moves = append(f.moves, [2]string{p, destDir})
	}
	f.mu.Unlock()
	return nil
}

func (f *fakeFileBackend) MoveToTrash(ctx context.Context, paths []string) error {
	f.mu.Lock()
	f.trashed = append(f.trashed, append([]string(nil), paths...))
	f.mu.Unlock()
	return nil
}

func (f *fakeFileBackend) DeletePermanently(ctx context.Context, paths []string) error {
	f.mu.Lock()
	f.removed = append(f.removed, append([]string(nil), paths...))
	f.mu.Unlock()
	return nil
}

func (f *fakeFileBackend) TrashBins(ctx context.Context) ([]app.TrashBin, error) {
	return []app.TrashBin{{ID: "priv_1", Categories: []app.TrashCategory{{Name: "文件", Type: "filemgr"}}}}, nil
}

func (f *fakeFileBackend) TrashFiles(ctx context.Context, query app.FileTrashQuery) (app.FileTrashPage, error) {
	f.mu.Lock()
	items := append([]app.TrashItem(nil), f.trashItems...)
	f.mu.Unlock()
	return app.FileTrashPage{Entries: items, TotalSize: uint64(len(items))}, nil
}

func (f *fakeFileBackend) RestoreTrash(ctx context.Context, req app.TrashRequest) error {
	f.mu.Lock()
	f.restored = append(f.restored, req)
	f.mu.Unlock()
	return nil
}

func (f *fakeFileBackend) RestoreTrashTo(ctx context.Context, req app.TrashRequest, destDir string) error {
	f.mu.Lock()
	f.restoredTo = append(f.restoredTo, destDir)
	f.mu.Unlock()
	return nil
}

func (f *fakeFileBackend) DeleteTrash(ctx context.Context, req app.TrashRequest) error {
	f.mu.Lock()
	f.trashDeleted = append(f.trashDeleted, req)
	f.mu.Unlock()
	return nil
}

func (f *fakeFileBackend) EmptyTrash(ctx context.Context) error {
	f.mu.Lock()
	f.emptied = true
	f.mu.Unlock()
	return nil
}

func (f *fakeFileBackend) Preview(ctx context.Context, filePath string) (app.FilePreview, error) {
	base := path.Base(filePath)
	if p, ok := f.previewByName[base]; ok {
		return p, nil
	}
	switch {
	case strings.HasSuffix(base, ".txt") || strings.HasSuffix(base, ".md"):
		return app.FilePreview{Kind: "text", Name: base, Path: filePath, Text: "hello preview"}, nil
	case strings.HasSuffix(base, ".jpg") || strings.HasSuffix(base, ".png"):
		return app.FilePreview{Kind: "image", Name: base, Path: filePath, Data: testPNG}, nil
	default:
		return app.FilePreview{Kind: "media", Name: base, Path: filePath}, nil
	}
}

func (f *fakeFileBackend) OriginalImage(ctx context.Context, filePath string, sizeBytes uint64) ([]byte, error) {
	f.mu.Lock()
	f.originalCalls = append(f.originalCalls, filePath)
	f.mu.Unlock()
	base := path.Base(filePath)
	if p, ok := f.previewByName[base]; ok && len(p.Data) > 0 {
		return p.Data, nil
	}
	return testPNG, nil
}

func (f *fakeFileBackend) FileStreamURL(ctx context.Context, entry app.FileEntry) (string, error) {
	return "http://127.0.0.1:1/stream/file.mp4", nil
}

func (f *fakeFileBackend) OpenWithSystemApp(ctx context.Context, entry app.FileEntry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.systemOpened = append(f.systemOpened, entry.Path)
	return nil
}

func (f *fakeFileBackend) OpenExternalFile(ctx context.Context, entry app.FileEntry) error {
	f.mu.Lock()
	f.externalOpened = append(f.externalOpened, entry.Path)
	f.mu.Unlock()
	return nil
}

type fakeTransferBackend struct {
	mu                sync.Mutex
	tasks             []app.FileTransferTask
	deviceTasks       []app.DeviceTask
	downloads         []app.FileDownloadSpec
	downloadBatches   [][]app.FileDownloadSpec
	downloadDests     []string
	downloadDir       string
	savedDownloadDir  []string
	downloadSkips     []app.DownloadSkippedItem
	downloadRenames   []app.DownloadRenamedItem
	clearHistoryCalls int
	devCtrlCalls      []devCtrlCall
	devDelHist        [][]string
	devClearHist      []string
	uploads           [][]string
	canceled          []string
	paused            []string
	resumed           []string
	retried           []string
	uploadPolicy      string
	destDir           string
	nextSub           int
	listeners         map[int]func([]app.FileTransferTask)
}

func (f *fakeTransferBackend) emitTransfers() {
	f.mu.Lock()
	snapshot := append([]app.FileTransferTask(nil), f.tasks...)
	listeners := make([]func([]app.FileTransferTask), 0, len(f.listeners))
	for _, fn := range f.listeners {
		listeners = append(listeners, fn)
	}
	f.mu.Unlock()
	for _, fn := range listeners {
		fn(snapshot)
	}
}

func (f *fakeTransferBackend) DownloadDirectory(ctx context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.TrimSpace(f.downloadDir) != "" {
		return f.downloadDir, nil
	}
	return "D:/DefaultDownload", nil
}

func (f *fakeTransferBackend) SaveDownloadDirectory(ctx context.Context, dir string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.downloadDir = dir
	f.savedDownloadDir = append(f.savedDownloadDir, dir)
	return nil
}

func (f *fakeTransferBackend) SubmitDownload(ctx context.Context, specs []app.FileDownloadSpec, destDir string) (app.DownloadSubmitResult, error) {
	f.mu.Lock()
	f.downloads = append(f.downloads, specs...)
	f.downloadBatches = append(f.downloadBatches, append([]app.FileDownloadSpec(nil), specs...))
	f.downloadDests = append(f.downloadDests, destDir)
	created := make([]app.FileTransferTask, 0, len(specs))
	for _, spec := range specs {
		task := app.FileTransferTask{ID: "dl-" + spec.Name, Kind: app.TransferKindDownload, Name: spec.Name, DestDir: destDir, State: app.TransferStateRunning, TotalBytes: int64(spec.SizeBytes)}
		f.tasks = append(f.tasks, task)
		created = append(created, task)
	}
	res := app.DownloadSubmitResult{
		Tasks:   created,
		Skipped: append([]app.DownloadSkippedItem(nil), f.downloadSkips...),
		Renamed: append([]app.DownloadRenamedItem(nil), f.downloadRenames...),
	}
	f.mu.Unlock()
	f.emitTransfers()
	return res, nil
}

func (f *fakeTransferBackend) ClearFinishedTransfers() int {
	f.mu.Lock()
	kept := make([]app.FileTransferTask, 0, len(f.tasks))
	removed := 0
	for _, task := range f.tasks {
		switch task.State {
		case app.TransferStateCompleted, app.TransferStateFailed, app.TransferStateSkipped:
			removed++
		default:
			kept = append(kept, task)
		}
	}
	f.tasks = kept
	f.clearHistoryCalls++
	f.mu.Unlock()
	f.emitTransfers()
	return removed
}

func (f *fakeTransferBackend) SubmitUpload(ctx context.Context, localPaths []string, destDir, conflict string) ([]app.FileTransferTask, error) {
	f.mu.Lock()
	f.uploads = append(f.uploads, append([]string(nil), localPaths...))
	f.uploadPolicy = conflict
	f.destDir = destDir
	task := app.FileTransferTask{ID: "up-1", Kind: app.TransferKindUpload, Name: "upload.txt", State: app.TransferStateRunning}
	f.tasks = append(f.tasks, task)
	f.mu.Unlock()
	f.emitTransfers()
	return []app.FileTransferTask{task}, nil
}

func (f *fakeTransferBackend) TransferTasks() []app.FileTransferTask {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]app.FileTransferTask(nil), f.tasks...)
}

func (f *fakeTransferBackend) PauseTransfer(id string) error {
	f.mu.Lock()
	f.paused = append(f.paused, id)
	for i := range f.tasks {
		if f.tasks[i].ID == id {
			f.tasks[i].State = app.TransferStatePaused
			f.tasks[i].BytesPerSecond = 0
		}
	}
	f.mu.Unlock()
	f.emitTransfers()
	return nil
}

func (f *fakeTransferBackend) ResumeTransfer(ctx context.Context, id string) error {
	f.mu.Lock()
	f.resumed = append(f.resumed, id)
	for i := range f.tasks {
		if f.tasks[i].ID == id {
			f.tasks[i].State = app.TransferStateRunning
		}
	}
	f.mu.Unlock()
	f.emitTransfers()
	return nil
}

func (f *fakeTransferBackend) CancelTransfer(id string) error {
	f.mu.Lock()
	f.canceled = append(f.canceled, id)
	for i := range f.tasks {
		if f.tasks[i].ID == id {
			f.tasks = append(f.tasks[:i], f.tasks[i+1:]...)
			break
		}
	}
	f.mu.Unlock()
	f.emitTransfers()
	return nil
}

func (f *fakeTransferBackend) RetryTransfer(ctx context.Context, id string) error {
	f.mu.Lock()
	f.retried = append(f.retried, id)
	for i := range f.tasks {
		if f.tasks[i].ID == id {
			f.tasks[i].State = app.TransferStateRunning
			f.tasks[i].ErrorText = ""
		}
	}
	f.mu.Unlock()
	f.emitTransfers()
	return nil
}

func (f *fakeTransferBackend) SubscribeTransfers(fn func([]app.FileTransferTask)) func() {
	f.mu.Lock()
	if f.listeners == nil {
		f.listeners = make(map[int]func([]app.FileTransferTask))
	}
	f.nextSub++
	id := f.nextSub
	f.listeners[id] = fn
	f.mu.Unlock()
	return func() {
		f.mu.Lock()
		delete(f.listeners, id)
		f.mu.Unlock()
	}
}

func (f *fakeTransferBackend) DeviceTasks(ctx context.Context) ([]app.DeviceTask, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]app.DeviceTask(nil), f.deviceTasks...), nil
}

func waitCondition(t *testing.T, tt *ui.Tester, cond func() bool, advance time.Duration, message string) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for {
		tt.Frame()
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s; texts=%q", message, tt.Texts())
		}
		time.Sleep(10 * time.Millisecond)
		tt.Advance(advance)
	}
}

func TestFilesBrowsePreviewAndSelection(t *testing.T) {
	files := newFakeFileBackend()
	transfer := &fakeTransferBackend{}
	shell := NewShell(struct {
		app.DashboardService
		app.FileService
		app.TransferService
	}{files, files, transfer})
	tt := ui.NewTester(shell.Home, 1360, 900)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("note.txt") && tt.HasExactText("photo.jpg") }, 100*time.Millisecond, "root entries not shown")
	if !tt.HasExactText("docs") || !tt.HasExactText("clip.mp4") {
		t.Fatalf("missing entries; texts=%q", tt.Texts())
	}

	// 文本文件详情与预览
	if err := tt.Click("note.txt"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("hello preview") }, 100*time.Millisecond, "text preview not shown")
	waitCondition(t, tt, func() bool { return tt.HasExactText("所有者") || tt.HasExactText("u1") }, 100*time.Millisecond, "detail not loaded")

	// 图片预览
	if err := tt.Click("photo.jpg"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return strings.Contains(strings.Join(tt.Texts(), "|"), "photo.jpg") }, 100*time.Millisecond, "image selection failed")

	// 进入子目录并返回
	if err := tt.Click("docs"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("inner.md") }, 100*time.Millisecond, "inner.md not shown")
	if err := tt.Click("后退"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("note.txt") }, 100*time.Millisecond, "back failed")

	// 排序切换
	if err := tt.Click("时间"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		files.mu.Lock()
		defer files.mu.Unlock()
		if len(files.queries) == 0 {
			return false
		}
		last := files.queries[len(files.queries)-1]
		return last.OrderBy == "modified_time"
	}, 100*time.Millisecond, "order not applied")

	// 多选与下载
	if err := tt.Click("多选"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("note.txt"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("已选 1 项") }, 50*time.Millisecond, "selection count not shown")
	shell.downloadDirPicker = func(title, initialDir string) (string, bool, error) {
		return "D:/MockDownloads", true, nil
	}
	if err := tt.Click("下载选中"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		transfer.mu.Lock()
		defer transfer.mu.Unlock()
		return len(transfer.downloads) == 1 && transfer.downloads[0].Name == "note.txt" &&
			len(transfer.downloadDests) == 1 && transfer.downloadDests[0] == "D:/MockDownloads"
	}, 100*time.Millisecond, "download not submitted to picked dir")
	if err := tt.Click("退出多选"); err != nil {
		t.Fatal(err)
	}

	// 回收站视图与恢复确认
	if err := tt.Click("回收站"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("old.txt") }, 100*time.Millisecond, "trash list not shown")
	if err := tt.Click("old.txt"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("已选 1 项") }, 50*time.Millisecond, "trash selection not shown")
	if err := tt.Click("恢复"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("恢复选中项") }, 50*time.Millisecond, "restore confirm not shown")
}

func TestFilesOperationsDialogsAndTrashActions(t *testing.T) {
	files := newFakeFileBackend()
	transfer := &fakeTransferBackend{}
	shell := NewShell(struct {
		app.DashboardService
		app.FileService
		app.TransferService
	}{files, files, transfer})
	tt := ui.NewTester(shell.Home, 1500, 1080)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("note.txt") }, 100*time.Millisecond, "root entries not shown")

	// 新建文件夹
	if err := tt.Click("新建文件夹"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("输入名称") || tt.HasText("新建文件夹") }, 50*time.Millisecond, "new folder dialog not shown")
	if err := tt.Focus("名称输入框"); err != nil {
		t.Fatalf("focus folder name: %v", err)
	}
	tt.Type("新目录")
	if err := tt.Click("确定"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		files.mu.Lock()
		defer files.mu.Unlock()
		return len(files.createdFolders) == 1 && files.createdFolders[0] == "/home/u1/pool0/data/新目录"
	}, 100*time.Millisecond, "folder not created")

	// 选中文件并重命名
	if err := tt.Click("note.txt"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("重命名") }, 100*time.Millisecond, "detail actions not shown")
	if err := tt.Click("重命名"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Focus("名称输入框"); err != nil {
		t.Fatalf("focus rename input: %v", err)
	}
	tt.Type("2")
	if err := tt.Click("确定"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		files.mu.Lock()
		defer files.mu.Unlock()
		return len(files.renamed) == 1 && files.renamed[0][0] == "/home/u1/pool0/data/note.txt" && strings.HasSuffix(files.renamed[0][1], "2")
	}, 100*time.Millisecond, "rename not executed")

	// 复制到当前目录
	waitCondition(t, tt, func() bool { return tt.HasExactText("note.txt") }, 100*time.Millisecond, "list not refreshed after rename")
	if err := tt.Click("note.txt"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("复制到…") }, 100*time.Millisecond, "detail not reloaded")
	if err := tt.Click("复制到…"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("选择复制到的目录") }, 100*time.Millisecond, "copy dialog not shown")
	if err := tt.Click("选择当前目录"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		files.mu.Lock()
		defer files.mu.Unlock()
		return len(files.copies) == 1 && files.copies[0][1] == "/home/u1/pool0/data"
	}, 100*time.Millisecond, "copy not executed")

	// 移入回收站确认
	if err := tt.Click("note.txt"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("移入回收站") }, 100*time.Millisecond, "detail not reloaded before trash")
	if err := tt.Click("移入回收站"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		return tt.HasText("确定将「note.txt」移入回收站吗")
	}, 100*time.Millisecond, "trash confirm not shown")
	if err := tt.Click("移入回收站"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		files.mu.Lock()
		defer files.mu.Unlock()
		return len(files.trashed) == 1 && files.trashed[0][0] == "/home/u1/pool0/data/note.txt"
	}, 100*time.Millisecond, "trash action not executed")

	// 空回收站确认
	if err := tt.Click("回收站"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasExactText("old.txt") }, 100*time.Millisecond, "trash not shown")
	if err := tt.Click("清空回收站"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool { return tt.HasText("回收站中的所有条目将被永久删除") }, 100*time.Millisecond, "empty trash confirm not shown")
	if err := tt.Click("清空回收站"); err != nil {
		t.Fatal(err)
	}
	waitCondition(t, tt, func() bool {
		files.mu.Lock()
		defer files.mu.Unlock()
		return files.emptied
	}, 100*time.Millisecond, "empty trash not executed")
}
