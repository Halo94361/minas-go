package ui

import (
	"context"

	"github.com/egoist/mygo"

	"minas-go/internal/app"
)

// windowStateStore 把 MyGo 的窗口状态持久化桥接到便携 config.json。
type windowStateStore struct {
	service app.WindowStateService
}

func (s windowStateStore) LoadWindowStates() (map[string]mygo.WindowState, error) {
	states, err := s.service.LoadWindowStates(context.Background())
	if err != nil {
		return nil, err
	}
	return toMygoWindowStates(states), nil
}

func (s windowStateStore) SaveWindowStates(states map[string]mygo.WindowState) error {
	return s.service.SaveWindowStates(context.Background(), fromMygoWindowStates(states))
}

func toMygoWindowStates(states map[string]app.WindowState) map[string]mygo.WindowState {
	if states == nil {
		return nil
	}
	out := make(map[string]mygo.WindowState, len(states))
	for k, v := range states {
		out[k] = mygo.WindowState{
			X: v.X, Y: v.Y, Width: v.Width, Height: v.Height,
			Maximized: v.Maximized, FullScreen: v.FullScreen,
			PixelX: v.PixelX, PixelY: v.PixelY, PixelWidth: v.PixelWidth, PixelHeight: v.PixelHeight,
		}
	}
	return out
}

func fromMygoWindowStates(states map[string]mygo.WindowState) map[string]app.WindowState {
	if states == nil {
		return nil
	}
	out := make(map[string]app.WindowState, len(states))
	for k, v := range states {
		out[k] = app.WindowState{
			X: v.X, Y: v.Y, Width: v.Width, Height: v.Height,
			Maximized: v.Maximized, FullScreen: v.FullScreen,
			PixelX: v.PixelX, PixelY: v.PixelY, PixelWidth: v.PixelWidth, PixelHeight: v.PixelHeight,
		}
	}
	return out
}
