package views

import (
	"math"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/ui/theme"
)

// fileGridColumns 按换行 flex 的基准宽度计算每行可容纳的卡片列数。
func fileGridColumns(width float32) int {
	if width <= 0 {
		width = theme.FileGridCardMinWidth
	}
	gap := theme.Space2
	n := int(math.Floor(float64((width + gap) / (theme.FileGridCardMinWidth + gap))))
	if n < 1 {
		return 1
	}
	return n
}

// moveSelectionByKey 用方向键在文件列表或网格中移动选中框，并阻止方向键继续触发滚动视图。
func (m *filesModel) moveSelectionByKey(key ui.Key) {
	if m.trashModeSig.Peek() {
		return
	}
	entries := m.entriesSig.Peek()
	if len(entries) == 0 {
		return
	}
	cols := 1
	if m.viewGridSig.Peek() {
		cols = fileGridColumns(m.gridWidthSig.Peek())
	}
	currentPath := m.cursorPathSig.Peek()
	if currentPath == "" {
		currentPath = m.detailSig.Peek().Entry.Path
	}
	idx := -1
	for i, entry := range entries {
		if entry.Path == currentPath {
			idx = i
			break
		}
	}

	next := idx
	switch key {
	case ui.KeyUp:
		if idx < 0 {
			next = 0
		} else {
			next = idx - cols
		}
	case ui.KeyDown:
		if idx < 0 {
			next = 0
		} else {
			next = idx + cols
		}
	case ui.KeyLeft:
		if idx < 0 {
			next = len(entries) - 1
		} else {
			next = idx - 1
		}
	case ui.KeyRight:
		if idx < 0 {
			next = 0
		} else {
			next = idx + 1
		}
	default:
		return
	}
	if next < 0 {
		next = 0
	}
	if next >= len(entries) {
		next = len(entries) - 1
	}

	entry := entries[next]
	if m.selectMode.Peek() {
		m.cursorPathSig.Set(entry.Path)
		m.selected.Clear()
		m.selected.Set(m.entryKey(entry), true)
	} else {
		m.setDetail(entry)
	}
	if next != idx {
		m.revealPathSig.Set(entry.Path)
	}
	meta := m.metaSig.Peek()
	if next >= len(entries)-1 && meta.HasMore && !meta.Loading {
		m.startLoadMore()
	}
}
