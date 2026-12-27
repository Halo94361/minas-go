package app

import (
	"context"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	folderDownloadPageSize = 200
	folderDownloadMaxDepth = 64
	folderDownloadMaxFiles = 20000
	folderDownloadMaxDirs  = 5000
	skipReasonSameSize     = DownloadSkipSameSize
	skipReasonQueued       = DownloadSkipQueued
)

type plannedDownloadFile struct {
	displayName string
	devicePath  string
	localPath   string
	size        int64
	note        string
}

type downloadBatchPlan struct {
	baseDir string
	dirs    []string
	files   []plannedDownloadFile
	skipped []DownloadSkippedItem
	renamed []DownloadRenamedItem
}

type folderListPageFunc func(ctx context.Context, dir, token string) (FilePage, error)
type ensureDownloadPathFunc func(ctx context.Context, target string) (string, error)

func (s *Services) listDownloadFolderPage(ctx context.Context, dir, token string) (FilePage, error) {
	return s.List(ctx, FileQuery{
		Parent:       dir,
		Token:        token,
		OrderBy:      "name",
		ShowDotfiles: true,
		PageSize:     folderDownloadPageSize,
	})
}

func planDownloadBatch(
	ctx context.Context,
	specs []FileDownloadSpec,
	baseDir string,
	ensurePath ensureDownloadPathFunc,
	listDir folderListPageFunc,
	queuedTaken func(string) bool,
) (downloadBatchPlan, error) {
	plan := downloadBatchPlan{baseDir: filepath.Clean(baseDir)}
	dirSeen := make(map[string]bool, len(specs)*4)
	usedFiles := make(map[string]bool, len(specs)*8)
	pathKey := func(p string) string { return strings.ToLower(filepath.Clean(p)) }
	appendDir := func(p string) error {
		key := pathKey(p)
		if dirSeen[key] {
			return nil
		}
		if len(plan.dirs) >= folderDownloadMaxDirs {
			return wrapAppError(fmt.Errorf("子目录数量超过 %d", folderDownloadMaxDirs), "TRANSFER_LIMIT", "所选文件夹的子目录数量过多，请分批下载")
		}
		dirSeen[key] = true
		plan.dirs = append(plan.dirs, p)
		return nil
	}
	pathBlockedForNew := func(p string) bool {
		if usedFiles[pathKey(p)] {
			return true
		}
		if _, err := os.Stat(p); err == nil {
			return true
		}
		return queuedTaken != nil && queuedTaken(p)
	}
	joinDisplay := func(dir, name string) string {
		if dir == "" {
			return name
		}
		return dir + "/" + name
	}
	addFile := func(localDir, safeName, displayDir, devicePath string, size uint64) error {
		if len(plan.files) >= folderDownloadMaxFiles {
			return wrapAppError(fmt.Errorf("文件数量超过 %d", folderDownloadMaxFiles), "TRANSFER_LIMIT", "单次文件夹下载的文件数量过多，请分批下载")
		}
		expectedSize := safeByteCount(size)
		candidate := filepath.Join(localDir, safeName)
		displayName := joinDisplay(displayDir, safeName)
		note := ""

		if queuedTaken != nil && queuedTaken(candidate) {
			plan.skipped = append(plan.skipped, DownloadSkippedItem{
				Name: displayName, LocalPath: candidate, Reason: skipReasonQueued,
			})
			return nil
		}
		switch {
		case usedFiles[pathKey(candidate)]:
			newPath := nextUniquePlannedPath(localDir, safeName, pathBlockedForNew)
			newBase := filepath.Base(newPath)
			plan.renamed = append(plan.renamed, DownloadRenamedItem{
				OriginalName: safeName, NewName: newBase, LocalPath: newPath,
			})
			candidate = newPath
			displayName = joinDisplay(displayDir, newBase)
			note = fmt.Sprintf("同批下载目标文件名重复，已自动重命名为 %s", newBase)
		default:
			if info, err := os.Stat(candidate); err == nil {
				if !info.IsDir() && info.Size() == expectedSize {
					plan.skipped = append(plan.skipped, DownloadSkippedItem{
						Name: displayName, LocalPath: candidate, Reason: skipReasonSameSize,
					})
					usedFiles[pathKey(candidate)] = true
					return nil
				}
				newPath := nextUniquePlannedPath(localDir, safeName, pathBlockedForNew)
				newBase := filepath.Base(newPath)
				plan.renamed = append(plan.renamed, DownloadRenamedItem{
					OriginalName: safeName, NewName: newBase, LocalPath: newPath,
				})
				candidate = newPath
				displayName = joinDisplay(displayDir, newBase)
				note = fmt.Sprintf("本地已有同名但大小不同的文件，已自动重命名为 %s", newBase)
			}
		}
		usedFiles[pathKey(candidate)] = true
		plan.files = append(plan.files, plannedDownloadFile{
			displayName: displayName,
			devicePath:  devicePath,
			localPath:   candidate,
			size:        expectedSize,
			note:        note,
		})
		return nil
	}

	var walkFolder func(deviceDir, localDir, displayDir string, depth int, ancestors map[string]bool) error
	walkFolder = func(deviceDir, localDir, displayDir string, depth int, ancestors map[string]bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if depth > folderDownloadMaxDepth {
			return wrapAppError(fmt.Errorf("目录层级超过 %d: %s", folderDownloadMaxDepth, deviceDir), "TRANSFER_DEPTH", "文件夹层级过深，请分批下载上层子目录")
		}
		cleanDev := path.Clean(deviceDir)
		if ancestors[cleanDev] {
			return nil
		}
		ancestors[cleanDev] = true
		defer delete(ancestors, cleanDev)

		token := ""
		for {
			page, err := listDir(ctx, cleanDev, token)
			if err != nil {
				return err
			}
			for _, entry := range page.Entries {
				if err := ctx.Err(); err != nil {
					return err
				}
				rawName := strings.TrimSpace(entry.Name)
				devName := path.Base(strings.ReplaceAll(rawName, "\\", "/"))
				if devName == "" || devName == "." || devName == ".." || strings.TrimSpace(rawName) == "" {
					continue
				}
				safeName := sanitizeLocalDownloadSegment(rawName)
				childDevice := strings.TrimSpace(entry.Path)
				if childDevice == "" || path.Dir(childDevice) != path.Clean(cleanDev) {
					childDevice = joinDevicePath(cleanDev, devName)
				}
				if entry.IsDir {
					childLocal := filepath.Join(localDir, safeName)
					if err := appendDir(childLocal); err != nil {
						return err
					}
					if err := walkFolder(childDevice, childLocal, joinDisplay(displayDir, safeName), depth+1, ancestors); err != nil {
						return err
					}
					continue
				}
				if err := addFile(localDir, safeName, displayDir, childDevice, entry.SizeBytes); err != nil {
					return err
				}
			}
			nextToken := strings.TrimSpace(page.NextToken)
			if nextToken == "" {
				break
			}
			if nextToken == token {
				return wrapAppError(fmt.Errorf("目录 %s 分页游标未推进", cleanDev), "TRANSFER_PAGE", "读取文件夹分页失败，请重试")
			}
			token = nextToken
		}
		return nil
	}

	for _, spec := range specs {
		if err := ctx.Err(); err != nil {
			return downloadBatchPlan{}, err
		}
		devicePath, err := ensurePath(ctx, spec.Path)
		if err != nil {
			return downloadBatchPlan{}, err
		}
		rawName := strings.TrimSpace(spec.Name)
		if rawName == "" {
			rawName = path.Base(devicePath)
		}
		safeName := sanitizeLocalDownloadSegment(rawName)
		if spec.IsDir {
			localRoot := filepath.Join(plan.baseDir, safeName)
			if err := appendDir(localRoot); err != nil {
				return downloadBatchPlan{}, err
			}
			if err := walkFolder(devicePath, localRoot, safeName, 0, map[string]bool{}); err != nil {
				return downloadBatchPlan{}, err
			}
			continue
		}
		if err := addFile(plan.baseDir, safeName, "", devicePath, spec.SizeBytes); err != nil {
			return downloadBatchPlan{}, err
		}
	}
	return plan, nil
}

func safeByteCount(size uint64) int64 {
	if size > uint64(math.MaxInt64) {
		return math.MaxInt64
	}
	return int64(size)
}

func sanitizeLocalDownloadSegment(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || trimmed == "." || trimmed == ".." {
		return "_"
	}
	out := sanitizeFileName(trimmed)
	out = strings.ToValidUTF8(out, "")
	out = strings.TrimRight(out, " .")
	if out == "" || out == "." || out == ".." {
		return "_"
	}
	ext := filepath.Ext(out)
	stem := strings.ToUpper(strings.TrimSuffix(out, ext))
	switch stem {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return "_" + out
	}
	return out
}

func nextUniquePlannedPath(dir, name string, taken func(string) bool) string {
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

func (st *transferState) commitDownloadBatch(plan downloadBatchPlan) ([]FileTransferTask, error) {
	createdDirs := make([]string, 0, len(plan.dirs))
	rollbackDirs := func() {
		for i := len(createdDirs) - 1; i >= 0; i-- {
			_ = os.Remove(createdDirs[i])
		}
	}
	for _, dir := range plan.dirs {
		_, statErr := os.Stat(dir)
		existed := statErr == nil
		if err := os.MkdirAll(dir, 0o755); err != nil {
			rollbackDirs()
			return nil, wrapAppError(err, "TRANSFER_DEST", "创建本地下载子目录失败")
		}
		if !existed {
			createdDirs = append(createdDirs, dir)
		}
	}

	st.mu.Lock()
	now := st.now()
	created := make([]FileTransferTask, 0, len(plan.files))
	for _, item := range plan.files {
		task := FileTransferTask{
			ID:         st.newIDLocked(now),
			Kind:       TransferKindDownload,
			Name:       item.displayName,
			SourcePath: item.devicePath,
			DevicePath: item.devicePath,
			DestDir:    plan.baseDir,
			LocalPath:  item.localPath,
			TotalBytes: item.size,
			State:      TransferStatePending,
			ErrorText:  "",
			Note:       item.note,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		st.insertEntryLocked(task)
		created = append(created, task)
	}
	st.persistLocked()
	listeners := st.notifyLocked()
	st.mu.Unlock()
	st.emit(listeners)
	return created, nil
}
