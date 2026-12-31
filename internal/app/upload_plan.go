package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const maxUploadBatchFiles = 20000

type uploadFilePlan struct {
	localPath string
	name      string
	destDir   string
	size      int64
	mtime     int64
}

type uploadBatchPlan struct {
	files []uploadFilePlan
	// dirs 为需要在设备侧确保存在的远端目录（包含空目录）。
	dirs []string
}

// planLocalUploads 展开本地文件与文件夹为逐个文件的上传计划；同名目标路径在同一批内去重。
// 文件夹按顶层文件夹名映射到 dest/<文件夹名>/... 下，保留内部子目录结构。
func planLocalUploads(localPaths []string, destDir string) (uploadBatchPlan, error) {
	dest := strings.TrimRight(strings.TrimSpace(destDir), "/")
	if dest == "" {
		return uploadBatchPlan{}, wrapAppError(fmt.Errorf("上传目标目录为空"), "TRANSFER_DEST", "请先进入要上传到的目标目录")
	}
	var plan uploadBatchPlan
	seenTargets := map[string]bool{}
	seenDirs := map[string]bool{}
	addDir := func(d string) {
		d = strings.TrimRight(d, "/")
		if d != "" && !seenDirs[d] {
			seenDirs[d] = true
			plan.dirs = append(plan.dirs, d)
		}
	}

	for _, raw := range localPaths {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		localPath, err := filepath.Abs(trimmed)
		if err != nil {
			return uploadBatchPlan{}, wrapAppError(err, "TRANSFER_SOURCE", "读取本地路径失败")
		}
		info, statErr := os.Stat(localPath)
		if statErr != nil {
			return uploadBatchPlan{}, wrapAppError(statErr, "TRANSFER_SOURCE", "读取本地文件或文件夹失败")
		}
		base := filepath.Base(localPath)
		if strings.TrimSpace(base) == "" || base == "." || base == ".." || strings.ContainsAny(base, `/\`) {
			return uploadBatchPlan{}, wrapAppError(fmt.Errorf("非法文件名 %q", base), "TRANSFER_SOURCE", "本地文件或文件夹名称不合法")
		}
		if !info.IsDir() {
			if !info.Mode().IsRegular() {
				continue
			}
			targetDir := dest
			relKey := targetDir + "/" + base
			if !seenTargets[relKey] {
				seenTargets[relKey] = true
				plan.files = append(plan.files, uploadFilePlan{
					localPath: localPath, name: base, destDir: targetDir, size: info.Size(), mtime: info.ModTime().Unix(),
				})
			}
			continue
		}

		topRemote := dest + "/" + base
		addDir(topRemote)
		walkErr := filepath.WalkDir(localPath, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if d.IsDir() {
				rel, relErr := filepath.Rel(localPath, p)
				if relErr != nil {
					return relErr
				}
				relSlash := filepath.ToSlash(rel)
				if relSlash == "." {
					return nil
				}
				if strings.Count(relSlash, "/") >= 64 {
					return fmt.Errorf("文件夹层级超过上限 64 层: %s", relSlash)
				}
				addDir(topRemote + "/" + relSlash)
				return nil
			}
			finfo, infoErr := d.Info()
			if infoErr != nil {
				return infoErr
			}
			if !finfo.Mode().IsRegular() {
				return nil
			}
			rel, relErr := filepath.Rel(localPath, p)
			if relErr != nil {
				return relErr
			}
			relSlash := filepath.ToSlash(rel)
			relDir := path.Dir(relSlash)
			targetDir := topRemote
			if relDir != "." && relDir != "" {
				targetDir = topRemote + "/" + relDir
			}
			relName := path.Base(relSlash)
			key := targetDir + "/" + relName
			if seenTargets[key] {
				return nil
			}
			seenTargets[key] = true
			plan.files = append(plan.files, uploadFilePlan{
				localPath: p, name: relName, destDir: targetDir, size: finfo.Size(), mtime: finfo.ModTime().Unix(),
			})
			if len(plan.files) > maxUploadBatchFiles {
				return wrapAppError(fmt.Errorf("超过单次上传上限 %d 个文件", maxUploadBatchFiles), "TRANSFER_LIMIT", fmt.Sprintf("单次上传不能超过 %d 个文件，请分批选择", maxUploadBatchFiles))
			}
			return nil
		})
		if walkErr != nil {
			var appErr *AppError
			if errors.As(walkErr, &appErr) {
				return uploadBatchPlan{}, appErr
			}
			return uploadBatchPlan{}, wrapAppError(walkErr, "TRANSFER_SOURCE", "遍历本地文件夹失败")
		}
		if len(plan.files) > maxUploadBatchFiles {
			return uploadBatchPlan{}, wrapAppError(fmt.Errorf("超过单次上传上限 %d 个文件", maxUploadBatchFiles), "TRANSFER_LIMIT", fmt.Sprintf("单次上传不能超过 %d 个文件，请分批选择", maxUploadBatchFiles))
		}
	}
	if len(plan.files) == 0 && len(plan.dirs) == 0 {
		return uploadBatchPlan{}, wrapAppError(fmt.Errorf("未选择有效上传内容"), "TRANSFER_EMPTY", "未选择要上传的文件或文件夹")
	}
	return plan, nil
}
