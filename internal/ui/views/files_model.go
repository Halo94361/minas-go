package views

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/theme"
)

type fileRootsState struct {
	Ready   bool
	ErrText string
	Roots   []app.FileRoot
}

type fileListMeta struct {
	Ready    bool
	Loading  bool
	HasMore  bool
	Token    string
	Total    uint64
	ErrText  string
	Trash    bool
	LoadedAt time.Time
}

type fileDetailState struct {
	Target  string
	Loading bool
	Entry   app.FileEntry
	Detail  app.FileDetail
	ErrText string
}

type filePreviewState struct {
	Target    string
	Loading   bool
	Kind      string
	Text      string
	Truncated bool
	MimeType  string
	Bitmap    *ui.Bitmap
	ErrText   string
}

type fileMoreRequest struct {
	Seq          int64
	Trash        bool
	Path         string
	Token        string
	OrderBy      string
	Desc         bool
	ShowDot      bool
	TrashToken   string
	Source       string
	SearchActive bool
	Keyword      string
	SearchType   string
	ScopeCurrent bool
}

type fileBreadcrumb struct {
	Label string
	Path  string
}

type filesModel struct {
	roots      []app.FileRoot
	rootsState fileRootsState
	path       string
	backStack  []string
	fwdStack   []string

	entries  []app.FileEntry
	trash    []app.TrashItem
	meta     fileListMeta
	trashMet fileListMeta

	detailEntry app.FileEntry
	detailPath  string

	nameAction     string
	nameTarget     string
	nameParent     string
	confirmAction  string
	confirmEntries []app.FileEntry
	confirmTrash   app.TrashRequest
	confirmTitle   string
	confirmBody    string
	confirmLabel   string

	rootsReq   *ui.Signal[int]
	listReq    *ui.Signal[int]
	moreReq    *ui.Signal[fileMoreRequest]
	rootsSig   *ui.Signal[fileRootsState]
	pathSig    *ui.Signal[string]
	canBackSig *ui.Signal[bool]
	canFwdSig  *ui.Signal[bool]
	canUpSig   *ui.Signal[bool]

	trashModeSig         *ui.Signal[bool]
	sourceModeSig        *ui.Signal[string]
	searchInput          *ui.Signal[string]
	searchApplied        *ui.Signal[string]
	searchActiveSig      *ui.Signal[bool]
	searchTypeSig        *ui.Signal[string]
	searchScopeCurSig    *ui.Signal[bool]
	searchHistorySig     *ui.Signal[[]string]
	searchHistoryTick    *ui.Signal[int]
	clearOpenHistoryOpen *ui.Signal[bool]
	entriesSig           *ui.Signal[[]app.FileEntry]
	trashSig             *ui.Signal[[]app.TrashItem]
	metaSig              *ui.Signal[fileListMeta]
	trashMetaSig         *ui.Signal[fileListMeta]

	orderBySig    *ui.Signal[string]
	descSig       *ui.Signal[bool]
	showDotSig    *ui.Signal[bool]
	viewGridSig   *ui.Signal[bool]
	selectMode    *ui.Signal[bool]
	selected      *ui.Set[string]
	reloadTick    *ui.Signal[int]
	trashTick     *ui.Signal[int]
	cursorPathSig *ui.Signal[string]
	revealPathSig *ui.Signal[string]
	gridWidthSig  *ui.Signal[float32]

	detailTargetSig *ui.Signal[string]
	detailSig       *ui.Signal[fileDetailState]
	previewTarget   *ui.Signal[string]
	previewSig      *ui.Signal[filePreviewState]
	previewTextSig  *ui.Signal[string]

	trashConfirmOpen   *ui.Signal[bool]
	deleteConfirmOpen  *ui.Signal[bool]
	restoreConfirmOpen *ui.Signal[bool]
	purgeConfirmOpen   *ui.Signal[bool]
	emptyTrashOpen     *ui.Signal[bool]
	uploadOpen         *ui.Signal[bool]
	uploadPaths        []string
	nameOpen           *ui.Signal[bool]
	nameTitleS         *ui.Signal[string]
	nameHintS          *ui.Signal[string]
	nameInput          *ui.Signal[string]

	dirPickOpen    *ui.Signal[bool]
	dirPickMode    string
	dirPickTargets []app.FileEntry
	dirPickTrash   app.TrashRequest
	dirPickParent  *ui.Signal[string]
	dirPickEntries *ui.Signal[[]app.FileEntry]
	dirPickMeta    *ui.Signal[fileListMeta]
	dirPickTick    *ui.Signal[int]

	downloadPicking *ui.Signal[bool]
	dropHoverSig    *ui.Signal[bool]
	nextMoreSeq     int64
}

func newFilesModel() *filesModel {
	stateEqual := func(a, b fileDetailState) bool {
		return a.Target == b.Target && a.Loading == b.Loading && a.ErrText == b.ErrText && a.Entry.Path == b.Entry.Path && a.Detail.Path == b.Detail.Path && a.Detail.ModifiedMillis == b.Detail.ModifiedMillis
	}
	previewEqual := func(a, b filePreviewState) bool {
		return a.Target == b.Target && a.Loading == b.Loading && a.Kind == b.Kind && a.Text == b.Text && a.Truncated == b.Truncated && a.Bitmap == b.Bitmap && a.ErrText == b.ErrText
	}
	m := &filesModel{
		rootsReq: ui.NewSignal(1),
		listReq:  ui.NewSignal(0),
		moreReq:  ui.NewSignalFunc(fileMoreRequest{}, func(a, b fileMoreRequest) bool { return a.Seq == b.Seq }),
		rootsSig: ui.NewSignalFunc(fileRootsState{}, func(a, b fileRootsState) bool {
			return a.Ready == b.Ready && a.ErrText == b.ErrText && slices.Equal(a.Roots, b.Roots)
		}),
		pathSig:              ui.NewSignal(""),
		canBackSig:           ui.NewSignal(false),
		canFwdSig:            ui.NewSignal(false),
		canUpSig:             ui.NewSignal(false),
		trashModeSig:         ui.NewSignal(false),
		sourceModeSig:        ui.NewSignal("files"),
		searchInput:          ui.NewSignal(""),
		searchApplied:        ui.NewSignal(""),
		searchActiveSig:      ui.NewSignal(false),
		searchTypeSig:        ui.NewSignal(app.FileSearchTypeAll),
		searchScopeCurSig:    ui.NewSignal(false),
		searchHistorySig:     ui.NewSignalFunc[[]string]([]string{}, slices.Equal[[]string]),
		searchHistoryTick:    ui.NewSignal(1),
		clearOpenHistoryOpen: ui.NewSignal(false),
		entriesSig:           ui.NewSignalFunc[[]app.FileEntry](nil, slices.Equal[[]app.FileEntry]),
		trashSig:             ui.NewSignalFunc[[]app.TrashItem](nil, slices.Equal[[]app.TrashItem]),
		metaSig:              ui.NewSignal(fileListMeta{}),
		trashMetaSig:         ui.NewSignal(fileListMeta{}),
		orderBySig:           ui.NewSignal("name"),
		descSig:              ui.NewSignal(false),
		showDotSig:           ui.NewSignal(false),
		viewGridSig:          ui.NewSignal(false),
		selectMode:           ui.NewSignal(false),
		selected:             ui.NewSet[string](),
		reloadTick:           ui.NewSignal(0),
		trashTick:            ui.NewSignal(0),
		cursorPathSig:        ui.NewSignal(""),
		revealPathSig:        ui.NewSignal(""),
		gridWidthSig:         ui.NewSignal(theme.FileGridCardMinWidth * 4),
		detailTargetSig:      ui.NewSignal(""),
		detailSig:            ui.NewSignalFunc(fileDetailState{}, stateEqual),
		previewTarget:        ui.NewSignal(""),
		previewSig:           ui.NewSignalFunc(filePreviewState{}, previewEqual),
		previewTextSig:       ui.NewSignal(""),
		trashConfirmOpen:     ui.NewSignal(false),
		deleteConfirmOpen:    ui.NewSignal(false),
		restoreConfirmOpen:   ui.NewSignal(false),
		purgeConfirmOpen:     ui.NewSignal(false),
		emptyTrashOpen:       ui.NewSignal(false),
		uploadOpen:           ui.NewSignal(false),
		nameOpen:             ui.NewSignal(false),
		nameTitleS:           ui.NewSignal(""),
		nameHintS:            ui.NewSignal(""),
		nameInput:            ui.NewSignal(""),
		dirPickOpen:          ui.NewSignal(false),
		dirPickParent:        ui.NewSignal(""),
		dirPickEntries:       ui.NewSignalFunc[[]app.FileEntry](nil, slices.Equal[[]app.FileEntry]),
		dirPickMeta:          ui.NewSignal(fileListMeta{}),
		dirPickTick:          ui.NewSignal(0),
		downloadPicking:      ui.NewSignal(false),
		dropHoverSig:         ui.NewSignal(false),
	}
	return m
}

func (m *filesModel) rootForPath(target string) (app.FileRoot, bool) {
	cleaned := path.Clean(target)
	for _, root := range m.roots {
		if cleaned == root.Path || strings.HasPrefix(cleaned, root.Path+"/") {
			return root, true
		}
	}
	return app.FileRoot{}, false
}

func (m *filesModel) breadcrumbs() []fileBreadcrumb {
	current := strings.TrimSpace(m.path)
	if current == "" {
		return nil
	}
	root, ok := m.rootForPath(current)
	if !ok {
		return []fileBreadcrumb{{Label: current, Path: current}}
	}
	out := []fileBreadcrumb{{Label: root.Name, Path: root.Path}}
	rel := strings.TrimPrefix(strings.TrimPrefix(current, root.Path), "/")
	if rel == "" {
		return out
	}
	acc := root.Path
	for _, part := range strings.Split(rel, "/") {
		if part == "" {
			continue
		}
		acc = acc + "/" + part
		out = append(out, fileBreadcrumb{Label: part, Path: acc})
	}
	return out
}

func (m *filesModel) updateNavState() {
	m.canBackSig.Set(len(m.backStack) > 0)
	m.canFwdSig.Set(len(m.fwdStack) > 0)
	canUp := false
	if m.path != "" && !m.trashModeSig.Peek() {
		if root, ok := m.rootForPath(m.path); ok && path.Clean(m.path) != root.Path {
			canUp = true
		}
	}
	m.canUpSig.Set(canUp)
}

func (m *filesModel) requestRoots() {
	m.rootsReq.Update(func(n int) int { return n + 1 })
}

func (m *filesModel) requestReload() {
	m.updateNavState()
	m.reloadTick.Update(func(n int) int { return n + 1 })
}

func (m *filesModel) beginLoad() {
	m.entries = nil
	m.entriesSig.Set(nil)
	m.meta = fileListMeta{Loading: true}
	m.metaSig.Set(m.meta)
}

func (m *filesModel) beginTrashLoad() {
	m.trash = nil
	m.trashSig.Set(nil)
	m.trashMet = fileListMeta{Loading: true, Trash: true}
	m.trashMetaSig.Set(m.trashMet)
}

func (m *filesModel) openPath(target string) {
	cleaned := path.Clean(strings.TrimSpace(target))
	if cleaned == "" || cleaned == "." {
		return
	}
	if m.path != "" && m.path != cleaned && !m.trashModeSig.Peek() {
		m.backStack = append(m.backStack, m.path)
		m.fwdStack = nil
	}
	m.path = cleaned
	m.pathSig.Set(cleaned)
	m.sourceModeSig.Set("files")
	m.trashModeSig.Set(false)
	m.searchActiveSig.Set(false)
	m.searchApplied.Set("")
	m.setSelectMode(false)
	m.clearDetail()
	m.beginLoad()
	m.requestReload()
}

func (m *filesModel) goBack() {
	if len(m.backStack) == 0 {
		return
	}
	prev := m.backStack[len(m.backStack)-1]
	m.backStack = m.backStack[:len(m.backStack)-1]
	m.fwdStack = append(m.fwdStack, m.path)
	m.path = prev
	m.pathSig.Set(prev)
	if !m.trashModeSig.Peek() {
		m.sourceModeSig.Set("files")
	}
	m.searchActiveSig.Set(false)
	m.searchApplied.Set("")
	m.setSelectMode(false)
	m.clearDetail()
	m.beginLoad()
	m.requestReload()
}

func (m *filesModel) goForward() {
	if len(m.fwdStack) == 0 {
		return
	}
	next := m.fwdStack[len(m.fwdStack)-1]
	m.fwdStack = m.fwdStack[:len(m.fwdStack)-1]
	m.backStack = append(m.backStack, m.path)
	m.path = next
	m.pathSig.Set(next)
	if !m.trashModeSig.Peek() {
		m.sourceModeSig.Set("files")
	}
	m.searchActiveSig.Set(false)
	m.searchApplied.Set("")
	m.setSelectMode(false)
	m.clearDetail()
	m.beginLoad()
	m.requestReload()
}

func (m *filesModel) goUp() {
	if m.path == "" {
		return
	}
	root, ok := m.rootForPath(m.path)
	if !ok || path.Clean(m.path) == root.Path {
		return
	}
	m.openPath(path.Dir(m.path))
}

func (m *filesModel) refresh() {
	if m.trashModeSig.Peek() {
		m.beginTrashLoad()
		m.trashTick.Update(func(n int) int { return n + 1 })
		return
	}
	m.requestReload()
}

func (m *filesModel) toggleTrashMode() {
	if m.trashModeSig.Peek() {
		m.setSourceMode("files")
	} else {
		m.setSourceMode("trash")
	}
}

func (m *filesModel) setOrderBy(orderBy string) {
	current := m.orderBySig.Peek()
	if current == orderBy {
		m.descSig.Set(!m.descSig.Peek())
	} else {
		m.orderBySig.Set(orderBy)
		m.descSig.Set(orderBy == "modified_time")
	}
	m.selected.Clear()
	m.beginLoad()
	m.requestReload()
}

func (m *filesModel) toggleShowDot() {
	m.showDotSig.Set(!m.showDotSig.Peek())
	m.beginLoad()
	m.requestReload()
}

func (m *filesModel) setViewGrid(grid bool) {
	m.viewGridSig.Set(grid)
}

func (m *filesModel) toggleViewGrid() {
	m.viewGridSig.Set(!m.viewGridSig.Peek())
}

func (m *filesModel) setSelectMode(on bool) {
	m.selectMode.Set(on)
	if on {
		m.clearDetail()
	} else {
		m.selected.Clear()
	}
}

func (m *filesModel) detailPanelVisible() bool {
	return !m.trashModeSig.Get() && !m.selectMode.Get() && m.detailSig.Get().Entry.Path != ""
}

func (m *filesModel) toggleSelectMode() {
	if m.selectMode.Peek() {
		clear := m.selected.PeekLen() > 0
		m.setSelectMode(false)
		_ = clear
		return
	}
	m.setSelectMode(true)
}

func (m *filesModel) entryKey(entry app.FileEntry) string {
	return entry.Path
}

func (m *filesModel) trashKey(item app.TrashItem) string {
	return item.TrashID + "|" + item.FullPath + "|" + item.Name
}

func (m *filesModel) selectedEntries() []app.FileEntry {
	keys := m.selected.PeekKeys()
	set := make(map[string]bool, len(keys))
	for _, key := range keys {
		set[key] = true
	}
	out := make([]app.FileEntry, 0, len(keys))
	for _, entry := range m.entries {
		if set[entry.Path] {
			out = append(out, entry)
		}
	}
	return out
}

func (m *filesModel) selectedTrashItems() []app.TrashItem {
	keys := m.selected.PeekKeys()
	set := make(map[string]bool, len(keys))
	for _, key := range keys {
		set[key] = true
	}
	out := make([]app.TrashItem, 0, len(keys))
	for _, item := range m.trash {
		if set[m.trashKey(item)] {
			out = append(out, item)
		}
	}
	return out
}

func (m *filesModel) trashRequestFromSelected() app.TrashRequest {
	items := m.selectedTrashItems()
	grouped := map[string][]string{}
	var order []string
	for _, item := range items {
		if item.TrashID == "" {
			continue
		}
		if _, ok := grouped[item.TrashID]; !ok {
			order = append(order, item.TrashID)
		}
		grouped[item.TrashID] = append(grouped[item.TrashID], item.Name)
	}
	req := app.TrashRequest{}
	for _, id := range order {
		req.Selections = append(req.Selections, app.TrashSelection{TrashID: id, Names: grouped[id]})
	}
	return req
}

func (m *filesModel) setDetail(entry app.FileEntry) {
	m.cursorPathSig.Set(entry.Path)
	// 目标未变化时不能清空 Loading 后只写同值信号：信号相等不会触发 NewAsync 重新拉取，
	// 面板会永远停在“正在加载预览…/正在读取详细信息…”。
	sameDetail := m.detailTargetSig.Peek() == entry.Path
	m.detailEntry = entry
	m.detailPath = entry.Path
	if !sameDetail {
		m.detailSig.Update(func(current fileDetailState) fileDetailState {
			return fileDetailState{Target: entry.Path, Loading: true, Entry: entry}
		})
		m.detailTargetSig.Set(entry.Path)
	}
	if entry.IsDir {
		m.previewTarget.Set("")
		m.previewTextSig.Set("")
		m.previewSig.Update(func(current filePreviewState) filePreviewState {
			return filePreviewState{Target: entry.Path, Kind: "folder"}
		})
		return
	}
	if !sameDetail || m.previewTarget.Peek() != entry.Path || m.previewSig.Peek().Target != entry.Path {
		m.previewTextSig.Set("")
		m.previewSig.Update(func(current filePreviewState) filePreviewState {
			return filePreviewState{Target: entry.Path, Loading: true}
		})
		m.previewTarget.Set(entry.Path)
	}
}

func (m *filesModel) clearDetail() {
	m.cursorPathSig.Set("")
	m.detailEntry = app.FileEntry{}
	m.detailPath = ""
	m.detailTargetSig.Set("")
	m.previewTarget.Set("")
	m.previewTextSig.Set("")
	m.detailSig.Update(func(current fileDetailState) fileDetailState { return fileDetailState{} })
	m.previewSig.Update(func(current filePreviewState) filePreviewState { return filePreviewState{} })
}

func (m *filesModel) startLoadMore() {
	if m.meta.Loading || !m.meta.HasMore {
		return
	}
	m.nextMoreSeq++
	m.meta.Loading = true
	m.metaSig.Set(m.meta)
	req := fileMoreRequest{
		Seq:          m.nextMoreSeq,
		Path:         m.path,
		Token:        m.meta.Token,
		OrderBy:      m.orderBySig.Peek(),
		Desc:         m.descSig.Peek(),
		ShowDot:      m.showDotSig.Peek(),
		Trash:        false,
		TrashToken:   "",
		Source:       m.sourceModeSig.Peek(),
		SearchActive: m.searchActiveSig.Peek(),
		Keyword:      m.searchApplied.Peek(),
		SearchType:   m.searchTypeSig.Peek(),
		ScopeCurrent: m.searchScopeCurSig.Peek(),
	}
	m.moreReq.Set(req)
}

func (m *filesModel) startLoadMoreTrash() {
	if m.trashMet.Loading || !m.trashMet.HasMore {
		return
	}
	m.nextMoreSeq++
	m.trashMet.Loading = true
	m.trashMetaSig.Set(m.trashMet)
	req := fileMoreRequest{Seq: m.nextMoreSeq, Trash: true, TrashToken: m.trashMet.Token}
	m.moreReq.Set(req)
}

func (m *filesModel) entriesSummary() string {
	if m.trashModeSig.Get() {
		return fmt.Sprintf("回收站 · %d 项", len(m.trashSig.Get()))
	}
	switch m.sourceModeSig.Get() {
	case "favorite":
		return fmt.Sprintf("收藏 · %d 项", len(m.entriesSig.Get()))
	case "recent":
		return fmt.Sprintf("最近打开 · %d 项", len(m.entriesSig.Get()))
	}
	if m.searchActiveSig.Get() {
		return fmt.Sprintf("搜索到 %d 个项目", len(m.entriesSig.Get()))
	}
	total := m.metaSig.Get().Total
	if total > 0 {
		return fmt.Sprintf("共 %d 个项目", total)
	}
	return fmt.Sprintf("共 %d 个项目", len(m.entriesSig.Get()))
}
