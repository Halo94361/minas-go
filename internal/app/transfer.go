package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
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
	TransferStateCompleted = "completed"
	TransferStateFailed    = "failed"
	TransferStateCanceled  = "canceled"
	TransferStateSkipped   = "skipped"

	TransferConflictSkip      = "skip"
	TransferConflictRename    = "rename"
	TransferConflictOverwrite = "overwrite"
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
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// FileDownloadSpec 描述一次下载请求中的单个文件。
type FileDownloadSpec struct {
	Path      string
	Name      string
	SizeBytes uint64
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

// TransferService 提供本地上传下载队列与设备任务读取用例。
type TransferService interface {
	SubmitDownload(ctx context.Context, specs []FileDownloadSpec, destDir string) ([]FileTransferTask, error)
	SubmitUpload(ctx context.Context, localPaths []string, destDir, conflict string) ([]FileTransferTask, error)
	TransferTasks() []FileTransferTask
	CancelTransfer(id string) error
	RetryTransfer(ctx context.Context, id string) error
	SubscribeTransfers(fn func([]FileTransferTask)) func()
	DeviceTasks(ctx context.Context) ([]DeviceTask, error)
}

type transferTaskEntry struct {
	task   FileTransferTask
	cancel context.CancelFunc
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
	for _, task := range persisted.Tasks {
		if task.State == TransferStateRunning || task.State == TransferStatePending {
			task.State = TransferStateFailed
			task.ErrorText = "上次任务未完成，可重试"
			task.BytesPerSecond = 0
		}
		if task.ID == "" {
			continue
		}
		st.entries = append(st.entries, &transferTaskEntry{task: task})
	}
}

func (st *transferState) persistLocked() {
	if st.savePath == "" {
		return
	}
	tasks := make([]FileTransferTask, 0, len(st.entries))
	for _, entry := range st.entries {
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
		out = append(out, entry.task)
	}
	return out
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
	st.entries = append(st.entries, &transferTaskEntry{task: task})
	for len(st.entries) > transferHistoryCap {
		removed := false
		for i, entry := range st.entries {
			if entry.task.State != TransferStateRunning {
				st.entries = append(st.entries[:i], st.entries[i+1:]...)
				removed = true
				break
			}
		}
		if !removed {
			break
		}
	}
	st.persistLocked()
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
	if entry == nil {
		st.mu.Unlock()
		return
	}
	fn(&entry.task)
	entry.task.UpdatedAt = st.now()
	st.persistLocked()
	st.mu.Unlock()
}

func (st *transferState) updateState(id string, state, errText string, persist bool) {
	st.mu.Lock()
	entry := st.findLocked(id)
	if entry == nil {
		st.mu.Unlock()
		return
	}
	entry.task.State = state
	entry.task.ErrorText = errText
	entry.task.BytesPerSecond = 0
	entry.task.UpdatedAt = st.now()
	if state == TransferStateCompleted {
		if entry.task.TotalBytes > 0 {
			entry.task.DoneBytes = entry.task.TotalBytes
		}
	}
	entry.cancel = nil
	if persist {
		st.persistLocked()
	}
	listeners := st.notifyLocked()
	st.mu.Unlock()
	st.emit(listeners)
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

// SubmitDownload 把设备文件加入下载队列，默认保存到便携 download 目录。
func (s *Services) SubmitDownload(ctx context.Context, specs []FileDownloadSpec, destDir string) ([]FileTransferTask, error) {
	if len(specs) == 0 {
		return nil, wrapAppError(fmt.Errorf("未选择下载文件"), "TRANSFER_EMPTY", "未选择要下载的文件")
	}
	if _, err := s.Roots(ctx); err != nil {
		return nil, err
	}
	dir := strings.TrimSpace(destDir)
	if dir == "" {
		dir = filepath.Join(s.dataRoot(), "download")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, wrapAppError(err, "TRANSFER_DEST", "创建下载目录失败")
	}
	type preparedDownload struct {
		name       string
		devicePath string
		size       uint64
	}
	prepared := make([]preparedDownload, 0, len(specs))
	for _, spec := range specs {
		devicePath, pathErr := s.ensureUnderRoots(ctx, spec.Path)
		if pathErr != nil {
			return nil, pathErr
		}
		name := strings.TrimSpace(spec.Name)
		if name == "" {
			name = path.Base(devicePath)
		}
		prepared = append(prepared, preparedDownload{name: name, devicePath: devicePath, size: spec.SizeBytes})
	}
	st := s.transferState()
	st.mu.Lock()
	var created []FileTransferTask
	now := st.now()
	for _, item := range prepared {
		localPath := uniqueLocalDownloadPath(dir, item.name, st)
		task := FileTransferTask{
			ID:         st.newIDLocked(now),
			Kind:       TransferKindDownload,
			Name:       item.name,
			SourcePath: item.devicePath,
			DevicePath: item.devicePath,
			DestDir:    dir,
			LocalPath:  localPath,
			TotalBytes: int64(item.size),
			State:      TransferStatePending,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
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

func uniqueLocalDownloadPath(dir, name string, st *transferState) string {
	taken := func(candidate string) bool {
		if _, err := os.Stat(candidate); err == nil {
			return true
		}
		for _, entry := range st.entries {
			if entry.task.Kind == TransferKindDownload && entry.task.LocalPath == candidate {
				return true
			}
		}
		return false
	}
	candidate := filepath.Join(dir, name)
	if !taken(candidate) {
		return candidate
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for index := 1; index < 10000; index++ {
		candidate = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, index, ext))
		if !taken(candidate) {
			return candidate
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, time.Now().UnixNano(), ext))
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

// CancelTransfer 取消排队中或进行中的传输任务。
func (s *Services) CancelTransfer(id string) error {
	st := s.transferState()
	st.mu.Lock()
	entry := st.findLocked(id)
	if entry == nil {
		st.mu.Unlock()
		return wrapAppError(fmt.Errorf("任务不存在"), "TRANSFER_NOT_FOUND", "未找到该传输任务")
	}
	if entry.task.State == TransferStateCompleted || entry.task.State == TransferStateFailed || entry.task.State == TransferStateCanceled || entry.task.State == TransferStateSkipped {
		st.mu.Unlock()
		return nil
	}
	cancel := entry.cancel
	entry.task.State = TransferStateCanceled
	entry.task.ErrorText = ""
	entry.task.BytesPerSecond = 0
	entry.task.UpdatedAt = st.now()
	entry.cancel = nil
	st.persistLocked()
	listeners := st.notifyLocked()
	st.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	st.emit(listeners)
	return nil
}

// RetryTransfer 重新执行失败或已取消的任务。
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
	if entry.task.State == TransferStateRunning || entry.task.State == TransferStatePending {
		st.mu.Unlock()
		return wrapAppError(fmt.Errorf("任务仍在进行"), "TRANSFER_BUSY", "任务正在进行中")
	}
	if entry.task.State == TransferStateCompleted {
		st.mu.Unlock()
		return wrapAppError(fmt.Errorf("任务已完成"), "TRANSFER_DONE", "任务已经完成")
	}
	entry.task.State = TransferStatePending
	entry.task.ErrorText = ""
	entry.task.DoneBytes = 0
	entry.task.BytesPerSecond = 0
	entry.task.UpdatedAt = st.now()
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
