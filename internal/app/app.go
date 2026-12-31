// Package app 定义界面使用的用例接口、数据类型与订阅。
package app

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"minas-go/internal/config"
	"minas-go/internal/nas"
)

// DashboardService 提供设备概览数据与网络采样。
type DashboardService interface {
	Snapshot(ctx context.Context) (DashboardSnapshot, error)
	SampleNetwork(ctx context.Context) (NetworkSample, error)
}

// Services 实现界面使用的后端用例。
type Services struct {
	paths    config.Paths
	pathsErr error

	configMu  sync.Mutex
	mu        sync.Mutex
	client    *nas.Client
	clientKey string
	album     *albumState
	video     *videoStreamState
	file      *fileServiceState
	transfer  *transferState
	sys       *deviceSystemState
	webhost   *webHostState

	// systemFileOpener 与 filePreviewDownloader 为测试可注入点；为 nil 时使用系统默认实现。
	systemFileOpener      func(localPath string) error
	filePreviewDownloader func(ctx context.Context, devicePath, destPath string, size int64) error
}

// New 使用便携数据目录创建服务集合。
func New() *Services {
	paths, err := config.PortablePaths()
	if err != nil {
		return &Services{pathsErr: err}
	}
	return &Services{paths: paths}
}

// NewWithPaths 使用指定数据目录创建服务集合。
func NewWithPaths(paths config.Paths) *Services {
	return &Services{paths: paths}
}

// ConfigFile 返回配置文件路径。
func (s *Services) ConfigFile() string {
	return s.paths.ConfigFile
}

func (s *Services) clientForDevice() (*nas.Client, config.Device, error) {
	sysSt := s.systemState()
	if s.pathsErr != nil {
		return nil, config.Device{}, fmt.Errorf("计算便携数据目录: %w", s.pathsErr)
	}
	configFile := strings.TrimSpace(s.paths.ConfigFile)
	if configFile == "" {
		return nil, config.Device{}, fmt.Errorf("配置文件路径为空")
	}
	cfg, err := config.Load(configFile)
	if err != nil {
		return nil, config.Device{}, fmt.Errorf("读取配置 %s: %w", configFile, err)
	}
	device, err := cfg.ActiveDevice()
	if err != nil {
		return nil, config.Device{}, fmt.Errorf("读取设备配置 %s: %w（使用 minas-probe -host <设备IP> -save 写入设备配置）", configFile, err)
	}
	certDir := device.CertDir
	if certDir == "" {
		certDir = config.DefaultCertDir()
	}
	device.CertDir = certDir
	key := fmt.Sprintf("%s|%d|%d|%s|%s|%s", device.Host, device.LuCIPort, device.WebDAVPort, certDir, device.CertUID, device.CertDID)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client != nil && s.clientKey == key {
		return s.client, device, nil
	}
	client, err := nas.NewClient(nas.ClientOptions{
		Host:        device.Host,
		LuCIPort:    device.LuCIPort,
		WebDAVPort:  device.WebDAVPort,
		CertOptions: nas.CertOptions{Dir: certDir, UID: device.CertUID, DID: device.CertDID},
	})
	if err != nil {
		return nil, config.Device{}, fmt.Errorf("连接设备 %s: %w", device.Host, err)
	}
	s.client = client
	s.clientKey = key
	client.OnStatusCode(func(code int, _ string) { sysSt.applyLuCICode(code) })
	return client, device, nil
}
