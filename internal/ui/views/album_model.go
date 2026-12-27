package views

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/theme"
)

const (
	albumBatchDays     = 6
	albumRetryCooldown = 3 * time.Second
	albumPumpInterval  = 150 * time.Millisecond
)

const (
	GranularityDay   = "day"
	GranularityWeek  = "week"
	GranularityMonth = "month"
	GranularityYear  = "year"
)

type albumRowKind int

const (
	albumRowHeader albumRowKind = iota
	albumRowChunk
)

// albumRow 是相册虚拟列表中的一行，全部字段可比较以便列表复用未变化行。
type albumRow struct {
	Key       string
	Kind      albumRowKind
	Date      string // 当前行所属分组的带前缀缓存键（section.Key）
	DayIdx    int    // 当前行在 m.sections 中的下标
	ChunkIdx  int
	Version   int
	RowHeight float32
	Waterfall bool
	Title     string
	Subtitle  string
}

const (
	ViewModeGrid      = "grid"
	ViewModeWaterfall = "waterfall"
)

type waterfallRowSpec struct {
	Widths []float32
	Height float32
}

// computeWaterfallRows 按原始宽高比把照片排成等比高度行（Justified 瀑布流）。
// 满行缩放到容器宽度使各行严丝合缝，末行不强行拉伸，所有卡片保持各自宽高比不被裁剪。
func computeWaterfallRows(photos []app.PhotoItem, ratios map[string]float32, availW float32) []waterfallRowSpec {
	gap := theme.AlbumGridGap
	baseH := theme.WaterfallTargetRowHeight
	availW = max(availW, baseH)
	rawWidth := func(p app.PhotoItem) float32 {
		r := ratios[p.Path]
		if r <= 0 {
			r = theme.WaterfallDefaultRatio
		}
		r = min(max(r, theme.WaterfallMinRatio), theme.WaterfallMaxRatio)
		return r * baseH
	}
	makeSpec := func(cur []float32, sumW float32, fillWidth bool) waterfallRowSpec {
		n := len(cur)
		if n == 0 {
			return waterfallRowSpec{}
		}
		gaps := gap * float32(n-1)
		scale := float32(1)
		if fillWidth && sumW > 0 {
			target := max(availW-gaps, baseH*float32(n)*0.5)
			scale = target / sumW
		} else if sumW+gaps > availW && sumW > 0 {
			scale = max(availW-gaps, 1) / sumW
		}
		widths := make([]float32, n)
		for i, w := range cur {
			widths[i] = max(w*scale, 1)
		}
		return waterfallRowSpec{Widths: widths, Height: max(baseH*scale, 1)}
	}

	out := make([]waterfallRowSpec, 0, len(photos)/3+1)
	cur := make([]float32, 0)
	sumW := float32(0)
	for _, p := range photos {
		w := rawWidth(p)
		projected := sumW + w + gap*float32(len(cur))
		if len(cur) > 0 && projected+gap > availW && sumW >= availW*0.5 {
			out = append(out, makeSpec(cur, sumW, true))
			cur = make([]float32, 0, 8)
			sumW = 0
		}
		cur = append(cur, w)
		sumW += w
	}
	if len(cur) > 0 {
		gaps := gap * float32(len(cur)-1)
		fill := sumW+gaps >= availW*0.88
		out = append(out, makeSpec(cur, sumW, fill))
	}
	return out
}

// spanTask 是批次队列中一个待加载分组的拉取参数。
type spanTask struct {
	Key     string
	EndDayT int64
	Count   int
}

type dayBatchRequest struct {
	Seq    int
	Gen    uint64
	Filter app.AlbumFilter
	Items  []spanTask
}

type dayBatchResult struct {
	Seq    int
	Gen    uint64
	Photos map[string][]app.PhotoItem
	Failed []string
}

// timelineSection 是时间线按粒度聚合后的分组。
type timelineSection struct {
	Key       string
	SpanEndT  int64
	Count     int
	Title     string
	Subtitle  string
	PickLabel string
}

func albumGridMetrics(width float32) (cols int, cellSide float32) {
	gap := theme.AlbumGridGap
	inner := max(width-2*gap, theme.AlbumMinCellSide)
	cols = max(1, int((inner+gap)/(theme.AlbumMinCellSide+gap)))
	cellSide = max(theme.AlbumMinCellSide, (inner-float32(cols-1)*gap)/float32(cols))
	return cols, cellSide
}

func qualityForCellSide(side float32) string {
	if side > 180 {
		return app.ThumbQualityMedium
	}
	return app.ThumbQualitySmall
}

func shortArea(area string) string {
	area = strings.TrimSpace(area)
	if area == "" {
		return ""
	}
	parts := strings.Split(area, "/")
	clean := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			clean = append(clean, p)
		}
	}
	if len(clean) == 0 {
		return ""
	}
	if len(clean) > 2 {
		clean = clean[len(clean)-2:]
	}
	return strings.Join(clean, "/")
}

func formatTimelineDayTitle(date string, now time.Time) string {
	t, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil {
		return date
	}
	base := fmt.Sprintf("%d年%d月%d日", t.Year(), int(t.Month()), t.Day())
	nowLocal := now.In(time.Local)
	ny, nm, nd := nowLocal.Date()
	if t.Year() == ny && t.Month() == nm && t.Day() == nd {
		return base + "（今天）"
	}
	y := nowLocal.AddDate(0, 0, -1)
	if t.Year() == y.Year() && t.Month() == y.Month() && t.Day() == y.Day() {
		return base + "（昨天）"
	}
	return base
}

func formatTimelineDaySubtitle(area string, count int, filterType string) string {
	countText := countUnitText(count, filterType)
	short := shortArea(area)
	if short == "" {
		return countText
	}
	return short + " · " + countText
}

func countUnitText(count int, filterType string) string {
	switch filterType {
	case app.MediaFilterPhoto:
		return fmt.Sprintf("%d 张", count)
	case app.MediaFilterVideo:
		return fmt.Sprintf("%d 个视频", count)
	default:
		return fmt.Sprintf("%d 项", count)
	}
}

func mondayOfWeek(t time.Time) time.Time {
	weekday := (int(t.Weekday()) + 6) % 7 // 周一为 0，周日为 6
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	return d.AddDate(0, 0, -weekday)
}

// buildSections 把按日时间线聚合为日、周（ISO 周一至周日）、月或年分组。
// 输入 days 按时间降序排列，输出分组同样保持从新到旧的顺序。
func buildSections(days []app.TimelineDay, granularity, filterType string, now time.Time) []timelineSection {
	if granularity == GranularityDay {
		out := make([]timelineSection, 0, len(days))
		for _, d := range days {
			if d.Count <= 0 || strings.TrimSpace(d.Date) == "" {
				continue
			}
			out = append(out, timelineSection{
				Key:       "d:" + d.Date,
				SpanEndT:  d.T,
				Count:     d.Count,
				Title:     formatTimelineDayTitle(d.Date, now),
				Subtitle:  formatTimelineDaySubtitle(d.Area, d.Count, filterType),
				PickLabel: "选择本日",
			})
		}
		return out
	}

	keyOf := func(d time.Time) (string, string) {
		switch granularity {
		case GranularityWeek:
			return "w:" + mondayOfWeek(d).Format("2006-01-02"), "选择本周"
		case GranularityYear:
			return fmt.Sprintf("y:%d", d.Year()), "选择本年"
		default:
			return fmt.Sprintf("m:%04d-%02d", d.Year(), int(d.Month())), "选择本月"
		}
	}

	indexByKey := make(map[string]int)
	groups := make([]timelineSection, 0)
	for _, day := range days {
		if day.Count <= 0 {
			continue
		}
		t, err := time.ParseInLocation("2006-01-02", day.Date, time.Local)
		if err != nil {
			continue
		}
		key, pickLabel := keyOf(t)
		idx, exists := indexByKey[key]
		if !exists {
			idx = len(groups)
			indexByKey[key] = idx
			title := ""
			switch granularity {
			case GranularityWeek:
				monday := mondayOfWeek(t)
				sunday := monday.AddDate(0, 0, 6)
				if monday.Year() == sunday.Year() {
					title = fmt.Sprintf("%d年%d月%d日 – %d月%d日", monday.Year(), int(monday.Month()), monday.Day(), int(sunday.Month()), sunday.Day())
				} else {
					title = fmt.Sprintf("%d年%d月%d日 – %d年%d月%d日", monday.Year(), int(monday.Month()), monday.Day(), sunday.Year(), int(sunday.Month()), sunday.Day())
				}
			case GranularityYear:
				title = fmt.Sprintf("%d年", t.Year())
			default:
				title = fmt.Sprintf("%d年%d月", t.Year(), int(t.Month()))
			}
			groups = append(groups, timelineSection{
				Key:       key,
				SpanEndT:  day.T,
				Title:     title,
				PickLabel: pickLabel,
			})
		}
		g := &groups[idx]
		g.Count += day.Count
		if day.T > g.SpanEndT {
			g.SpanEndT = day.T
		}
	}
	for i := range groups {
		groups[i].Subtitle = countUnitText(groups[i].Count, filterType)
	}
	return groups
}

// albumModel 维护相册页面的数据与队列状态，所有方法在主线程调用。
type albumModel struct {
	albumUUID    string
	albumName    string
	inAlbum      bool
	filterType   string
	hasTimeline  bool
	days         []app.TimelineDay // 原始按日时间线
	sections     []timelineSection // 当前视图使用的分组列表
	photos       map[string][]app.PhotoItem
	dayVersions  map[string]int
	inflightKeys map[string]bool
	retryAfter   map[string]time.Time
	queue        []string
	queueSet     map[string]bool
	batchBusy    bool
	nextBatchSeq int
	lastDoneSeq  int
	gen          uint64
	cols         int
	cellSide     float32
	contentWidth float32
	rows         []albumRow

	rowsSig           *ui.Signal[[]albumRow]
	albumUUIDSig      *ui.Signal[string]
	albumNameSig      *ui.Signal[string]
	inAlbumSig        *ui.Signal[bool]
	emptyGroupOpenSig *ui.Signal[bool]
	cellSideSig       *ui.Signal[float32]
	viewModeSig       *ui.Signal[string]
	groupBySig        *ui.Signal[string]
	filterTypeSig     *ui.Signal[string]
	reloadTick        *ui.Signal[int]
	summarySig        *ui.Signal[string]
	readySig          *ui.Signal[bool]
	errTextSig        *ui.Signal[string]
	selectModeSig     *ui.Signal[bool]
	selected          *ui.Set[string]
	expandedGroups    *ui.Set[string]
	ratios            map[string]float32
	waterfallSpecs    map[string][]waterfallRowSpec
	list              *ui.ListElement[albumRow, string]
}

func newAlbumModel() *albumModel {
	cols, side := albumGridMetrics(theme.WindowWidth)
	return &albumModel{
		photos:            make(map[string][]app.PhotoItem),
		dayVersions:       make(map[string]int),
		inflightKeys:      make(map[string]bool),
		retryAfter:        make(map[string]time.Time),
		queueSet:          make(map[string]bool),
		cols:              cols,
		cellSide:          side,
		contentWidth:      theme.WindowWidth - 2*theme.AlbumGridGap,
		rowsSig:           ui.NewSignalFunc[[]albumRow](nil, func(a, b []albumRow) bool { return slices.Equal(a, b) }),
		albumUUID:         "1",
		albumName:         "全部照片",
		albumUUIDSig:      ui.NewSignal("1"),
		albumNameSig:      ui.NewSignal("全部照片"),
		inAlbumSig:        ui.NewSignal(false),
		emptyGroupOpenSig: ui.NewSignal(false),
		cellSideSig:       ui.NewSignal(side),
		viewModeSig:       ui.NewSignal(ViewModeGrid),
		groupBySig:        ui.NewSignal(GranularityMonth),
		filterTypeSig:     ui.NewSignal(""),
		reloadTick:        ui.NewSignal(0),
		summarySig:        ui.NewSignal("正在准备相册数据"),
		readySig:          ui.NewSignal(false),
		errTextSig:        ui.NewSignal(""),
		selectModeSig:     ui.NewSignal(false),
		selected:          ui.NewSet[string](),
		expandedGroups:    ui.NewSet[string](),
		ratios:            make(map[string]float32),
		waterfallSpecs:    make(map[string][]waterfallRowSpec),
	}
}

func (m *albumModel) filter() app.AlbumFilter {
	uuid := strings.TrimSpace(m.albumUUID)
	if uuid == "" {
		uuid = "1"
	}
	return app.AlbumFilter{UUID: uuid, Type: m.filterType}
}

func (m *albumModel) enterAlbum(uuid, name string) {
	uuid = strings.TrimSpace(uuid)
	if uuid == "" {
		uuid = "1"
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "全部照片"
	}
	changed := m.albumUUID != uuid
	m.albumUUID = uuid
	m.albumUUIDSig.Set(uuid)
	m.albumName = name
	m.albumNameSig.Set(name)
	m.setSelectMode(false)
	m.inAlbum = true
	m.inAlbumSig.Set(true)
	if changed || !m.hasTimeline {
		m.resetContent()
	}
}

func (m *albumModel) showAlbumPicker() {
	m.setSelectMode(false)
	m.inAlbum = false
	m.inAlbumSig.Set(false)
}

// jumpToDate 按当前分组粒度定位日期所在分组；方格模式下若当天无内容则回退到最近的上一个有内容日期。
func (m *albumModel) jumpToDate(target time.Time) bool {
	if m.list == nil || len(m.sections) == 0 {
		return false
	}
	local := target.In(time.Local)
	dayText := local.Format("2006-01-02")
	var key string
	switch m.activeGranularity() {
	case GranularityWeek:
		key = "w:" + mondayOfWeek(local).Format("2006-01-02")
	case GranularityMonth:
		key = "m:" + local.Format("2006-01")
	case GranularityYear:
		key = "y:" + local.Format("2006")
	default:
		key = "d:" + dayText
	}
	if idx := m.rowIndexOfGroupKey(key); idx >= 0 {
		m.list.ScrollTo(idx, style.Start)
		return true
	}
	if m.activeGranularity() == GranularityDay {
		for _, sec := range m.sections {
			secDay := strings.TrimPrefix(sec.Key, "d:")
			if secDay != "" && secDay <= dayText {
				if idx := m.rowIndexOfGroupKey(sec.Key); idx >= 0 {
					m.list.ScrollTo(idx, style.Start)
					return true
				}
			}
		}
		if idx := m.rowIndexOfGroupKey(m.sections[len(m.sections)-1].Key); idx >= 0 {
			m.list.ScrollTo(idx, style.Start)
			return true
		}
	}
	return false
}

func (m *albumModel) activeGranularity() string {
	if m.viewModeSig.Peek() == ViewModeWaterfall {
		return m.groupBySig.Peek()
	}
	return GranularityDay
}

func (m *albumModel) refreshSections() {
	m.sections = buildSections(m.days, m.activeGranularity(), m.filterType, time.Now())
}

func (m *albumModel) applyFilter(filterType string) bool {
	if m.filterType == filterType && m.hasTimeline {
		return false
	}
	m.filterType = filterType
	m.filterTypeSig.Set(filterType)
	m.resetContent()
	return true
}

func (m *albumModel) resetContent() {
	m.gen++
	m.hasTimeline = false
	m.days = nil
	m.sections = nil
	clear(m.photos)
	clear(m.dayVersions)
	clear(m.inflightKeys)
	clear(m.retryAfter)
	clear(m.ratios)
	m.queue = nil
	clear(m.queueSet)
	m.batchBusy = false
	m.rows = nil
	m.rowsSig.Set(nil)
	m.readySig.Set(false)
	m.errTextSig.Set("")
}

func (m *albumModel) setDays(days []app.TimelineDay) {
	m.days = append([]app.TimelineDay{}, days...)
	m.hasTimeline = true
	m.refreshSections()
	m.updateSummary()
	m.errTextSig.Set("")
	m.readySig.Set(true)
	m.rebuildRows()
}

func (m *albumModel) updateSummary() {
	total := 0
	for _, d := range m.days {
		total += d.Count
	}
	unit := "个文件"
	if m.filterType == app.MediaFilterPhoto {
		unit = "张照片"
	} else if m.filterType == app.MediaFilterVideo {
		unit = "个视频"
	}
	m.summarySig.Set(fmt.Sprintf("共 %d 天 · %d %s", len(m.days), total, unit))
}

// removePhotos 在本地已加载数据中移除已删除的照片并重建行列表。
// 列表组件保持挂载，MyGo 列表按行键锚定顶部可见行，避免滚动位置回到顶部。
func (m *albumModel) removePhotos(paths []string) {
	if len(paths) == 0 {
		return
	}
	gone := make(map[string]bool, len(paths))
	for _, p := range paths {
		gone[p] = true
		m.selected.Delete(p)
	}
	dayRemoved := make(map[string]int)
	for key, list := range m.photos {
		kept := make([]app.PhotoItem, 0, len(list))
		for _, p := range list {
			if gone[p.Path] {
				if t := p.ShotTime(); !t.IsZero() {
					dayRemoved[t.Format("2006-01-02")]++
				}
				continue
			}
			kept = append(kept, p)
		}
		if len(kept) != len(list) {
			m.photos[key] = kept
			m.dayVersions[key]++
		}
	}
	if m.hasTimeline {
		if len(dayRemoved) > 0 {
			keptDays := make([]app.TimelineDay, 0, len(m.days))
			for _, d := range m.days {
				d.Count -= dayRemoved[d.Date]
				if d.Count > 0 {
					keptDays = append(keptDays, d)
				}
			}
			m.days = keptDays
		}
		m.refreshSections()
		m.updateSummary()
	}
	m.rebuildRows()
}

func (m *albumModel) setGroupBy(g string) {
	switch g {
	case GranularityWeek, GranularityMonth, GranularityYear, GranularityDay:
	default:
		return
	}
	if m.groupBySig.Peek() == g {
		return
	}
	m.groupBySig.Set(g)
	m.queue = nil
	clear(m.queueSet)
	m.refreshSections()
	m.rebuildRows()
}

func (m *albumModel) setViewMode(mode string) {
	if mode != ViewModeGrid && mode != ViewModeWaterfall {
		return
	}
	if m.viewModeSig.Peek() == mode {
		return
	}
	m.viewModeSig.Set(mode)
	m.queue = nil
	clear(m.queueSet)
	m.refreshSections()
	m.rebuildRows()
}

func (m *albumModel) setCellWidth(width float32) {
	cols, side := albumGridMetrics(width)
	needRebuild := cols != m.cols || m.viewModeSig.Peek() == ViewModeWaterfall
	m.cellSide = side
	m.contentWidth = max(width-2*theme.AlbumGridGap, theme.AlbumMinCellSide)
	m.cellSideSig.Set(side)
	if needRebuild {
		m.cols = cols
		m.rebuildRows()
	}
}

func (m *albumModel) rebuildRows() {
	rows := make([]albumRow, 0, len(m.sections)*3)
	m.waterfallSpecs = make(map[string][]waterfallRowSpec, len(m.sections))
	isWaterfall := m.viewModeSig.Peek() == ViewModeWaterfall

	for secIdx, sec := range m.sections {
		if sec.Count <= 0 {
			continue
		}
		prefix := "h:"
		if isWaterfall {
			prefix = "wh:"
		}
		rows = append(rows, albumRow{
			Key:       prefix + sec.Key,
			Kind:      albumRowHeader,
			Date:      sec.Key,
			DayIdx:    secIdx,
			Version:   m.dayVersions[sec.Key],
			Title:     sec.Title,
			Subtitle:  sec.Subtitle,
			Waterfall: isWaterfall,
		})

		if !isWaterfall {
			count := sec.Count
			if photos, loaded := m.photos[sec.Key]; loaded {
				count = len(photos)
			}
			chunks := (count + m.cols - 1) / m.cols
			for c := 0; c < chunks; c++ {
				rows = append(rows, albumRow{
					Key:       fmt.Sprintf("c:%s:%d", sec.Key, c),
					Kind:      albumRowChunk,
					Date:      sec.Key,
					DayIdx:    secIdx,
					ChunkIdx:  c,
					Version:   m.dayVersions[sec.Key],
					RowHeight: m.cellSide,
					Waterfall: false,
				})
			}
			continue
		}

		photos, loaded := m.photos[sec.Key]
		if !loaded {
			count := min(sec.Count, 120)
			photos = make([]app.PhotoItem, count)
		}
		specs := computeWaterfallRows(photos, m.ratios, m.contentWidth)
		m.waterfallSpecs[sec.Key] = specs
		for c, spec := range specs {
			rows = append(rows, albumRow{
				Key:       fmt.Sprintf("wc:%s:%d", sec.Key, c),
				Kind:      albumRowChunk,
				Date:      sec.Key,
				DayIdx:    secIdx,
				ChunkIdx:  c,
				Version:   m.dayVersions[sec.Key],
				RowHeight: spec.Height,
				Waterfall: true,
			})
		}
	}
	m.rows = rows
	m.rowsSig.Set(m.rows)
}

func (m *albumModel) waterfallSpec(key string, chunkIdx int) waterfallRowSpec {
	specs := m.waterfallSpecs[key]
	if chunkIdx < 0 || chunkIdx >= len(specs) {
		return waterfallRowSpec{}
	}
	return specs[chunkIdx]
}

func (m *albumModel) updatePhotoRatio(photo app.PhotoItem, groupKey string, ratio float32) {
	if ratio <= 0 || m.viewModeSig.Peek() != ViewModeWaterfall || photo.Path == "" {
		return
	}
	old, exists := m.ratios[photo.Path]
	if exists && mathAbs(ratio-old) < 0.02 {
		return
	}
	m.ratios[photo.Path] = ratio
	m.dayVersions[groupKey]++
	m.rebuildRows()
}

func mathAbs(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// absorbSectionPhotos 合并已拉取的分组照片列表并刷新一次行列表。
func (m *albumModel) absorbSectionPhotos(photosByKey map[string][]app.PhotoItem) {
	if len(photosByKey) == 0 {
		return
	}
	changed := false
	for key, photos := range photosByKey {
		if _, loaded := m.photos[key]; !loaded {
			m.photos[key] = photos
			m.dayVersions[key]++
			changed = true
		}
	}
	if changed {
		m.rebuildRows()
	}
}

func (m *albumModel) chunkPhotos(row albumRow) ([]app.PhotoItem, int) {
	photos, loaded := m.photos[row.Date]
	if row.Waterfall {
		spec := m.waterfallSpec(row.Date, row.ChunkIdx)
		specs := m.waterfallSpecs[row.Date]
		start := 0
		for i := 0; i < row.ChunkIdx && i < len(specs); i++ {
			start += len(specs[i].Widths)
		}
		if loaded {
			if start >= len(photos) {
				return nil, 0
			}
			end := min(start+len(spec.Widths), len(photos))
			return photos[start:end], end - start
		}
		count := min(len(spec.Widths), max(m.sectionCountAt(row.DayIdx)-start, 0))
		return nil, max(count, 0)
	}
	start := row.ChunkIdx * m.cols
	if loaded {
		if start >= len(photos) {
			return nil, 0
		}
		end := min(start+m.cols, len(photos))
		return photos[start:end], end - start
	}
	remaining := m.sectionCountAt(row.DayIdx) - start
	return nil, max(0, min(m.cols, remaining))
}

func (m *albumModel) sectionCountAt(idx int) int {
	if idx < 0 || idx >= len(m.sections) {
		return 0
	}
	return m.sections[idx].Count
}

func (m *albumModel) sectionKeyAt(idx int) string {
	if idx < 0 || idx >= len(m.sections) {
		return ""
	}
	return m.sections[idx].Key
}

// enqueueAroundRows 把可见区间与相邻预取分组加入队列，已加载与在途项自动去重。
func (m *albumModel) enqueueAroundRows(firstRow, lastRow int, now time.Time) {
	if len(m.rows) == 0 || len(m.sections) == 0 {
		return
	}
	firstRow = max(0, min(firstRow, len(m.rows)-1))
	lastRow = max(firstRow, min(lastRow, len(m.rows)-1))
	firstSec := m.rows[firstRow].DayIdx
	lastSec := m.rows[min(lastRow, len(m.rows)-1)].DayIdx

	add := func(d int) {
		if d < 0 || d >= len(m.sections) {
			return
		}
		sec := m.sections[d]
		if sec.Count <= 0 {
			return
		}
		if _, loaded := m.photos[sec.Key]; loaded {
			return
		}
		if m.inflightKeys[sec.Key] || m.queueSet[sec.Key] {
			return
		}
		if until, ok := m.retryAfter[sec.Key]; ok && now.Before(until) {
			return
		}
		m.queueSet[sec.Key] = true
		m.queue = append(m.queue, sec.Key)
	}
	for d := firstSec; d <= lastSec; d++ {
		add(d)
	}
	extra := m.prefetchMargin()
	for d := firstSec - extra; d <= firstSec-1; d++ {
		add(d)
	}
	for d := lastSec + 1; d <= lastSec+extra; d++ {
		add(d)
	}
}

func (m *albumModel) batchLimit() int {
	if m.viewModeSig.Peek() == ViewModeGrid {
		return albumBatchDays
	}
	switch m.groupBySig.Peek() {
	case GranularityYear:
		return 1
	case GranularityMonth:
		return 2
	default:
		return 4
	}
}

func (m *albumModel) prefetchMargin() int {
	if m.viewModeSig.Peek() == ViewModeGrid {
		return theme.AlbumPrefetchDays
	}
	switch m.groupBySig.Peek() {
	case GranularityYear:
		return 0
	case GranularityMonth:
		return 1
	default:
		return 2
	}
}

// takeBatch 取出最多 maxGroups 个待加载分组并标记为在途。
func (m *albumModel) takeBatch(maxGroups int) []spanTask {
	if maxGroups <= 0 || m.batchBusy || len(m.queue) == 0 {
		return nil
	}
	items := make([]spanTask, 0, min(maxGroups, len(m.queue)))
	nextQueue := make([]string, 0, len(m.queue))
	for _, key := range m.queue {
		if len(items) < maxGroups {
			idx := m.sectionIndexOfKey(key)
			if idx >= 0 && !m.inflightKeys[key] {
				sec := m.sections[idx]
				items = append(items, spanTask{Key: sec.Key, EndDayT: sec.SpanEndT, Count: sec.Count})
				m.inflightKeys[sec.Key] = true
				delete(m.queueSet, key)
				continue
			}
		}
		nextQueue = append(nextQueue, key)
	}
	m.queue = nextQueue
	if len(items) > 0 {
		m.batchBusy = true
		m.nextBatchSeq++
	}
	return items
}

func (m *albumModel) applyBatchResult(res dayBatchResult, now time.Time) {
	if res.Seq == 0 || res.Gen != m.gen || res.Seq <= m.lastDoneSeq {
		return
	}
	m.lastDoneSeq = res.Seq
	m.batchBusy = false
	changed := false
	for key, photos := range res.Photos {
		delete(m.inflightKeys, key)
		if _, loaded := m.photos[key]; !loaded {
			m.photos[key] = photos
			m.dayVersions[key]++
			changed = true
		}
	}
	for _, key := range res.Failed {
		delete(m.inflightKeys, key)
		m.retryAfter[key] = now.Add(albumRetryCooldown)
	}
	if changed {
		m.rebuildRows()
	}
}

func (m *albumModel) sectionSpanByKey(key string) (app.PhotoSpan, bool) {
	for _, s := range m.sections {
		if s.Key == key {
			return app.PhotoSpan{Key: s.Key, EndDayT: s.SpanEndT, Count: s.Count}, true
		}
	}
	return app.PhotoSpan{}, false
}

func (m *albumModel) sectionIndexOfKey(key string) int {
	for i, s := range m.sections {
		if s.Key == key {
			return i
		}
	}
	return -1
}

func (m *albumModel) rowIndexOfGroupKey(key string) int {
	for i, row := range m.rows {
		if row.Kind == albumRowHeader && row.Date == key {
			return i
		}
	}
	return -1
}

// flatLoadedPhotos 按当前分组的顺序拼接已加载的分组照片，供查看器初始列表使用。
func (m *albumModel) flatLoadedPhotos() []app.PhotoItem {
	out := make([]app.PhotoItem, 0)
	for _, sec := range m.sections {
		if photos, ok := m.photos[sec.Key]; ok {
			out = append(out, photos...)
		}
	}
	return out
}

func (m *albumModel) setSelectMode(on bool) {
	if !on {
		m.selected.Clear()
	}
	m.selectModeSig.Set(on)
}

func (m *albumModel) selectedItemsSnapshot() []app.PhotoItem {
	want := make(map[string]bool)
	for _, k := range m.selected.PeekKeys() {
		want[k] = true
	}
	out := make([]app.PhotoItem, 0, len(want))
	seen := make(map[string]bool)
	for _, sec := range m.sections {
		if photos, ok := m.photos[sec.Key]; ok {
			for _, p := range photos {
				if want[p.Path] && !seen[p.Path] {
					out = append(out, p)
					seen[p.Path] = true
					delete(want, p.Path)
				}
			}
		}
	}
	// 未被当前已加载分组覆盖的路径兜底构造最小摘要
	for pathStr := range want {
		out = append(out, app.PhotoItem{Path: pathStr, Name: path.Base(strings.ReplaceAll(pathStr, "\\", "/"))})
	}
	return out
}

func (m *albumModel) groupAllSelected(groupKey string) bool {
	photos, ok := m.photos[groupKey]
	_ = m.selected.Len()
	if !ok || len(photos) == 0 {
		return false
	}
	for _, p := range photos {
		if !m.selected.PeekHas(p.Path) {
			return false
		}
	}
	return true
}

func (m *albumModel) setGroupSelected(groupKey string, on bool) {
	for _, p := range m.photos[groupKey] {
		m.selected.Set(p.Path, on)
	}
}
