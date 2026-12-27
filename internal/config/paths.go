package config

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	DataDirEnv     = "MINAS_DATA_DIR"
	CertDirEnv     = "MINAS_CERT_DIR"
	ConfigFileName = "config.json"
)

// Paths 保存便携模式下的运行数据路径。
type Paths struct {
	Root       string
	ConfigFile string
	CacheDir   string
	LogDir     string
}

// PortablePaths 返回运行数据路径，默认根目录为可执行文件所在目录。
func PortablePaths() (Paths, error) {
	root := os.Getenv(DataDirEnv)
	if root == "" {
		exe, err := os.Executable()
		if err != nil {
			return Paths{}, fmt.Errorf("获取可执行文件路径: %w", err)
		}
		abs, err := filepath.Abs(exe)
		if err != nil {
			return Paths{}, fmt.Errorf("解析可执行文件路径: %w", err)
		}
		root = filepath.Dir(abs)
	} else {
		abs, err := filepath.Abs(root)
		if err != nil {
			return Paths{}, fmt.Errorf("解析数据目录: %w", err)
		}
		root = abs
	}
	return Paths{
		Root:       root,
		ConfigFile: filepath.Join(root, ConfigFileName),
		CacheDir:   filepath.Join(root, "cache"),
		LogDir:     filepath.Join(root, "logs"),
	}, nil
}

// EnsureCacheDir 创建缓存目录。
func (p Paths) EnsureCacheDir() error {
	if err := os.MkdirAll(p.CacheDir, 0o755); err != nil {
		return fmt.Errorf("创建缓存目录: %w", err)
	}
	return nil
}

// EnsureLogDir 创建日志目录。
func (p Paths) EnsureLogDir() error {
	if err := os.MkdirAll(p.LogDir, 0o755); err != nil {
		return fmt.Errorf("创建日志目录: %w", err)
	}
	return nil
}

// DefaultCertDir 返回本机官方客户端维护的证书目录。
func DefaultCertDir() string {
	if dir := os.Getenv(CertDirEnv); dir != "" {
		if abs, err := filepath.Abs(dir); err == nil {
			return abs
		}
		return dir
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		return filepath.Join(local, "minasCert")
	}
	if cache, err := os.UserCacheDir(); err == nil {
		return filepath.Join(cache, "minasCert")
	}
	return "minasCert"
}
