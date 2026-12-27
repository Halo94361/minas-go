package ui

import (
	"context"
	"testing"

	"github.com/egoist/mygo"

	"minas-go/internal/app"
)

type fakeWindowStateService struct {
	loaded map[string]app.WindowState
	saved  map[string]app.WindowState
}

func (f *fakeWindowStateService) LoadWindowStates(ctx context.Context) (map[string]app.WindowState, error) {
	return f.loaded, nil
}

func (f *fakeWindowStateService) SaveWindowStates(ctx context.Context, states map[string]app.WindowState) error {
	f.saved = states
	return nil
}

func TestWindowStateStoreAdapter(t *testing.T) {
	fake := &fakeWindowStateService{
		loaded: map[string]app.WindowState{
			"main": {X: 10, Y: 20, Width: 1200, Height: 800, Maximized: true, PixelX: 15, PixelY: 30, PixelWidth: 1800, PixelHeight: 1200},
		},
	}
	store := windowStateStore{service: fake}
	states, err := store.LoadWindowStates()
	if err != nil {
		t.Fatal(err)
	}
	got := states["main"]
	if got.Width != 1200 || !got.Maximized || got.PixelWidth != 1800 {
		t.Fatalf("loaded mygo state = %+v", got)
	}

	in := map[string]mygo.WindowState{
		"main": {X: 50, Y: 60, Width: 1400, Height: 950, FullScreen: false, PixelX: 75, PixelY: 90, PixelWidth: 2100, PixelHeight: 1425},
	}
	if err := store.SaveWindowStates(in); err != nil {
		t.Fatal(err)
	}
	saved := fake.saved["main"]
	if saved.Width != 1400 || saved.PixelHeight != 1425 || saved.X != 50 {
		t.Fatalf("saved app state = %+v", saved)
	}
}
