package app

// 编译期接口实现断言：防止依赖运行时类型断言绑定的服务因漏方法而静默为 nil。
var (
	_ DashboardService   = (*Services)(nil)
	_ AppearanceService  = (*Services)(nil)
	_ WindowStateService = (*Services)(nil)
	_ AccessService      = (*Services)(nil)
	_ AlbumService       = (*Services)(nil)
	_ FileService        = (*Services)(nil)
	_ TransferService    = (*Services)(nil)
	_ SystemService      = (*Services)(nil)
	_ WebHostService     = (*Services)(nil)
	_ UIService          = (*Services)(nil)
)
