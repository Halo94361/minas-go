package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"minas-go/internal/config"
)

// DownloadDirectory 返回记忆的下载目录；未设置或已失效时回退到便携 download 目录并确保其存在。
func (s *Services) DownloadDirectory(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.configMu.Lock()
	cfg, err := s.loadConfig()
	s.configMu.Unlock()
	if err != nil {
		return "", wrapAppError(err, "CONFIG", "读取下载目录配置失败")
	}
	if dir := strings.TrimSpace(cfg.DownloadDir); dir != "" {
		if info, statErr := os.Stat(dir); statErr == nil && info.IsDir() {
			return dir, nil
		}
	}
	fallback := filepath.Join(s.dataRoot(), "download")
	if strings.TrimSpace(s.dataRoot()) == "" {
		return "", wrapAppError(fmt.Errorf("数据目录为空"), "CONFIG", "无法确定默认下载目录")
	}
	if err := os.MkdirAll(fallback, 0o755); err != nil {
		return "", wrapAppError(err, "TRANSFER_DEST", "准备默认下载目录失败")
	}
	return fallback, nil
}

// SaveDownloadDirectory 校验本地文件夹并保存到 config.json 的 download_dir，保留设备、外观与窗口状态。
func (s *Services) SaveDownloadDirectory(ctx context.Context, dir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	raw := strings.TrimSpace(dir)
	if raw == "" {
		return wrapAppError(fmt.Errorf("目录为空"), "TRANSFER_DEST", "下载目录不能为空")
	}
	absDir, err := filepath.Abs(raw)
	if err != nil {
		return wrapAppError(err, "TRANSFER_DEST", "下载目录路径无效")
	}
	absDir = filepath.Clean(absDir)
	info, err := os.Stat(absDir)
	if err != nil || !info.IsDir() {
		return wrapAppError(fmt.Errorf("下载目录不存在或不是文件夹: %s", absDir), "TRANSFER_DEST", "选择的下载文件夹不存在，请重新选择")
	}
	s.configMu.Lock()
	defer s.configMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	cfg, err := s.loadConfig()
	if err != nil {
		return wrapAppError(err, "CONFIG", "读取配置失败，无法保存下载目录")
	}
	cfg.DownloadDir = absDir
	if err := config.Save(s.configPath(), cfg); err != nil {
		return wrapAppError(err, "CONFIG", "保存下载目录失败")
	}
	return nil
}
