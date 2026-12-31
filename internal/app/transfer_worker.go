package app

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"time"

	"github.com/zeebo/xxh3"

	"minas-go/internal/nas"
)

var errUploadSkipped = errors.New("目标文件已存在，已跳过")

func (s *Services) runTransferTask(id string) {
	st := s.transferState()
	var (
		ctx       context.Context
		cancel    context.CancelFunc
		done      chan struct{}
		task      FileTransferTask
		runID     uint64
		listeners []func([]FileTransferTask)
	)
	for {
		st.mu.Lock()
		entry := st.findLocked(id)
		if entry == nil || entry.task.State != TransferStatePending || entry.cancel != nil {
			st.mu.Unlock()
			return
		}
		if transferWorkerActiveLocked(entry) {
			prevDone := entry.workerDone
			st.mu.Unlock()
			<-prevDone
			continue
		}
		ctx, cancel = context.WithCancel(context.Background())
		done = make(chan struct{})
		entry.workerDone = done
		entry.cancel = cancel
		entry.runID++
		runID = entry.runID
		entry.task.State = TransferStateRunning
		entry.task.ErrorText = ""
		entry.task.BytesPerSecond = 0
		entry.task.UpdatedAt = st.now()
		st.persistLocked()
		task = entry.task
		listeners = st.notifyLocked()
		st.mu.Unlock()
		st.emit(listeners)
		break
	}
	defer close(done)

	sem := st.upSem
	if task.Kind == TransferKindDownload {
		sem = st.downSem
	}
	var err error
	acquired := false
	select {
	case sem <- struct{}{}:
		acquired = true
	case <-ctx.Done():
		err = ctx.Err()
	}
	if acquired {
		defer func() { <-sem }()
	}
	if acquired && ctx.Err() == nil {
		switch task.Kind {
		case TransferKindDownload:
			err = s.executeDownload(ctx, task)
		case TransferKindUpload:
			err = s.executeUpload(ctx, task)
		default:
			err = fmt.Errorf("未知传输类型: %s", task.Kind)
		}
	}
	ctxErr := ctx.Err()
	cancel()

	st.mu.Lock()
	current := st.findLocked(id)
	if current == nil || current.workerDone != done {
		st.mu.Unlock()
		return
	}
	if current.runID != runID && current.task.State != TransferStateCanceled {
		st.mu.Unlock()
		return
	}
	current.cancel = nil
	switch {
	case current.task.State == TransferStateCanceled || ctxErr != nil:
		if task.Kind == TransferKindDownload && strings.TrimSpace(task.LocalPath) != "" {
			_ = os.Remove(task.LocalPath + ".part")
		}
		st.removeEntryLocked(id)
	case errors.Is(err, errUploadSkipped):
		setTransferResultLocked(current, TransferStateSkipped, errUploadSkipped.Error(), st.now())
	case err != nil:
		setTransferResultLocked(current, TransferStateFailed, err.Error(), st.now())
	default:
		setTransferResultLocked(current, TransferStateCompleted, "", st.now())
	}
	st.persistLocked()
	listeners = st.notifyLocked()
	st.mu.Unlock()
	st.emit(listeners)
}

func setTransferResultLocked(entry *transferTaskEntry, state, errText string, now time.Time) {
	entry.task.State = state
	entry.task.ErrorText = errText
	entry.task.BytesPerSecond = 0
	entry.task.UpdatedAt = now
	if state == TransferStateCompleted && entry.task.TotalBytes > 0 {
		entry.task.DoneBytes = entry.task.TotalBytes
	}
}

func (s *Services) executeDownload(ctx context.Context, task FileTransferTask) error {
	localPath := strings.TrimSpace(task.LocalPath)
	if localPath == "" {
		return fmt.Errorf("下载目标路径为空")
	}
	st := s.transferState()
	start := time.Now()
	lastTime := start
	lastBytes := task.DoneBytes
	if info, statErr := os.Stat(localPath + ".part"); statErr == nil && !info.IsDir() {
		lastBytes = info.Size()
	}
	return s.withWebDAV(ctx, func(client *nas.Client, creds nas.WebDAVCredentials) error {
		return client.DownloadWebDAVFileProgress(ctx, creds, task.DevicePath, localPath, task.TotalBytes, func(done, total int64) {
			now := time.Now()
			elapsed := now.Sub(lastTime).Seconds()
			speed := 0.0
			if elapsed > 0 && done >= lastBytes {
				speed = float64(done-lastBytes) / elapsed
			}
			lastTime = now
			lastBytes = done
			st.updateProgress(task.ID, done, total, speed)
		})
	})
}

func (s *Services) executeUpload(ctx context.Context, task FileTransferTask) error {
	info, err := os.Stat(task.LocalPath)
	if err != nil {
		return fmt.Errorf("读取本地文件失败: %w", err)
	}
	if info.IsDir() {
		return fmt.Errorf("上传源是目录")
	}
	roots, err := s.Roots(ctx)
	if err != nil {
		return err
	}
	root, ok := findRootForPath(roots, task.DestDir)
	if !ok {
		return fmt.Errorf("目标目录不在可访问的存储根目录内")
	}
	st := s.transferState()
	lastTime := time.Now()
	lastBytes := int64(0)
	tempPath := ""
	// 与官方 upload.js 一致：暂停与普通失败保留远端临时文件供下次 HEAD 续传；取消任务才删除远端临时文件。
	defer func() {
		if tempPath == "" {
			return
		}
		st.mu.Lock()
		entry := st.findLocked(task.ID)
		canceled := entry != nil && entry.task.State == TransferStateCanceled
		st.mu.Unlock()
		if !canceled {
			return
		}
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = s.withWebDAV(cleanupCtx, func(client *nas.Client, creds nas.WebDAVCredentials) error {
			return client.DeleteWebDAVPath(cleanupCtx, creds, tempPath)
		})
	}()
	err = s.withWebDAV(ctx, func(client *nas.Client, creds nas.WebDAVCredentials) error {
		if mkErr := s.ensureRemoteDirectory(ctx, client, creds, root.Path, task.DestDir); mkErr != nil {
			return mkErr
		}
		targetName := task.Name
		targetPath := joinDevicePath(task.DestDir, targetName)
		exists, existErr := client.WebDAVPathExists(ctx, creds, targetPath)
		if existErr != nil {
			return fmt.Errorf("检查目标文件失败: %w", existErr)
		}
		if exists {
			switch task.Conflict {
			case TransferConflictSkip:
				return errUploadSkipped
			case TransferConflictOverwrite:
				if removeErr := client.RemoveFiles(ctx, []string{targetPath}); removeErr != nil {
					return fmt.Errorf("删除目标旧文件失败: %w", removeErr)
				}
			default:
				uniqueName, uniqueErr := uniqueDeviceName(ctx, client, creds, task.DestDir, targetName)
				if uniqueErr != nil {
					return uniqueErr
				}
				targetName = uniqueName
				targetPath = joinDevicePath(task.DestDir, targetName)
			}
		}
		st.updateTaskFields(task.ID, func(t *FileTransferTask) {
			t.Name = targetName
			t.DevicePath = targetPath
		})

		tempDir := root.Path + "/.temp_upload_dir"
		if mkErr := client.MakeWebDAVCollection(ctx, creds, tempDir); mkErr != nil {
			return fmt.Errorf("创建上传临时目录失败: %w", mkErr)
		}
		tempPath = tempDir + "/.temptd_" + uploadTempHash(targetPath, info.ModTime().Unix(), info.Size())

		size := info.Size()
		offset := int64(0)
		remoteSize, found, headErr := client.WebDAVRemoteFileSize(ctx, creds, tempPath)
		if headErr == nil && found {
			if remoteSize < 0 || remoteSize > size {
				_ = client.DeleteWebDAVPath(ctx, creds, tempPath)
			} else {
				offset = remoteSize
			}
		}
		lastBytes = offset
		st.updateProgress(task.ID, offset, size, 0)

		if offset < size {
			if putErr := client.PutWebDAVFileRange(ctx, creds, tempPath, task.LocalPath, offset, func(done, total int64) {
				now := time.Now()
				elapsed := now.Sub(lastTime).Seconds()
				speed := 0.0
				if elapsed > 0 && done >= lastBytes {
					speed = float64(done-lastBytes) / elapsed
				}
				lastTime = now
				lastBytes = done
				st.updateProgress(task.ID, done, total, speed)
			}); putErr != nil {
				return fmt.Errorf("上传文件失败: %w", putErr)
			}
		}
		// 官方仅在续传（offset>0）时做本地与设备 XXH3-64 哈希一致性比对；首传直接落盘。
		if offset > 0 {
			localHash, localErr := localXXH3Hex(task.LocalPath)
			if localErr != nil {
				return localErr
			}
			serverHash, hashErr := client.GetFileXXHash(ctx, tempPath)
			if hashErr != nil {
				return fmt.Errorf("校验上传文件失败: %w", hashErr)
			}
			if strings.TrimSpace(localHash) != strings.ToLower(strings.TrimSpace(serverHash)) {
				_ = client.DeleteWebDAVPath(ctx, creds, tempPath)
				tempPath = ""
				return fmt.Errorf("上传校验不一致，已删除远端临时文件，重试将从头上传")
			}
		}
		overwrite := task.Conflict == TransferConflictOverwrite
		if moveErr := client.MoveWebDAVPath(ctx, creds, tempPath, targetPath, overwrite); moveErr != nil {
			return fmt.Errorf("保存上传文件失败: %w", moveErr)
		}
		tempPath = ""
		return nil
	})
	return err
}

func (s *Services) ensureRemoteDirectory(ctx context.Context, client *nas.Client, creds nas.WebDAVCredentials, rootPath, dir string) error {
	cleanRoot := strings.TrimRight(path.Clean(rootPath), "/")
	cleanDir := path.Clean(strings.TrimSpace(dir))
	if cleanDir == cleanRoot {
		return nil
	}
	if !strings.HasPrefix(cleanDir, cleanRoot+"/") {
		return fmt.Errorf("目标目录超出存储根目录: %s", dir)
	}
	rel := strings.TrimPrefix(cleanDir, cleanRoot+"/")
	current := cleanRoot
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("目标目录包含非法路径段: %s", dir)
		}
		current = current + "/" + seg
		if err := client.MakeWebDAVCollection(ctx, creds, current); err != nil {
			return fmt.Errorf("创建远端子目录失败: %w", err)
		}
	}
	return nil
}

func localXXH3Hex(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("读取本地文件计算哈希失败: %w", err)
	}
	defer file.Close()
	h := xxh3.New()
	if _, err := io.Copy(h, file); err != nil {
		return "", fmt.Errorf("计算本地文件 XXH3-64 哈希失败: %w", err)
	}
	return fmt.Sprintf("%016x", h.Sum64()), nil
}

func findRootForPath(roots []FileRoot, target string) (FileRoot, bool) {
	cleaned := path.Clean(strings.TrimSpace(target))
	for _, root := range roots {
		if cleaned == root.Path || strings.HasPrefix(cleaned, root.Path+"/") {
			return root, true
		}
	}
	return FileRoot{}, false
}

func uploadTempHash(targetPath string, mtimeUnix, size int64) string {
	sum := md5.Sum([]byte(fmt.Sprintf("%s|%d|%d", targetPath, mtimeUnix, size)))
	return hex.EncodeToString(sum[:])[:10]
}

func uniqueDeviceName(ctx context.Context, client *nas.Client, creds nas.WebDAVCredentials, dir, name string) (string, error) {
	ext := path.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for index := 1; index < 1000; index++ {
		candidate := fmt.Sprintf("%s (%d)%s", base, index, ext)
		full := joinDevicePath(dir, candidate)
		exists, err := client.WebDAVPathExists(ctx, creds, full)
		if err != nil {
			return "", fmt.Errorf("检查目标文件名失败: %w", err)
		}
		if !exists {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("同名文件过多，无法生成新文件名")
}
