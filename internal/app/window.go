package app

import (
	"context"
	"fmt"

	"minas-go/internal/config"
)

// WindowState 是窗口位置与尺寸在界面层和后端之间传递的结构。
type WindowState struct {
	X           int
	Y           int
	Width       int
	Height      int
	Maximized   bool
	FullScreen  bool
	PixelX      int
	PixelY      int
	PixelWidth  int
	PixelHeight int
}

// WindowStateService 读写保存在便携 config.json 中的窗口状态。
type WindowStateService interface {
	LoadWindowStates(ctx context.Context) (map[string]WindowState, error)
	SaveWindowStates(ctx context.Context, states map[string]WindowState) error
}

// LoadWindowStates 读取全部已保存的窗口状态。
func (s *Services) LoadWindowStates(ctx context.Context) (map[string]WindowState, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.configMu.Lock()
	defer s.configMu.Unlock()
	cfg, err := s.loadConfig()
	if err != nil {
		return nil, fmt.Errorf("读取窗口状态: %w", err)
	}
	out := make(map[string]WindowState, len(cfg.WindowStates))
	for k, v := range cfg.WindowStates {
		out[k] = fromConfigWindowState(v)
	}
	return out, nil
}

// SaveWindowStates 合并保存窗口状态，保留配置中的设备与外观参数。
func (s *Services) SaveWindowStates(ctx context.Context, states map[string]WindowState) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(states) == 0 {
		return nil
	}
	s.configMu.Lock()
	defer s.configMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	cfg, err := s.loadConfig()
	if err != nil {
		return fmt.Errorf("读取配置以保存窗口状态: %w", err)
	}
	if cfg.WindowStates == nil {
		cfg.WindowStates = make(map[string]config.WindowState, len(states))
	}
	for k, v := range states {
		cfg.WindowStates[k] = toConfigWindowState(v)
	}
	if err := config.Save(s.configPath(), cfg); err != nil {
		return fmt.Errorf("保存窗口状态: %w", err)
	}
	return nil
}

func fromConfigWindowState(v config.WindowState) WindowState {
	return WindowState{
		X: v.X, Y: v.Y, Width: v.Width, Height: v.Height,
		Maximized: v.Maximized, FullScreen: v.FullScreen,
		PixelX: v.PixelX, PixelY: v.PixelY, PixelWidth: v.PixelWidth, PixelHeight: v.PixelHeight,
	}
}

func toConfigWindowState(v WindowState) config.WindowState {
	return config.WindowState{
		X: v.X, Y: v.Y, Width: v.Width, Height: v.Height,
		Maximized: v.Maximized, FullScreen: v.FullScreen,
		PixelX: v.PixelX, PixelY: v.PixelY, PixelWidth: v.PixelWidth, PixelHeight: v.PixelHeight,
	}
}
