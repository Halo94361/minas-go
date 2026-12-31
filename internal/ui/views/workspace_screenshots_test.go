package views

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/theme"
)

type workspaceShotMock struct {
	*readmeMockService
	files    *fakeFileBackend
	transfer *fakeTransferBackend
	docsDir  string
}

func (m *workspaceShotMock) Roots(ctx context.Context) ([]app.FileRoot, error) {
	return m.files.Roots(ctx)
}

func (m *workspaceShotMock) List(ctx context.Context, query app.FileQuery) (app.FilePage, error) {
	return m.files.List(ctx, query)
}

func (m *workspaceShotMock) Detail(ctx context.Context, filePath string) (app.FileDetail, error) {
	for _, entries := range m.files.dirEntries {
		for _, entry := range entries {
			if entry.Path != filePath {
				continue
			}
			now := time.Date(2026, 12, 27, 16, 40, 0, 0, time.Local)
			detail := app.FileDetail{
				Path: filePath, Type: "file", IsDir: entry.IsDir, SizeBytes: entry.SizeBytes,
				ModifiedMillis: entry.ModifiedMillis, ModifiedAt: entry.ModifiedAt,
				CreateMillis: now.Add(-48 * time.Hour).UnixMilli(), CreateAt: now.Add(-48 * time.Hour),
				Owner: "u1", Category: entry.Category,
			}
			if entry.IsDir {
				detail.DirCount = max(entry.Children/2, 1)
				detail.FileCount = max(entry.Children-detail.DirCount, 0)
			}
			return detail, nil
		}
	}
	return m.files.Detail(ctx, filePath)
}

func (m *workspaceShotMock) Search(ctx context.Context, q app.FileSearchQuery) (app.FilePage, error) {
	return m.files.Search(ctx, q)
}
func (m *workspaceShotMock) Favorites(ctx context.Context, q app.FileQuery) (app.FilePage, error) {
	return m.files.Favorites(ctx, q)
}
func (m *workspaceShotMock) SetFavorite(ctx context.Context, paths []string, fav bool) error {
	return m.files.SetFavorite(ctx, paths, fav)
}
func (m *workspaceShotMock) SearchHistory(ctx context.Context) ([]string, error) {
	return m.files.SearchHistory(ctx)
}
func (m *workspaceShotMock) ClearSearchHistory(ctx context.Context) error {
	return m.files.ClearSearchHistory(ctx)
}
func (m *workspaceShotMock) OpenHistory(ctx context.Context) ([]app.FileEntry, error) {
	return m.files.OpenHistory(ctx)
}
func (m *workspaceShotMock) DeleteOpenHistory(ctx context.Context, paths []string) error {
	return m.files.DeleteOpenHistory(ctx, paths)
}
func (m *workspaceShotMock) CreateFolder(ctx context.Context, parent, name string) error {
	return m.files.CreateFolder(ctx, parent, name)
}
func (m *workspaceShotMock) Rename(ctx context.Context, p, name string) error {
	return m.files.Rename(ctx, p, name)
}
func (m *workspaceShotMock) Copy(ctx context.Context, paths []string, dest string) error {
	return m.files.Copy(ctx, paths, dest)
}
func (m *workspaceShotMock) Move(ctx context.Context, paths []string, dest string) error {
	return m.files.Move(ctx, paths, dest)
}
func (m *workspaceShotMock) MoveToTrash(ctx context.Context, paths []string) error {
	return m.files.MoveToTrash(ctx, paths)
}
func (m *workspaceShotMock) DeletePermanently(ctx context.Context, paths []string) error {
	return m.files.DeletePermanently(ctx, paths)
}
func (m *workspaceShotMock) TrashBins(ctx context.Context) ([]app.TrashBin, error) {
	return m.files.TrashBins(ctx)
}
func (m *workspaceShotMock) TrashFiles(ctx context.Context, q app.FileTrashQuery) (app.FileTrashPage, error) {
	return m.files.TrashFiles(ctx, q)
}
func (m *workspaceShotMock) RestoreTrash(ctx context.Context, r app.TrashRequest) error {
	return m.files.RestoreTrash(ctx, r)
}
func (m *workspaceShotMock) RestoreTrashTo(ctx context.Context, r app.TrashRequest, dest string) error {
	return m.files.RestoreTrashTo(ctx, r, dest)
}
func (m *workspaceShotMock) DeleteTrash(ctx context.Context, r app.TrashRequest) error {
	return m.files.DeleteTrash(ctx, r)
}
func (m *workspaceShotMock) EmptyTrash(ctx context.Context) error {
	return m.files.EmptyTrash(ctx)
}

func (m *workspaceShotMock) Preview(ctx context.Context, filePath string) (app.FilePreview, error) {
	base := filepath.Base(filePath)
	if strings.HasSuffix(base, ".jpg") {
		return app.FilePreview{Kind: "image", Name: base, Path: filePath, Data: renderLandscapeArt("preview-"+base, 1280, 800)}, nil
	}
	if strings.HasSuffix(base, ".md") {
		return app.FilePreview{
			Kind: "text", Name: base, Path: filePath,
			Text: "# 会议纪要\n\n一、本周完成局域网同步稳定性验证。\n二、整理相册备份与文件归档目录。\n三、下周检查离线传输与断点续传流程。",
		}, nil
	}
	return m.files.Preview(ctx, filePath)
}

func (m *workspaceShotMock) OriginalImage(ctx context.Context, filePath string, sizeBytes uint64) ([]byte, error) {
	base := filepath.Base(filePath)
	if strings.HasSuffix(base, ".jpg") {
		return renderLandscapeArt("original-"+base, 1920, 1200), nil
	}
	return m.files.OriginalImage(ctx, filePath, sizeBytes)
}

func (m *workspaceShotMock) FileStreamURL(ctx context.Context, entry app.FileEntry) (string, error) {
	return m.files.FileStreamURL(ctx, entry)
}
func (m *workspaceShotMock) OpenExternalFile(ctx context.Context, entry app.FileEntry) error {
	return m.files.OpenExternalFile(ctx, entry)
}
func (m *workspaceShotMock) OpenWithSystemApp(ctx context.Context, entry app.FileEntry) error {
	return m.files.OpenWithSystemApp(ctx, entry)
}

func (m *workspaceShotMock) SubmitDownload(ctx context.Context, specs []app.FileDownloadSpec, dest string) (app.DownloadSubmitResult, error) {
	return m.transfer.SubmitDownload(ctx, specs, dest)
}
func (m *workspaceShotMock) SubmitUpload(ctx context.Context, paths []string, dest, conflict string) ([]app.FileTransferTask, error) {
	return m.transfer.SubmitUpload(ctx, paths, dest, conflict)
}
func (m *workspaceShotMock) DownloadDirectory(ctx context.Context) (string, error) {
	return m.transfer.DownloadDirectory(ctx)
}
func (m *workspaceShotMock) SaveDownloadDirectory(ctx context.Context, dir string) error {
	return m.transfer.SaveDownloadDirectory(ctx, dir)
}
func (m *workspaceShotMock) TransferTasks() []app.FileTransferTask { return m.transfer.TransferTasks() }
func (m *workspaceShotMock) PauseTransfer(id string) error         { return m.transfer.PauseTransfer(id) }
func (m *workspaceShotMock) ResumeTransfer(ctx context.Context, id string) error {
	return m.transfer.ResumeTransfer(ctx, id)
}
func (m *workspaceShotMock) CancelTransfer(id string) error { return m.transfer.CancelTransfer(id) }
func (m *workspaceShotMock) ClearFinishedTransfers() int {
	return m.transfer.ClearFinishedTransfers()
}
func (m *workspaceShotMock) RetryTransfer(ctx context.Context, id string) error {
	return m.transfer.RetryTransfer(ctx, id)
}
func (m *workspaceShotMock) SubscribeTransfers(fn func([]app.FileTransferTask)) func() {
	return m.transfer.SubscribeTransfers(fn)
}
func (m *workspaceShotMock) DeviceTasks(ctx context.Context) ([]app.DeviceTask, error) {
	return m.transfer.DeviceTasks(ctx)
}
func (m *workspaceShotMock) CtrlDeviceTasks(ctx context.Context, ids []string, cmd string) error {
	return m.transfer.CtrlDeviceTasks(ctx, ids, cmd)
}
func (m *workspaceShotMock) DeleteDeviceTaskHistory(ctx context.Context, ids []string) error {
	return m.transfer.DeleteDeviceTaskHistory(ctx, ids)
}
func (m *workspaceShotMock) ClearDeviceTaskHistory(ctx context.Context, status string) error {
	return m.transfer.ClearDeviceTaskHistory(ctx, status)
}

func TestGenerateWorkspaceScreenshots(t *testing.T) {
	dir := os.Getenv("MINAS_SCREENSHOT_DIR")
	if dir == "" {
		t.Skip("设置 MINAS_SCREENSHOT_DIR 后生成工作区界面截图")
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join("..", "..", "..", dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 27, 16, 40, 0, 0, time.Local)
	root := "/home/u1/pool0/data"
	docsDir := root + "/文档"
	entry := func(name, cat string, size uint64, children int, hoursAgo int, favorite bool) app.FileEntry {
		at := now.Add(-time.Duration(hoursAgo) * time.Hour)
		parent := root
		if cat != "" && strings.HasPrefix(name, "doc:") {
			name = strings.TrimPrefix(name, "doc:")
			parent = docsDir
		}
		return app.FileEntry{
			Name: name, Parent: parent, Path: parent + "/" + name,
			SizeBytes: size, Children: children, IsDir: cat == "folder", Category: cat,
			ModifiedMillis: at.UnixMilli(), ModifiedAt: at, Favorite: favorite,
		}
	}
	rootEntries := []app.FileEntry{
		entry("文档", "folder", 0, 10, 2, true),
		entry("图片素材", "folder", 0, 128, 5, false),
		entry("视频", "folder", 0, 43, 9, false),
		entry("音乐", "folder", 0, 86, 18, false),
		entry("备份", "folder", 0, 12, 26, false),
		entry("软件", "folder", 0, 15, 31, false),
		entry("归档", "folder", 0, 7, 48, false),
		entry("设计", "folder", 0, 29, 72, false),
		entry("使用手册.pdf", "document", 2_480_000, 0, 4, false),
		entry("产品演示.mp4", "video", 386_000_000, 0, 7, false),
		entry("界面参考.png", "image", 4_820_000, 0, 12, false),
		entry("说明.txt", "text", 8_400, 0, 20, false),
	}
	docsEntries := []app.FileEntry{
		entry("doc:季度归档", "folder", 0, 5, 3, false),
		entry("doc:参考模板", "folder", 0, 12, 16, false),
		entry("doc:旅行合影.jpg", "image", 8_420_000, 0, 1, true),
		entry("doc:山城夜景.jpg", "image", 6_180_000, 0, 2, false),
		entry("doc:项目计划书.pdf", "document", 1_860_000, 0, 6, false),
		entry("doc:季度预算表.xlsx", "document", 248_000, 0, 8, false),
		entry("doc:会议纪要.md", "text", 18_400, 0, 14, false),
		entry("doc:演示动画.mp4", "video", 128_000_000, 0, 22, false),
		entry("doc:需求说明.docx", "document", 320_000, 0, 28, false),
		entry("doc:素材压缩包.zip", "archive", 42_600_000, 0, 36, false),
	}
	files := newFakeFileBackend()
	files.dirEntries = map[string][]app.FileEntry{root: rootEntries, docsDir: docsEntries}

	transfer := &fakeTransferBackend{
		tasks: []app.FileTransferTask{
			{ID: "w1", Kind: app.TransferKindDownload, Name: "旅行记录原片.mp4", State: app.TransferStateRunning, TotalBytes: 18_400_000_000, DoneBytes: 7_460_000_000, BytesPerSecond: 42_600_000, DestDir: "D:/Downloads", LocalPath: "D:/Downloads/旅行记录原片.mp4", CreatedAt: now.Add(-6 * time.Minute), UpdatedAt: now},
			{ID: "w2", Kind: app.TransferKindUpload, Name: "照片备份_12月.zip", State: app.TransferStateRunning, TotalBytes: 4_200_000_000, DoneBytes: 1_890_000_000, BytesPerSecond: 28_400_000, DestDir: root + "/备份", LocalPath: "D:/Backup/照片备份_12月.zip", CreatedAt: now.Add(-4 * time.Minute), UpdatedAt: now},
			{ID: "w3", Kind: app.TransferKindDownload, Name: "设计素材合集.zip", State: app.TransferStatePaused, TotalBytes: 3_600_000_000, DoneBytes: 2_160_000_000, DestDir: "D:/Downloads", CreatedAt: now.Add(-18 * time.Minute), UpdatedAt: now.Add(-2 * time.Minute)},
			{ID: "w4", Kind: app.TransferKindUpload, Name: "离线安装包.dmg", State: app.TransferStateFailed, ErrorText: "网络连接中断，请检查局域网连接后重试", TotalBytes: 860_000_000, DoneBytes: 310_000_000, DestDir: root + "/软件", CreatedAt: now.Add(-25 * time.Minute), UpdatedAt: now.Add(-3 * time.Minute)},
			{ID: "w5", Kind: app.TransferKindDownload, Name: "设备使用手册 (1).pdf", State: app.TransferStateCompleted, TotalBytes: 8_400_000, DoneBytes: 8_400_000, LocalPath: "D:/Downloads/设备使用手册 (1).pdf", DestDir: "D:/Downloads", Note: "本地已有同名但大小不同的文件，已自动重命名为 设备使用手册 (1).pdf", CreatedAt: now.Add(-40 * time.Minute), UpdatedAt: now.Add(-36 * time.Minute)},
			{ID: "w6", Kind: app.TransferKindDownload, Name: "取消后不再展示.mp4", State: app.TransferStateCanceled, TotalBytes: 9_000_000, DoneBytes: 900_000, CreatedAt: now.Add(-50 * time.Minute), UpdatedAt: now.Add(-45 * time.Minute)},
		},
		deviceTasks: []app.DeviceTask{
			{TaskID: "d1", Action: "copy", Status: "running", Active: true, Progress: 62, HandledFiles: 8, TotalFiles: 13, Source: "/home/u1/pool0/data/图片素材/2026-12", Dest: "/home/u1/pool0/data/备份/图片素材", CreateAt: now.Add(-3 * time.Minute)},
			{TaskID: "d2", Action: "move", Status: "success", Progress: 100, HandledFiles: 11, TotalFiles: 11, Source: "/home/u1/pool0/data/下载/安装包.apk", Dest: "/home/u1/pool0/data/软件", CreateAt: now.Add(-40 * time.Minute), DoneAt: now.Add(-38 * time.Minute), ErrCode: 0, ErrMsg: "成功"},
			{TaskID: "d3", Action: "move2trashbin", Status: "success", Progress: 100, HandledFiles: 4, TotalFiles: 4, Source: "/home/u1/pool0/data/文档/旧草稿", CreateAt: now.Add(-90 * time.Minute), DoneAt: now.Add(-89 * time.Minute), ErrCode: 0, ErrMsg: "成功"},
			{TaskID: "d4", Action: "copy", Status: "failed", Progress: 36, HandledFiles: 5, TotalFiles: 14, Source: "/home/u1/pool0/data/视频/原片合集", Dest: "/home/u1/pool0/data/备份/视频", CreateAt: now.Add(-2 * time.Hour), DoneAt: now.Add(-2 * time.Hour).Add(2 * time.Minute), ErrCode: 1204, ErrMsg: "目标存储空间不足，请清理后重试"},
			{TaskID: "d5", Action: "compress", Status: "stop", Progress: 64, HandledFiles: 128, TotalFiles: 200, Source: "/home/u1/pool0/data/设计/源文件", Dest: "/home/u1/pool0/data/归档/设计源文件.zip", CreateAt: now.Add(-3 * time.Hour), DoneAt: now.Add(-3 * time.Hour).Add(5 * time.Minute)},
			{TaskID: "d6", Action: "restore_trash", Status: "success", Progress: 100, HandledFiles: 2, TotalFiles: 2, Source: "/home/u1/pool0/data/#recycle/截图.png", Dest: "/home/u1/pool0/data/文档/截图.png", CreateAt: now.Add(-5 * time.Hour), DoneAt: now.Add(-5 * time.Hour).Add(8 * time.Second)},
		},
	}

	svc := newReadmeMockService()
	svc.appearance = readmeAppearance("dark")
	ws := &workspaceShotMock{readmeMockService: svc, files: files, transfer: transfer, docsDir: docsDir}
	shell := NewShell(ws, svc)
	tt := ui.NewTester(shell.Home, 1585, 1067)
	defer tt.Close()
	theme.SetBaseFontWeightSource(func() (int, string) { return 400, theme.DefaultFontStack })

	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "使用手册.pdf")
	if err := tt.Click("文档"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "旅行合影.jpg")
	saveWorkspaceShot(t, tt, filepath.Join(dir, "files.png"))

	if err := tt.Click("旅行合影.jpg"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "文件详情")
	saveWorkspaceShot(t, tt, filepath.Join(dir, "files-detail.png"))

	if err := tt.Click("任务"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "旅行记录原片.mp4")
	saveWorkspaceShot(t, tt, filepath.Join(dir, "tasks.png"))

	if err := tt.Click("设备任务"); err != nil {
		t.Fatal(err)
	}
	pumpFrames(tt, 20, 80*time.Millisecond)
	if err := tt.Click("历史记录"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "目标存储空间不足，请清理后重试")
	saveWorkspaceShot(t, tt, filepath.Join(dir, "device-tasks.png"))
}

func saveWorkspaceShot(t *testing.T, tt *ui.Tester, path string) {
	t.Helper()
	tt.MoveTo(ui.Point{X: 140, Y: 760})
	pumpFrames(tt, 25, 80*time.Millisecond)
	saveScreenshot(t, tt, path)
}
