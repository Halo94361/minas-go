package app

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"minas-go/internal/config"
)

func TestDownloadDirectoryPersistenceAndConfigMerge(t *testing.T) {
	dir := t.TempDir()
	paths := config.Paths{Root: dir, ConfigFile: filepath.Join(dir, "config.json")}
	initial := config.Default()
	initial.Devices = []config.Device{{Name: "nas", Host: "192.168.1.50", LuCIPort: 443, WebDAVPort: 5000}}
	initial.Active = "nas"
	initial.WindowStates = map[string]config.WindowState{"main": {Width: 1280, Height: 800}}
	if err := config.Save(paths.ConfigFile, initial); err != nil {
		t.Fatal(err)
	}

	svc := NewWithPaths(paths)
	fallback, err := svc.DownloadDirectory(context.Background())
	if err != nil {
		t.Fatalf("initial DownloadDirectory error = %v", err)
	}
	if fallback != filepath.Join(dir, "download") {
		t.Fatalf("fallback dir = %q", fallback)
	}
	if info, err := os.Stat(fallback); err != nil || !info.IsDir() {
		t.Fatalf("fallback dir not created: %v", err)
	}

	chosen := filepath.Join(dir, "chosen-downloads")
	if err := os.MkdirAll(chosen, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveDownloadDirectory(context.Background(), chosen); err != nil {
		t.Fatalf("SaveDownloadDirectory error = %v", err)
	}

	reloaded := NewWithPaths(paths)
	got, err := reloaded.DownloadDirectory(context.Background())
	if err != nil || got != chosen {
		t.Fatalf("reloaded download dir = %q, err=%v, want %q", got, err, chosen)
	}
	if err := os.Remove(chosen); err != nil {
		t.Fatal(err)
	}
	if _, err := reloaded.DownloadDirectory(context.Background()); err != nil {
		t.Fatalf("missing remembered dir should fall back without error: %v", err)
	}
	if err := os.MkdirAll(chosen, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := reloaded.SaveDownloadDirectory(context.Background(), chosen); err != nil {
		t.Fatal(err)
	}

	appearance := DefaultAppearance()
	appearance.BlurRadius = 24
	if _, err := reloaded.SaveAppearance(context.Background(), appearance); err != nil {
		t.Fatalf("SaveAppearance error = %v", err)
	}
	if err := reloaded.SaveWindowStates(context.Background(), map[string]WindowState{
		"main": {X: 10, Y: 20, Width: 1440, Height: 900},
	}); err != nil {
		t.Fatalf("SaveWindowStates error = %v", err)
	}

	diskCfg, err := config.Load(paths.ConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	device, err := diskCfg.ActiveDevice()
	if err != nil || device.Host != "192.168.1.50" || diskCfg.DownloadDir != chosen || diskCfg.WindowStates["main"].Width != 1440 {
		t.Fatalf("config merge lost fields: download=%q win=%+v dev=%+v err=%v", diskCfg.DownloadDir, diskCfg.WindowStates["main"], device, err)
	}

	regularFile := filepath.Join(dir, "not-a-dir.txt")
	if err := os.WriteFile(regularFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", filepath.Join(dir, "does-not-exist"), regularFile} {
		if err := reloaded.SaveDownloadDirectory(context.Background(), bad); err == nil {
			t.Fatalf("SaveDownloadDirectory(%q) should fail", bad)
		}
	}
	afterBad, err := reloaded.DownloadDirectory(context.Background())
	if err != nil || afterBad != chosen {
		t.Fatalf("failed save overwrote remembered dir: %q err=%v", afterBad, err)
	}
}

func TestPlanAndCommitFolderDownloadPreservesTreeAndConflicts(t *testing.T) {
	baseDir := filepath.Join(t.TempDir(), "target")
	localModel := filepath.Join(baseDir, "model")
	if err := os.MkdirAll(localModel, 0o755); err != nil {
		t.Fatal(err)
	}
	// 已存在同名同大小的 _CON.txt（50 字节）应跳过；同名不同大小的 权重_alpha.safetensors 应自动改名。
	if err := os.WriteFile(filepath.Join(localModel, "_CON.txt"), make([]byte, 50), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localModel, "权重_alpha.safetensors"), make([]byte, 999), 0o644); err != nil {
		t.Fatal(err)
	}

	deviceRoot := "/home/u1/pool0/data/model"
	pages := map[string]FilePage{
		deviceRoot + "|": {
			Entries: []FileEntry{
				{Name: "sub", Path: deviceRoot + "/sub", IsDir: true, Category: "folder"},
				{Name: "权重:alpha.safetensors", Path: deviceRoot + "/权重:alpha.safetensors", SizeBytes: 100},
				{Name: "CON.txt", Path: deviceRoot + "/CON.txt", SizeBytes: 50},
				{Name: "empty", Path: deviceRoot + "/empty", IsDir: true, Category: "folder"},
			},
			HasMore: false, NextToken: "p2",
		},
		deviceRoot + "|p2": {
			Entries: []FileEntry{
				{Name: "权重?alpha.safetensors", Path: deviceRoot + "/权重?alpha.safetensors", SizeBytes: 200},
				{Name: "evil.bin", Path: "/outside/other/evil.bin", SizeBytes: 30},
			},
		},
		deviceRoot + "/sub|": {
			Entries: []FileEntry{{Name: "part1.bin", Path: deviceRoot + "/sub/part1.bin", SizeBytes: 10}},
			HasMore: false, NextToken: "s2",
		},
		deviceRoot + "/sub|s2": {
			Entries: []FileEntry{{Name: "part2.bin", Path: deviceRoot + "/sub/part2.bin", SizeBytes: 20}},
		},
	}
	var tokensRead []string
	listDir := func(ctx context.Context, dir, token string) (FilePage, error) {
		tokensRead = append(tokensRead, dir+"|"+token)
		return pages[dir+"|"+token], nil
	}
	ensurePath := func(ctx context.Context, target string) (string, error) {
		cleaned := path.Clean(target)
		if !strings.HasPrefix(cleaned, "/home/u1/") {
			return "", fmt.Errorf("outside root: %s", target)
		}
		return cleaned, nil
	}
	specs := []FileDownloadSpec{
		{Path: deviceRoot, Name: "model", IsDir: true},
		{Path: deviceRoot + "/README.txt", Name: "README.txt", SizeBytes: 12},
	}
	plan, err := planDownloadBatch(context.Background(), specs, baseDir, ensurePath, listDir, nil)
	if err != nil {
		t.Fatalf("planDownloadBatch error = %v", err)
	}
	// 文件夹内 6 个文件加独立 README 共 7 个；跳过同名同大小的 _CON.txt 后剩 6 个下载任务。
	if len(plan.files) != 6 || len(plan.skipped) != 1 || len(plan.renamed) != 2 {
		t.Fatalf("plan counts files=%d skipped=%d renamed=%d, want 6/1/2: %+v", len(plan.files), len(plan.skipped), len(plan.renamed), plan)
	}
	if plan.skipped[0].Reason != skipReasonSameSize || plan.renamed[0].NewName == plan.renamed[1].NewName {
		t.Fatalf("unexpected skip/rename records: %+v", plan)
	}
	for _, tok := range []string{deviceRoot + "|p2", deviceRoot + "/sub|s2"} {
		found := false
		for _, got := range tokensRead {
			if got == tok {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("pagination token %s not requested; got %v", tok, tokensRead)
		}
	}

	stateDir := t.TempDir()
	st := newTransferState(stateDir)
	created, err := st.commitDownloadBatch(plan)
	if err != nil {
		t.Fatalf("commitDownloadBatch error = %v", err)
	}
	if len(created) != 6 {
		t.Fatalf("committed tasks = %d, want 6", len(created))
	}
	seenLocal := make(map[string]bool, len(created))
	renamedNotes := 0
	for _, task := range created {
		if seenLocal[strings.ToLower(task.LocalPath)] {
			t.Fatalf("duplicate local path: %s", task.LocalPath)
		}
		seenLocal[strings.ToLower(task.LocalPath)] = true
		if !strings.HasPrefix(strings.ToLower(filepath.Clean(task.LocalPath)), strings.ToLower(filepath.Clean(localModel))+string(os.PathSeparator)) &&
			filepath.Base(task.LocalPath) != "README.txt" {
			t.Fatalf("folder file escaped local root %s: %s", localModel, task.LocalPath)
		}
		if strings.Contains(task.Name, "evil.bin") && task.DevicePath != deviceRoot+"/evil.bin" {
			t.Fatalf("untrusted entry path not confined to parent: %s", task.DevicePath)
		}
		if task.Note != "" {
			renamedNotes++
		}
	}
	if renamedNotes != 2 {
		t.Fatalf("renamed tasks missing notes: got %d", renamedNotes)
	}
	for _, name := range []string{"empty", "sub"} {
		if info, err := os.Stat(filepath.Join(localModel, name)); err != nil || !info.IsDir() {
			t.Fatalf("expected local directory %s: %v", name, err)
		}
	}
	if info, err := os.Stat(filepath.Join(localModel, "_CON.txt")); err != nil || info.Size() != 50 {
		t.Fatalf("skipped existing file was modified: %v", err)
	}
	if info, err := os.Stat(filepath.Join(localModel, "权重_alpha.safetensors")); err != nil || info.Size() != 999 {
		t.Fatalf("existing different-size file was overwritten: %v", err)
	}
	if got := newTransferState(stateDir).snapshot(); len(got) != 6 {
		t.Fatalf("persisted tasks count = %d, want 6", len(got))
	}
}

func TestDownloadSingleFileConflictsAndQueuedSkip(t *testing.T) {
	baseDir := t.TempDir()
	mustWrite := func(name string, size int) string {
		p := filepath.Join(baseDir, name)
		if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	samePath := mustWrite("same.bin", 100)
	mustWrite("diff.bin", 10)
	mustWrite("diff (1).bin", 10) // 占用 (1)，自动改名应落到 (2)
	queuedPath := filepath.Join(baseDir, "queued.bin")
	specs := []FileDownloadSpec{
		{Path: "/home/u1/" + filepath.ToSlash(samePath), Name: "same.bin", SizeBytes: 100},
		{Path: "/home/u1/diff.bin", Name: "diff.bin", SizeBytes: 80},
		{Path: "/home/u1/queued.bin", Name: "queued.bin", SizeBytes: 20},
	}
	ensure := func(ctx context.Context, target string) (string, error) { return path.Clean(target), nil }
	queuedTaken := func(p string) bool { return strings.EqualFold(filepath.Clean(p), filepath.Clean(queuedPath)) }
	plan, err := planDownloadBatch(context.Background(), specs, baseDir, ensure, nil, queuedTaken)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.files) != 1 || filepath.Base(plan.files[0].localPath) != "diff (2).bin" {
		t.Fatalf("expected diff (2).bin single task, got %+v", plan.files)
	}
	if len(plan.skipped) != 2 || plan.renamed == nil || len(plan.renamed) != 1 {
		t.Fatalf("skip=%d renamed=%d, want 2 skipped and 1 renamed", len(plan.skipped), len(plan.renamed))
	}
}

func TestClearFinishedTransfersKeepsActiveAndFiles(t *testing.T) {
	dir := t.TempDir()
	svc := &Services{paths: config.Paths{Root: dir}}
	st := svc.transferState()
	doneFile := filepath.Join(dir, "done.bin")
	failedPart := filepath.Join(dir, "failed.bin.part")
	_ = os.WriteFile(doneFile, []byte("finished"), 0o644)
	_ = os.WriteFile(failedPart, []byte("partial"), 0o644)

	for _, task := range []FileTransferTask{
		{ID: "done", Kind: TransferKindDownload, State: TransferStateCompleted, LocalPath: doneFile},
		{ID: "fail", Kind: TransferKindDownload, State: TransferStateFailed, LocalPath: filepath.Join(dir, "failed.bin")},
		{ID: "skip", Kind: TransferKindDownload, State: TransferStateSkipped, LocalPath: filepath.Join(dir, "skip.bin")},
		{ID: "run", Kind: TransferKindDownload, State: TransferStateRunning, LocalPath: filepath.Join(dir, "run.bin")},
		{ID: "pause", Kind: TransferKindDownload, State: TransferStatePaused, LocalPath: filepath.Join(dir, "pause.bin")},
		{ID: "pend", Kind: TransferKindDownload, State: TransferStatePending, LocalPath: filepath.Join(dir, "pend.bin")},
	} {
		st.mu.Lock()
		st.appendLocked(task)
		st.mu.Unlock()
	}
	if got := svc.ClearFinishedTransfers(); got != 3 {
		t.Fatalf("removed = %d, want 3", got)
	}
	visible := svc.TransferTasks()
	if len(visible) != 3 {
		t.Fatalf("remaining visible tasks = %d, want 3: %+v", len(visible), visible)
	}
	for _, task := range visible {
		if task.ID != "run" && task.ID != "pause" && task.ID != "pend" {
			t.Fatalf("active task removed by clear: %+v", task)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "failed.bin.part")); !os.IsNotExist(err) {
		t.Fatalf("orphan failed .part not removed: %v", err)
	}
	if info, err := os.Stat(doneFile); err != nil || info.Size() != 8 {
		t.Fatalf("downloaded file deleted by clear history: %v", err)
	}
	if got := newTransferState(dir).snapshot(); len(got) != 3 {
		t.Fatalf("persisted entries after clear = %d, want 3", len(got))
	}
}

func TestDownloadLocalSegmentAndDepthLimit(t *testing.T) {
	cases := map[string]string{
		"..":       "_",
		"CON":      "_CON",
		"con.txt":  "_con.txt",
		"a:b?.txt": "a_b_.txt",
		"":         "_",
	}
	for in, want := range cases {
		if got := sanitizeLocalDownloadSegment(in); got != want {
			t.Fatalf("sanitizeLocalDownloadSegment(%q) = %q, want %q", in, got, want)
		}
	}

	listDir := func(ctx context.Context, dir, token string) (FilePage, error) {
		next := path.Join(dir, "d")
		return FilePage{Entries: []FileEntry{{Name: "d", Path: next, IsDir: true}}}, nil
	}
	ensure := func(ctx context.Context, target string) (string, error) { return target, nil }
	_, err := planDownloadBatch(context.Background(), []FileDownloadSpec{{Path: "/root", Name: "root", IsDir: true}}, t.TempDir(), ensure, listDir, nil)
	if err == nil || !strings.Contains(err.Error(), "层级") {
		t.Fatalf("expected depth limit error, got %v", err)
	}
}
