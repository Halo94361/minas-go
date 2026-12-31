package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

const (
	Version           = 1
	DefaultLuCIPort   = 443
	DefaultWebDAVPort = 5000
)

var (
	ErrNoDevice             = errors.New("未配置设备")
	ErrActiveDeviceNotFound = errors.New("当前设备不存在")
)

// Config 是便携配置文件的内容。
type Config struct {
	Version      int                    `json:"version"`
	Active       string                 `json:"active_device,omitempty"`
	Devices      []Device               `json:"devices,omitempty"`
	Appearance   *Appearance            `json:"appearance,omitempty"`
	WindowStates map[string]WindowState `json:"window_states,omitempty"`
	DownloadDir  string                 `json:"download_dir,omitempty"`
	WebZoom      int                    `json:"web_zoom,omitempty"`
}

// WindowState 是窗口位置、尺寸与最大化状态的持久化结构。
type WindowState struct {
	X           int  `json:"x"`
	Y           int  `json:"y"`
	Width       int  `json:"width"`
	Height      int  `json:"height"`
	Maximized   bool `json:"maximized,omitempty"`
	FullScreen  bool `json:"fullScreen,omitempty"`
	PixelX      int  `json:"pixelX,omitempty"`
	PixelY      int  `json:"pixelY,omitempty"`
	PixelWidth  int  `json:"pixelWidth,omitempty"`
	PixelHeight int  `json:"pixelHeight,omitempty"`
}

// Device 描述一个局域网设备连接配置。
type Device struct {
	Name       string `json:"name"`
	Host       string `json:"host"`
	LuCIPort   int    `json:"luci_port,omitempty"`
	WebDAVPort int    `json:"webdav_port,omitempty"`
	CertDir    string `json:"cert_dir,omitempty"`
	CertUID    string `json:"cert_uid,omitempty"`
	CertDID    string `json:"cert_did,omitempty"`
}

// Default 返回默认配置。
func Default() *Config {
	appearance := DefaultAppearance()
	return &Config{Version: Version, Appearance: &appearance}
}

// Normalize 填充默认值并清理空白。
func (c *Config) Normalize() {
	if c == nil {
		return
	}
	if c.Version <= 0 {
		c.Version = Version
	}
	c.Active = strings.TrimSpace(c.Active)
	c.DownloadDir = strings.TrimSpace(c.DownloadDir)
	switch {
	case c.WebZoom <= 0:
		c.WebZoom = 80
	case c.WebZoom < 50:
		c.WebZoom = 50
	case c.WebZoom > 200:
		c.WebZoom = 200
	}
	for i := range c.Devices {
		c.Devices[i] = c.Devices[i].Normalized()
	}
	if c.Appearance == nil {
		appearance := DefaultAppearance()
		c.Appearance = &appearance
	} else {
		appearance := c.Appearance.Normalized()
		c.Appearance = &appearance
	}
}

// Normalized 返回填充默认值后的设备配置。
func (d Device) Normalized() Device {
	d.Name = strings.TrimSpace(d.Name)
	d.Host = strings.TrimSpace(d.Host)
	d.CertDir = strings.TrimSpace(d.CertDir)
	d.CertUID = strings.TrimSpace(d.CertUID)
	d.CertDID = strings.TrimSpace(d.CertDID)
	if d.Name == "" {
		d.Name = d.Host
	}
	if d.LuCIPort == 0 {
		d.LuCIPort = DefaultLuCIPort
	}
	if d.WebDAVPort == 0 {
		d.WebDAVPort = DefaultWebDAVPort
	}
	return d
}

// Validate 检查设备配置字段。
func (d Device) Validate() error {
	if d.Name == "" {
		return errors.New("设备名称不能为空")
	}
	if d.Host == "" {
		return errors.New("设备地址不能为空")
	}
	if d.LuCIPort < 1 || d.LuCIPort > 65535 {
		return fmt.Errorf("LuCI 端口超出范围: %d", d.LuCIPort)
	}
	if d.WebDAVPort < 1 || d.WebDAVPort > 65535 {
		return fmt.Errorf("WebDAV 端口超出范围: %d", d.WebDAVPort)
	}
	return nil
}

// Validate 检查配置版本、设备字段与名称唯一性。
func (c *Config) Validate() error {
	if c.Version != Version {
		return fmt.Errorf("不支持的配置版本: %d", c.Version)
	}
	seen := make(map[string]struct{}, len(c.Devices))
	for i, d := range c.Devices {
		if err := d.Validate(); err != nil {
			return fmt.Errorf("设备 %d: %w", i+1, err)
		}
		if _, exists := seen[d.Name]; exists {
			return fmt.Errorf("设备名称重复: %s", d.Name)
		}
		seen[d.Name] = struct{}{}
	}
	if c.Active != "" {
		if _, exists := seen[c.Active]; !exists {
			return fmt.Errorf("%w: %s", ErrActiveDeviceNotFound, c.Active)
		}
	}
	if c.Appearance != nil {
		if err := c.Appearance.Normalized().Validate(); err != nil {
			return fmt.Errorf("外观配置: %w", err)
		}
	}
	return nil
}

// ActiveDevice 返回当前设备配置。
func (c *Config) ActiveDevice() (Device, error) {
	if c == nil || len(c.Devices) == 0 {
		return Device{}, ErrNoDevice
	}
	if c.Active == "" {
		if len(c.Devices) == 1 {
			return c.Devices[0].Normalized(), nil
		}
		return Device{}, errors.New("配置了多个设备，需要指定当前设备")
	}
	for _, d := range c.Devices {
		if d.Name == c.Active {
			return d.Normalized(), nil
		}
	}
	return Device{}, fmt.Errorf("%w: %s", ErrActiveDeviceNotFound, c.Active)
}

// UpsertDevice 添加或更新设备配置。
func (c *Config) UpsertDevice(d Device) {
	d = d.Normalized()
	for i, existing := range c.Devices {
		if existing.Name == d.Name {
			c.Devices[i] = d
			return
		}
	}
	c.Devices = append(c.Devices, d)
	if c.Active == "" {
		c.Active = d.Name
	}
}

// SetActive 切换当前设备。
func (c *Config) SetActive(name string) error {
	for _, d := range c.Devices {
		if d.Name == name {
			c.Active = name
			return nil
		}
	}
	return fmt.Errorf("%w: %s", ErrActiveDeviceNotFound, name)
}

// RemoveDevice 删除设备配置并返回是否存在。
func (c *Config) RemoveDevice(name string) bool {
	index := -1
	for i, d := range c.Devices {
		if d.Name == name {
			index = i
			break
		}
	}
	if index < 0 {
		return false
	}
	c.Devices = append(c.Devices[:index], c.Devices[index+1:]...)
	if c.Active == name {
		c.Active = ""
		if len(c.Devices) > 0 {
			c.Active = c.Devices[0].Name
		}
	}
	return true
}

// Load 读取配置文件，文件不存在时返回默认配置。
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取配置文件: %w", err)
	}
	cfg := Default()
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("解析配置文件: %w", err)
	}
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("校验配置文件: %w", err)
	}
	return cfg, nil
}

// Save 以原子方式写入配置文件。
func Save(path string, cfg *Config) error {
	snapshot := Config{Version: cfg.Version, Active: cfg.Active, Devices: append([]Device(nil), cfg.Devices...), WindowStates: maps.Clone(cfg.WindowStates), DownloadDir: cfg.DownloadDir, WebZoom: cfg.WebZoom}
	if cfg.Appearance != nil {
		appearance := *cfg.Appearance
		snapshot.Appearance = &appearance
	}
	snapshot.Normalize()
	if err := snapshot.Validate(); err != nil {
		return fmt.Errorf("校验配置: %w", err)
	}
	data, err := json.MarshalIndent(&snapshot, "", "  ")
	if err != nil {
		return fmt.Errorf("编码配置: %w", err)
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建配置目录: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时配置文件: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("写入临时配置文件: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时配置文件: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("替换配置文件: %w", err)
	}
	return nil
}
