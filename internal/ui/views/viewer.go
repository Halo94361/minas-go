package views

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
	"minas-go/internal/ui/theme"
)

type viewerPhotoKey struct {
	Path    string
	Modify  string
	Size    uint64
	IsVideo bool
}

type viewerActionRequest struct {
	Seq        int
	Photo      app.PhotoItem
	FilterType string
	FilterUUID string
}

type viewerImageResult struct {
	Bitmap  *ui.Bitmap
	ErrText string
}

type viewerDetailResult struct {
	Detail  app.PhotoDetail
	ErrText string
}

type viewerTextResult struct {
	Text    string
	ErrText string
	Queued  bool
}

func clampZoom(v float32) float32 {
	if v < theme.ViewerMinZoom {
		return theme.ViewerMinZoom
	}
	if v > theme.ViewerMaxZoom {
		return theme.ViewerMaxZoom
	}
	return v
}

func viewerFitSize(bw, bh, availW, availH, zoom float32) (float32, float32) {
	if bw <= 0 || bh <= 0 {
		return 0, 0
	}
	availW = max(availW, 1)
	availH = max(availH, 1)
	fit := min(availW/bw, availH/bh)
	scale := fit * zoom
	return bw * scale, bh * scale
}

func formatCameraModel(makeName, modelName string) string {
	makeName = strings.TrimSpace(makeName)
	modelName = strings.TrimSpace(modelName)
	if modelName == "" {
		return makeName
	}
	if makeName == "" {
		return modelName
	}
	if strings.Contains(strings.ToLower(modelName), strings.ToLower(makeName)) {
		return modelName
	}
	return makeName + " " + modelName
}

func (sh *Shell) ensureViewer() {
	if sh.viewerOpen == nil {
		sh.viewerOpen = ui.NewSignal(false)
		sh.viewerIndex = ui.NewSignal(0)
		sh.viewerListVer = ui.NewSignal(0)
	}
}

type viewerExpandRequest struct {
	Seq      int
	Dir      int
	AutoStep bool
	Filter   app.AlbumFilter
	Items    []spanTask
}

func (sh *Shell) rebuildViewerFromGroups() {
	m := sh.viewerModel
	list := make([]app.PhotoItem, 0)
	if m != nil {
		for _, key := range sh.viewerGroupKeys {
			if photos, ok := m.photos[key]; ok {
				list = append(list, photos...)
			}
		}
	}
	sh.viewerPhotos = dedupePhotoList(list)
	sh.viewerListVer.Update(func(v int) int { return v + 1 })
}

func dedupePhotoList(items []app.PhotoItem) []app.PhotoItem {
	seen := make(map[string]bool, len(items))
	out := make([]app.PhotoItem, 0, len(items))
	for _, p := range items {
		if p.Path == "" || seen[p.Path] {
			continue
		}
		seen[p.Path] = true
		out = append(out, p)
	}
	return out
}

func (sh *Shell) openPhotoViewer(m *albumModel, photo app.PhotoItem) {
	if sh.albumService == nil {
		return
	}
	sh.ensureViewer()
	groupIdx := -1
	for i, sec := range m.sections {
		for _, p := range m.photos[sec.Key] {
			if p.Path == photo.Path {
				groupIdx = i
				break
			}
		}
		if groupIdx >= 0 {
			break
		}
	}
	sh.viewerModel = m
	if groupIdx < 0 {
		sh.viewerPhotos = []app.PhotoItem{photo}
		sh.viewerGroupKeys = nil
		sh.viewerListVer.Update(func(v int) int { return v + 1 })
		sh.viewerIndex.Set(0)
		sh.viewerOpen.Set(true)
		return
	}
	startIdx, endIdx := groupIdx, groupIdx
	for startIdx > 0 {
		if _, ok := m.photos[m.sections[startIdx-1].Key]; !ok {
			break
		}
		startIdx--
	}
	for endIdx+1 < len(m.sections) {
		if _, ok := m.photos[m.sections[endIdx+1].Key]; !ok {
			break
		}
		endIdx++
	}
	keys := make([]string, 0, endIdx-startIdx+1)
	for i := startIdx; i <= endIdx; i++ {
		keys = append(keys, m.sections[i].Key)
	}
	sh.viewerGroupKeys = keys
	sh.rebuildViewerFromGroups()
	index := 0
	for i, p := range sh.viewerPhotos {
		if p.Path == photo.Path {
			index = i
			break
		}
	}
	sh.viewerIndex.Set(index)
	sh.viewerOpen.Set(true)
}

func formatExposure(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || f <= 0 {
		return raw
	}
	if f < 1 {
		return fmt.Sprintf("1/%d s", int(float64(1)/f+0.5))
	}
	return raw + " s"
}

func (sh *Shell) viewerPalette() func() theme.ViewerPalette {
	c := ui.Current()
	return func() theme.ViewerPalette {
		return theme.ResolveViewerPalette(c.Theme().Dark)
	}
}

// viewerLayer 在窗口层级渲染照片查看器模态层。
func (sh *Shell) viewerLayer() {
	sh.ensureViewer()
	ui.DialogBase(sh.viewerOpen, func(backdrop, panel ui.Element) {
		pal := sh.viewerPalette()
		backdrop.Style(style.Background(func() style.Color { return pal().Backdrop }))
		panel.Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Transparent), components.ViewerDialogMotionStyle())
		sh.viewerContent(pal)
	})
}
