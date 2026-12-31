// Package theme 保存界面统一的 design tokens 与主题定义。
package theme

const AppName = "MINAS"

// 字号 tokens 全部由 FontBase 派生。
const (
	FontBase     float32 = 14
	FontCaption          = FontBase - 2
	FontLabel            = FontBase - 1
	FontBody             = FontBase
	FontSubtitle         = FontBase + 2
	FontTitle            = FontBase + 6
	FontHeading          = FontBase + 8
	FontMetric           = FontBase + 10
)

// 间距 tokens 由 4 DIP 基准派生。
const (
	SpaceUnit float32 = 4
	Space1            = SpaceUnit * 1
	Space2            = SpaceUnit * 2
	Space3            = SpaceUnit * 3
	Space4            = SpaceUnit * 4
	Space5            = SpaceUnit * 5
	Space6            = SpaceUnit * 6
	Space8            = SpaceUnit * 8
)

// 布局语义间距。
const (
	PaddingPage  = Space5
	GapSection   = Space3
	PaddingCard  = Space4
	PaddingPanel = Space3
	GapInline    = Space2
	GapStack     = Space3
	GapFormRow   = Space1
)

// 圆角 tokens。
const (
	RadiusSmall  float32 = 6
	RadiusMedium float32 = 10
	RadiusCard   float32 = 16
	RadiusPanel  float32 = 20
	RadiusPill   float32 = 999
)

// 窗口与布局尺寸。
const (
	WindowWidth               = 1080
	WindowHeight              = 960
	WindowMinWidth            = 720
	WindowMinHeight           = 600
	SidebarWidth      float32 = 248
	NavIconSize       float32 = 20
	WebZoomLabelWidth float32 = 56
)

// 组件尺寸。
const (
	AppIconSize        float32 = 32
	BrandLetterSpacing float32 = 1.5
	ChartHeight        float32 = 180
	ChartLineWidth     float32 = 2
	ChartAreaAlpha     float32 = 0.16
	AxisYLabelWidth    float32 = 32
	AxisXLabelWidth    float32 = 64
	AxisLabelHeight    float32 = 16
	ChartMaxXTicks     int     = 5
	ChartYTickCount    int     = 4
	LegendDotSize      float32 = 8
	DonutSize          float32 = 168
	StorageDonutStroke float32 = 22
	ProgressHeight     float32 = 8
	ControlHeight      float32 = 36
	HealthRingSize     float32 = 112
	HealthRingStroke   float32 = 12
)

// 圆角描边宽度。
const BorderWidthThin float32 = 1

// 毛玻璃与背景光晕参数。
const (
	GlassTintAlpha      float32 = 0.62
	PopoverGlassOpacity float32 = 0.74
	PopoverGlassBlur    float32 = 24
	BadgeTintAlpha      float32 = 0.12
	GlassClarity        float32 = 0
	GlassBlurRadius     float32 = 16
	MaxGlassBlurRadius  float32 = 60
	BackdropBaseBlur    float32 = 10
	BackdropWashAlpha   float32 = 0.5
	BackdropGlowLarge   float32 = 760
	BackdropGlowMedium  float32 = 640
	BackdropGlowOffset  float32 = 180
	BackdropGlowRight   float32 = 140
	BackdropGlowBottom  float32 = 220
)

// 通用状态组件与相册网格 tokens。
const (
	StateContentMaxWidth   float32 = 520
	StickyHeaderMinOpacity float32 = 0.88

	AlbumMinCellSide         float32 = 132
	AlbumTargetCellSide      float32 = 172
	AlbumGridGap             float32 = Space2
	AlbumHeaderHeight        float32 = 40
	AlbumSelectBadgeSize     float32 = 22
	AlbumSelectBorderWidth   float32 = 2
	WaterfallTargetRowHeight float32 = 200
	WaterfallMinRatio        float32 = 0.45
	WaterfallMaxRatio        float32 = 2.6
	WaterfallDefaultRatio    float32 = 1.33
	AlbumRowEstimate         float32 = AlbumTargetCellSide + AlbumGridGap
	AlbumOverscanRows        int     = 6
	AlbumPrefetchDays        int     = 4
	AlbumFetchParallel       int     = 3
	AlbumDecodeMaxSide       int     = 240
	AlbumBitmapCacheCap      int     = 240

	ThumbBadgePaddingV     float32 = 2
	ThumbBadgePaddingH     float32 = 6
	BadgeDotSize           float32 = 6
	SelectCheckStrokeWidth float32 = 2

	FileRowHeight         float32 = 46
	FileIconSize          float32 = 22
	FileHeaderHeight      float32 = 36
	FilePreviewHeight     float32 = 180
	FileGridCardMinWidth  float32 = 184
	FileGridCardMaxWidth  float32 = 256
	FileGridCardHeight    float32 = 168
	FileGridCoverHeight   float32 = 64
	FileDetailLabelWidth  float32 = 64
	FileBreadcrumbMax     int     = 5
	FileToolbarNavBasis   float32 = 360
	FileViewerZoomLabelW  float32 = 56
	FileListPageSize      int     = 200
	FileTrashPageSize     int     = 200
	FileLongPressDuration         = AlbumLongPressDuration

	// 右侧应用区统一采用 12 列页面网格。
	PageGridColumns = 12
	PageGridGap     = Space3

	// 文件页网格区域占比；详情收起时主内容占满 12 列。
	FileMainSpan   = 8
	FileDetailSpan = 4

	// 文件列表固定列宽，表头与所有行共用同一套轨道定义以保证纵向对齐。
	FileColLead  float32 = 32
	FileColSize  float32 = 92
	FileColTime  float32 = 132
	FileColFlags float32 = 80

	TaskLeadWidth     float32 = 48
	TaskIconSize      float32 = 20
	TaskStatusColW    float32 = 84
	TaskActionsColW   float32 = 160
	DeviceStatusColW  float32 = 96
	DeviceActionsColW float32 = 176

	AlbumGroupPreviewCount int     = 12
	AlbumCardWidth         float32 = 208
	AlbumCardCoverHeight   float32 = 120
	AlbumCardDecodeMaxSide int     = 480
	DateJumpIconSize       float32 = 14
	DateJumpPopoverPadding float32 = Space3
	CalendarCellWidth      float32 = 36
	CalendarCellHeight     float32 = 34
	CalendarCellGap        float32 = 4
	CalendarGridWidth      float32 = 276
	CalendarTileWidth      float32 = 63
	CalendarTileHeight     float32 = 40
	CalendarDotSize        float32 = 4
	CalendarNavButtonSize  float32 = 32
	CalendarTileRadius     float32 = 8
)

// 照片查看器 tokens。
const (
	ViewerMinZoom         float32 = 0.25
	ViewerMaxZoom         float32 = 8
	ViewerZoomStep        float32 = 1.25
	ViewerButtonSize      float32 = 44
	ViewerNavButtonSize   float32 = 48
	ViewerTopBarHeight    float32 = 64
	ViewerBottomBarHeight float32 = 72
	ViewerDetailPanelW    float32 = 280
	ViewerOverlayOpacity  float32 = 0.84
	ViewerChipOpacity     float32 = 0.74
	ViewerDecodeMaxSide   int     = 4096
	ViewerExpandBatchDays int     = 6

	VideoControlBarH     float32 = 52
	VideoSeekBarTrackH   float32 = 8
	VideoSeekHitBoxH     float32 = 24
	VideoVolumeSliderW   float32 = 88
	VideoSyncIntervalSec float64 = 0.25
)
