package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"minas-go/internal/nas"
)

// 传输任务方向与状态常量。
const (
	TransferKindUpload   = "upload"
	TransferKindDownload = "download"

	TransferStatePending   = "pending"
	TransferStateRunning   = "running"
	TransferStatePaused    = "paused"
	TransferStateCompleted = "completed"
	TransferStateFailed    = "failed"
	TransferStateCanceled  = "canceled"
	TransferStateSkipped   = "skipped"

	TransferConflictSkip      = "skip"
	TransferConflictRename    = "rename"
	TransferConflictOverwrite = "overwrite"

	DownloadSkipSameSize = "同名且大小相同"
	DownloadSkipQueued   = "已在下载队列中"
)

const (
	transferConcurrency   = 3
	transferHistoryCap    = 200
	transferTasksFileName = "tasks.json"
)

// FileTransferTask 是本地上传下载队列中的一个任务。
type FileTransferTask struct {
	ID             string    `json:"id"`
	Kind           string    `json:"kind"`
	Name           string    `json:"name"`
	SourcePath     string    `json:"source_path"`
	DestDir        string    `json:"dest_dir"`
	DevicePath     string    `json:"device_path"`
	LocalPath      string    `json:"local_path"`
	Conflict       string    `json:"conflict,omitempty"`
	TotalBytes     int64     `json:"total_bytes"`
	DoneBytes      int64     `json:"done_bytes"`
	BytesPerSecond float64   `json:"bytes_per_second"`
	State          string    `json:"state"`
	ErrorText      string    `json:"error_text,omitempty"`
	Note           string    `json:"note,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// FileDownloadSpec 描述一次下载请求中的单个文件或文件夹。
type FileDownloadSpec struct {
	Path      string
	Name      string
	SizeBytes uint64
	IsDir     bool
}

// DownloadSkippedItem 记录因同名同大小已存在或已在队列中而跳过的下载项。
type DownloadSkippedItem struct {
	Name      string
	LocalPath string
	Reason    string
}

// DownloadRenamedItem 记录因本地同名但大小不同等原因自动改名的下载项。
type DownloadRenamedItem struct {
	OriginalName string
	NewName      string
	LocalPath    string
}

// DownloadSubmitResult 描述一次下载提交的新增任务、跳过项与重命名项。
type DownloadSubmitResult struct {
	Tasks   []FileTransferTask
	Skipped []DownloadSkippedItem
	Renamed []DownloadRenamedItem
}

// DeviceTask 是任务页展示的设备侧任务摘要。
type DeviceTask struct {
	TaskID       string
	Module       string
	Action       string
	Status       string
	SrcType      string
	Source       string
	Dest         string
	Progress     int
	HandledFiles int
	TotalFiles   int
	ErrCode      int
	ErrMsg       string
	CreateAt     time.Time
	DoneAt       time.Time
	Active       bool
}

// TransferService 提供本地上传下载队列、下载目录记忆与设备任务读取用例。
type TransferService interface {
	SubmitDownload(ctx context.Context, specs []FileDownloadSpec, destDir string) (DownloadSubmitResult, error)
	SubmitUpload(ctx context.Context, localPaths []string, destDir, conflict string) ([]FileTransferTask, error)
	DownloadDirectory(ctx context.Context) (string, error)
	SaveDownloadDirectory(ctx context.Context, dir string) error
	TransferTasks() []FileTransferTask
	PauseTransfer(id string) error
	ResumeTransfer(ctx context.Context, id string) error
	CancelTransfer(id string) error
	ClearFinishedTransfers() int
	RetryTransfer(ctx context.Context, id string) error
	SubscribeTransfers(fn func([]FileTransferTask)) func()
	DeviceTasks(ctx context.Context) ([]DeviceTask, error)
}

type transferTaskEntry struct {
	task       FileTransferTask
	cancel     context.CancelFunc
	workerDone chan struct{}
	runID      uint64
}

type transferPersistFile struct {
	Tasks []FileTransferTask `json:"tasks"`
}

type transferState struct {
	mu        sync.Mutex
	loaded    bool
	savePath  string
	entries   []*transferTaskEntry
	listeners map[int]func([]FileTransferTask)
	nextSub   int
	seq       int64
	upSem     chan struct{}
	downSem   chan struct{}
	now       func() time.Time
}

func newTransferState(dataRoot string) *transferState {
	st := &transferState{
		listeners: make(map[int]func([]FileTransferTask)),
		upSem:     make(chan struct{}, transferConcurrency),
		downSem:   make(chan struct{}, transferConcurrency),
		now:       time.Now,
	}
	if strings.TrimSpace(dataRoot) != "" {
		st.savePath = filepath.Join(dataRoot, transferTasksFileName)
	}
	st.loadFromDisk()
	return st
}

func (s *Services) transferState() *transferState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.transfer == nil {
		s.transfer = newTransferState(s.dataRoot())
	}
	return s.transfer
}

func (st *transferState) loadFromDisk() {
	if st.loaded {
		return
	}
	st.loaded = true
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.savePath == "" {
		return
	}
	data, err := os.ReadFile(st.savePath)
	if err != nil {
		return
	}
	var persisted transferPersistFile
	if json.Unmarshal(data, &persisted) != nil {
		return
	}
	changed := false
	for _, task := range persisted.Tasks {
		if task.ID == "" || task.State == TransferStateCanceled {
			changed = true
			continue
		}
		if task.State == TransferStateRunning || task.State == TransferStatePending {
			task.State = TransferStateFailed
			task.ErrorText = "上次任务未完成，可重试"
			task.BytesPerSecond = 0
			changed = true
		}
		if task.State == TransferStatePaused {
			task.BytesPerSecond = 0
			syncDownloadPartProgress(&task)
		}
		st.entries = append(st.entries, &transferTaskEntry{task: task})
	}
	if changed {
		st.persistLocked()
	}
}

func (st *transferState) persistLocked() {
	if st.savePath == "" {
		return
	}
	tasks := make([]FileTransferTask, 0, len(st.entries))
	for _, entry := range st.entries {
		if entry.task.State == TransferStateCanceled {
			continue
		}
		task := entry.task
		task.BytesPerSecond = 0
		tasks = append(tasks, task)
	}
	data, err := json.MarshalIndent(transferPersistFile{Tasks: tasks}, "", "  ")
	if err != nil {
		return
	}
	tmp := st.savePath + ".tmp"
	if err := os.MkdirAll(filepath.Dir(st.savePath), 0o755); err != nil {
		return
	}
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, st.savePath)
}

func (st *transferState) snapshotLocked() []FileTransferTask {
	out := make([]FileTransferTask, 0, len(st.entries))
	for _, entry := range st.entries {
		if entry.task.State == TransferStateCanceled {
			continue
		}
		out = append(out, entry.task)
	}
	return out
}

func syncDownloadPartProgress(task *FileTransferTask) {
	if task.Kind != TransferKindDownload || strings.TrimSpace(task.LocalPath) == "" {
		return
	}
	info, err := os.Stat(task.LocalPath + ".part")
	if err != nil || info.IsDir() {
		return
	}
	size := info.Size()
	if task.TotalBytes > 0 && size > task.TotalBytes {
		size = task.TotalBytes
	}
	task.DoneBytes = size
}

func transferWorkerActiveLocked(entry *transferTaskEntry) bool {
	if entry == nil || entry.workerDone == nil {
		return false
	}
	select {
	case <-entry.workerDone:
		return false
	default:
		return true
	}
}

func (st *transferState) removeEntryLocked(id string) {
	for i, entry := range st.entries {
		if entry.task.ID == id {
			st.entries = append(st.entries[:i], st.entries[i+1:]...)
			return
		}
	}
}

func (st *transferState) notifyLocked() []func([]FileTransferTask) {
	listeners := make([]func([]FileTransferTask), 0, len(st.listeners))
	for _, fn := range st.listeners {
		if fn != nil {
			listeners = append(listeners, fn)
		}
	}
	return listeners
}

func (st *transferState) emit(listeners []func([]FileTransferTask)) {
	if len(listeners) == 0 {
		return
	}
	snapshot := st.snapshot()
	for _, fn := range listeners {
		fn(snapshot)
	}
}

func (st *transferState) snapshot() []FileTransferTask {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.snapshotLocked()
}

func (st *transferState) findLocked(id string) *transferTaskEntry {
	for _, entry := range st.entries {
		if entry.task.ID == id {
			return entry
		}
	}
	return nil
}

func (st *transferState) newIDLocked(now time.Time) string {
	st.seq++
	return fmt.Sprintf("t%d-%d", now.UnixMilli(), st.seq)
}

func (st *transferState) appendLocked(task FileTransferTask) {
	st.insertEntryLocked(task)
	st.persistLocked()
}

func (st *transferState) insertEntryLocked(task FileTransferTask) {
	st.entries = append(st.entries, &transferTaskEntry{task: task})
	for len(st.entries) > transferHistoryCap {
		removed := false
		for i, entry := range st.entries {
			switch entry.task.State {
			case TransferStateCompleted, TransferStateFailed, TransferStateSkipped:
				st.entries = append(st.entries[:i], st.entries[i+1:]...)
				removed = true
			}
			if removed {
				break
			}
		}
		if !removed {
			break
		}
	}
}

func (st *transferState) updateProgress(id string, done, total int64, speed float64) {
	st.mu.Lock()
	entry := st.findLocked(id)
	if entry == nil {
		st.mu.Unlock()
		return
	}
	if entry.task.State == TransferStateCanceled || entry.task.State != TransferStateRunning {
		st.mu.Unlock()
		return
	}
	if total > 0 {
		entry.task.TotalBytes = total
	}
	entry.task.DoneBytes = done
	entry.task.BytesPerSecond = speed
	entry.task.UpdatedAt = st.now()
	listeners := st.notifyLocked()
	st.mu.Unlock()
	st.emit(listeners)
}

func (st *transferState) updateTaskFields(id string, fn func(*FileTransferTask)) {
	st.mu.Lock()
	entry := st.findLocked(id)
	if entry == nil || entry.task.State != TransferStateRunning {
		st.mu.Unlock()
		return
	}
	fn(&entry.task)
	entry.task.UpdatedAt = st.now()
	st.persistLocked()
	st.mu.Unlock()
}

// TransferTasks 返回当前所有传输任务的快照。
func (s *Services) TransferTasks() []FileTransferTask {
	return s.transferState().snapshot()
}

// SubscribeTransfers 订阅传输队列变化，返回取消订阅函数。
func (s *Services) SubscribeTransfers(fn func([]FileTransferTask)) func() {
	if fn == nil {
		return func() {}
	}
	st := s.transferState()
	st.mu.Lock()
	st.nextSub++
	id := st.nextSub
	st.listeners[id] = fn
	st.mu.Unlock()
	return func() {
		st.mu.Lock()
		delete(st.listeners, id)
		st.mu.Unlock()
	}
}

// SubmitDownload 把设备文件或文件夹加入下载队列；本地同名同大小跳过，同名不同大小自动改名。
func (s *Services) SubmitDownload(ctx context.Context, specs []FileDownloadSpec, destDir string) (DownloadSubmitResult, error) {
	if len(specs) == 0 {
		return DownloadSubmitResult{}, wrapAppError(fmt.Errorf("未选择下载内容"), "TRANSFER_EMPTY", "未选择要下载的文件或文件夹")
	}
	if _, err := s.Roots(ctx); err != nil {
		return DownloadSubmitResult{}, err
	}
	dir := strings.TrimSpace(destDir)
	if dir == "" {
		remembered, err := s.DownloadDirectory(ctx)
		if err != nil {
			return DownloadSubmitResult{}, err
		}
		dir = remembered
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return DownloadSubmitResult{}, wrapAppError(err, "TRANSFER_DEST", "下载目录路径无效")
	}
	dir = filepath.Clean(absDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return DownloadSubmitResult{}, wrapAppError(err, "TRANSFER_DEST", "创建下载目录失败")
	}
	st := s.transferState()
	queuedTaken := func(candidate string) bool {
		clean := strings.ToLower(filepath.Clean(candidate))
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, entry := range st.entries {
			switch entry.task.State {
			case TransferStatePending, TransferStateRunning, TransferStatePaused:
			default:
				continue
			}
			if entry.task.Kind != TransferKindDownload || entry.task.LocalPath == "" {
				continue
			}
			if strings.ToLower(filepath.Clean(entry.task.LocalPath)) == clean {
				return true
			}
		}
		return false
	}
	plan, err := planDownloadBatch(ctx, specs, dir, s.ensureUnderRoots, s.listDownloadFolderPage, queuedTaken)
	if err != nil {
		return DownloadSubmitResult{}, err
	}
	created, err := st.commitDownloadBatch(plan)
	if err != nil {
		return DownloadSubmitResult{}, err
	}
	for _, task := range created {
		go s.runTransferTask(task.ID)
	}
	return DownloadSubmitResult{Tasks: created, Skipped: plan.skipped, Renamed: plan.renamed}, nil
}

func uniqueLocalDownloadPath(dir, name string, st *transferState) string {
	return nextUniquePlannedPath(dir, name, func(candidate string) bool {
		if _, err := os.Stat(candidate); err == nil {
			return true
		}
		for _, entry := range st.entries {
			if entry.task.Kind == TransferKindDownload && entry.task.LocalPath == candidate {
				return true
			}
		}
		return false
	})
}

// SubmitUpload 把本地文件加入上传队列。
func (s *Services) SubmitUpload(ctx context.Context, localPaths []string, destDir, conflict string) ([]FileTransferTask, error) {
	if len(localPaths) == 0 {
		return nil, wrapAppError(fmt.Errorf("未选择上传文件"), "TRANSFER_EMPTY", "未选择要上传的文件")
	}
	dest, err := s.ensureUnderRoots(ctx, destDir)
	if err != nil {
		return nil, err
	}
	conflict = normalizeConflict(conflict)
	st := s.transferState()
	now := st.now()
	type pendingUpload struct {
		task       FileTransferTask
		localPath  string
		size       int64
		localMtime int64
	}
	var pending []pendingUpload
	for _, raw := range localPaths {
		localPath, absErr := filepath.Abs(strings.TrimSpace(raw))
		if absErr != nil {
			return nil, wrapAppError(absErr, "TRANSFER_SOURCE", "读取本地文件路径失败")
		}
		info, statErr := os.Stat(localPath)
		if statErr != nil {
			return nil, wrapAppError(statErr, "TRANSFER_SOURCE", "读取本地文件失败")
		}
		if info.IsDir() {
			return nil, wrapAppError(fmt.Errorf("暂不支持上传文件夹"), "TRANSFER_SOURCE", "当前版本仅支持上传文件")
		}
		pending = append(pending, pendingUpload{
			localPath:  localPath,
			size:       info.Size(),
			localMtime: info.ModTime().Unix(),
			task: FileTransferTask{
				Kind:       TransferKindUpload,
				Name:       filepath.Base(localPath),
				SourcePath: localPath,
				LocalPath:  localPath,
				DestDir:    dest,
				Conflict:   conflict,
				TotalBytes: info.Size(),
			},
		})
	}
	st.mu.Lock()
	var created []FileTransferTask
	for _, item := range pending {
		task := item.task
		task.ID = st.newIDLocked(now)
		task.State = TransferStatePending
		task.CreatedAt = now
		task.UpdatedAt = now
		st.appendLocked(task)
		created = append(created, task)
	}
	listeners := st.notifyLocked()
	st.mu.Unlock()
	st.emit(listeners)
	for _, task := range created {
		go s.runTransferTask(task.ID)
	}
	return created, nil
}

func normalizeConflict(conflict string) string {
	switch conflict {
	case TransferConflictSkip, TransferConflictRename, TransferConflictOverwrite:
		return conflict
	default:
		return TransferConflictRename
	}
}

// PauseTransfer 暂停排队中或进行中的传输任务；下载保留 .part 供继续时断点续传。
func (s *Services) PauseTransfer(id string) error {
	st := s.transferState()
	st.mu.Lock()
	entry := st.findLocked(id)
	if entry == nil {
		st.mu.Unlock()
		return wrapAppError(fmt.Errorf("任务不存在"), "TRANSFER_NOT_FOUND", "未找到该传输任务")
	}
	if entry.task.State != TransferStatePending && entry.task.State != TransferStateRunning {
		st.mu.Unlock()
		return wrapAppError(fmt.Errorf("当前状态不可暂停: %s", entry.task.State), "TRANSFER_NOT_PAUSABLE", "只有传输中或等待中的任务可以暂停")
	}
	cancel := entry.cancel
	entry.task.State = TransferStatePaused
	entry.task.ErrorText = ""
	entry.task.BytesPerSecond = 0
	entry.task.UpdatedAt = st.now()
	syncDownloadPartProgress(&entry.task)
	entry.cancel = nil
	entry.runID++
	st.persistLocked()
	listeners := st.notifyLocked()
	st.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	st.emit(listeners)
	return nil
}

// ResumeTransfer 继续已暂停的传输任务；下载从 .part 续传，上传重新发起 PUT。
func (s *Services) ResumeTransfer(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	st := s.transferState()
	st.mu.Lock()
	entry := st.findLocked(id)
	if entry == nil {
		st.mu.Unlock()
		return wrapAppError(fmt.Errorf("任务不存在"), "TRANSFER_NOT_FOUND", "未找到该传输任务")
	}
	if entry.task.State != TransferStatePaused {
		st.mu.Unlock()
		return wrapAppError(fmt.Errorf("当前状态不可继续: %s", entry.task.State), "TRANSFER_NOT_PAUSED", "只有已暂停的任务可以继续")
	}
	entry.task.State = TransferStatePending
	entry.task.ErrorText = ""
	entry.task.BytesPerSecond = 0
	entry.task.UpdatedAt = st.now()
	if entry.task.Kind == TransferKindUpload {
		entry.task.DoneBytes = 0
	} else {
		syncDownloadPartProgress(&entry.task)
	}
	st.persistLocked()
	listeners := st.notifyLocked()
	st.mu.Unlock()
	st.emit(listeners)
	go s.runTransferTask(id)
	return nil
}

// CancelTransfer 取消任务并立即从可见队列移除，同时清理临时下载文件。
func (s *Services) CancelTransfer(id string) error {
	st := s.transferState()
	st.mu.Lock()
	entry := st.findLocked(id)
	if entry == nil {
		st.mu.Unlock()
		return wrapAppError(fmt.Errorf("任务不存在"), "TRANSFER_NOT_FOUND", "未找到该传输任务")
	}
	if entry.task.State == TransferStateCanceled {
		st.mu.Unlock()
		return nil
	}
	if entry.task.State == TransferStateCompleted || entry.task.State == TransferStateFailed || entry.task.State == TransferStateSkipped {
		st.mu.Unlock()
		return nil
	}
	cancel := entry.cancel
	active := transferWorkerActiveLocked(entry)
	entry.task.State = TransferStateCanceled
	entry.task.ErrorText = ""
	entry.task.BytesPerSecond = 0
	entry.task.UpdatedAt = st.now()
	entry.cancel = nil
	if !active {
		st.removeEntryLocked(id)
	}
	st.persistLocked()
	listeners := st.notifyLocked()
	st.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if !active && entry.task.Kind == TransferKindDownload && strings.TrimSpace(entry.task.LocalPath) != "" {
		_ = os.Remove(entry.task.LocalPath + ".part")
	}
	st.emit(listeners)
	return nil
}

// ClearFinishedTransfers 清除已完成、失败和已跳过的本机记录，保留进行中、排队和已暂停任务，不删除已下载文件。
func (s *Services) ClearFinishedTransfers() int {
	st := s.transferState()
	st.mu.Lock()
	kept := make([]*transferTaskEntry, 0, len(st.entries))
	var partFiles []string
	removed := 0
	for _, entry := range st.entries {
		switch entry.task.State {
		case TransferStateCompleted, TransferStateFailed, TransferStateSkipped:
			removed++
			if entry.task.State == TransferStateFailed && entry.task.Kind == TransferKindDownload && entry.task.LocalPath != "" {
				partFiles = append(partFiles, entry.task.LocalPath+".part")
			}
		default:
			kept = append(kept, entry)
		}
	}
	if removed == 0 {
		st.mu.Unlock()
		return 0
	}
	st.entries = kept
	st.persistLocked()
	listeners := st.notifyLocked()
	st.mu.Unlock()
	for _, part := range partFiles {
		_ = os.Remove(part)
	}
	st.emit(listeners)
	return removed
}

// RetryTransfer 重新执行失败的传输任务；下载沿用已保留的 .part 断点。
func (s *Services) RetryTransfer(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	st := s.transferState()
	st.mu.Lock()
	entry := st.findLocked(id)
	if entry == nil {
		st.mu.Unlock()
		return wrapAppError(fmt.Errorf("任务不存在"), "TRANSFER_NOT_FOUND", "未找到该传输任务")
	}
	if entry.task.State != TransferStateFailed {
		st.mu.Unlock()
		return wrapAppError(fmt.Errorf("当前状态不可重试: %s", entry.task.State), "TRANSFER_NOT_RETRYABLE", "只有失败的传输任务可以重试")
	}
	entry.task.State = TransferStatePending
	entry.task.ErrorText = ""
	entry.task.BytesPerSecond = 0
	entry.task.UpdatedAt = st.now()
	if entry.task.Kind == TransferKindUpload {
		entry.task.DoneBytes = 0
	} else {
		syncDownloadPartProgress(&entry.task)
	}
	st.persistLocked()
	listeners := st.notifyLocked()
	st.mu.Unlock()
	st.emit(listeners)
	go s.runTransferTask(id)
	return nil
}

// DeviceTasks 读取设备任务中心的活动任务与历史任务。
func (s *Services) DeviceTasks(ctx context.Context) ([]DeviceTask, error) {
	client, _, err := s.clientForDevice()
	if err != nil {
		return nil, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	active, err := client.GetTaskInfo(ctx, "active", 1, 50)
	if err != nil {
		return nil, wrapAppError(err, "TASK_DEVICE", "读取设备任务失败")
	}
	history, err := client.GetTaskInfo(ctx, "history", 1, 50)
	if err != nil {
		return nil, wrapAppError(err, "TASK_DEVICE", "读取设备任务历史失败")
	}
	out := make([]DeviceTask, 0, len(active.Info)+len(history.Info))
	appendList := func(list []nas.TaskCenterTask, isActive bool) {
		for _, item := range list {
			_, createAt := parseMillisString(item.CreateTime)
			_, doneAt := parseMillisString(item.DoneTime)
			out = append(out, DeviceTask{
				TaskID:       item.TaskID,
				Module:       item.Module,
				Action:       item.Action,
				Status:       item.Status,
				SrcType:      item.SrcType,
				Source:       strings.Join(item.Src, "\n"),
				Dest:         item.Dst,
				Progress:     item.Detail.Progress,
				HandledFiles: item.Detail.HandledFiles,
				TotalFiles:   item.Detail.TotalFiles,
				ErrCode:      item.Detail.ErrCode,
				ErrMsg:       item.Detail.ErrMsg,
				CreateAt:     createAt,
				DoneAt:       doneAt,
				Active:       isActive,
			})
		}
	}
	appendList(active.Info, true)
	appendList(history.Info, false)
	return out, nil
}

func transferPercent(task FileTransferTask) int {
	if task.TotalBytes <= 0 {
		return 0
	}
	percent := int(float64(task.DoneBytes) / float64(task.TotalBytes) * 100)
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return percent
}

func formatTransferSpeed(bytesPerSec float64) string {
	if bytesPerSec <= 0 {
		return "0 B/s"
	}
	units := []string{"B/s", "KB/s", "MB/s", "GB/s"}
	value := bytesPerSec
	index := 0
	for value >= 1000 && index < len(units)-1 {
		value /= 1000
		index++
	}
	if index == 0 {
		return strconv.FormatInt(int64(value), 10) + " " + units[index]
	}
	return strconv.FormatFloat(value, 'f', 1, 64) + " " + units[index]
}
