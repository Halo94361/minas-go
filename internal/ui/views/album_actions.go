package views

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/ui"

	"minas-go/internal/app"
	"minas-go/internal/ui/components"
)

type downloadManyRequest struct {
	Seq    int
	Photos []app.PhotoItem
}

type downloadManyAsyncResult struct {
	Seq          int
	Count        int
	Summary      app.BatchDownloadSummary
	QueueSummary string
	ErrText      string
}

type deleteManyAsyncResult struct {
	Seq     int
	Count   int
	Paths   []string
	ErrText string
}

type daySelectReq struct {
	Seq    int
	Span   app.PhotoSpan
	Filter app.AlbumFilter
}

type daySelectAsyncResult struct {
	Seq     int
	Key     string
	Photos  []app.PhotoItem
	ErrText string
}

// albumBatchController 管理相册页的批量下载、删除确认与多选右键菜单。
type albumBatchController struct {
	svc      app.AlbumService
	transfer app.TransferService
	m        *albumModel
	onOpen   func(app.PhotoItem)

	deleteOpen    *ui.Signal[bool]
	deleteTargets []app.PhotoItem
	deleting      *ui.Signal[bool]
	downloading   *ui.Signal[bool]

	downloadReq  *ui.Signal[downloadManyRequest]
	deleteReq    *ui.Signal[downloadManyRequest]
	daySelectReq *ui.Signal[daySelectReq]
	selectDaySeq int
}

func newAlbumBatchController(svc app.AlbumService, m *albumModel, transfer app.TransferService, onOpen func(app.PhotoItem)) *albumBatchController {
	ctrl := &albumBatchController{
		svc:         svc,
		transfer:    transfer,
		m:           m,
		onOpen:      onOpen,
		deleteOpen:  ui.NewSignal(false),
		deleting:    ui.NewSignal(false),
		downloading: ui.NewSignal(false),
	}

	ctrl.downloadReq = ui.NewSignalFunc(downloadManyRequest{}, func(a, b downloadManyRequest) bool { return a.Seq == b.Seq })
	dlAsync := ui.NewAsyncFunc(func() downloadManyRequest { return ctrl.downloadReq.Get() }, func(ctx context.Context, req downloadManyRequest) (downloadManyAsyncResult, error) {
		if req.Seq == 0 {
			return downloadManyAsyncResult{}, nil
		}
		if ctrl.transfer != nil {
			specs := make([]app.FileDownloadSpec, 0, len(req.Photos))
			for _, p := range req.Photos {
				specs = append(specs, app.FileDownloadSpec{Path: p.Path, Name: p.Name, SizeBytes: p.SizeBytes})
			}
			submit, err := ctrl.transfer.SubmitDownload(ctx, specs, "")
			if err != nil {
				return downloadManyAsyncResult{Seq: req.Seq, Count: len(req.Photos), ErrText: err.Error()}, nil
			}
			return downloadManyAsyncResult{Seq: req.Seq, Count: len(req.Photos), QueueSummary: downloadSubmitSummary(submit)}, nil
		}
		summary, err := svc.DownloadMany(ctx, req.Photos, "")
		if err != nil {
			return downloadManyAsyncResult{Seq: req.Seq, Count: len(req.Photos), Summary: summary, ErrText: err.Error()}, nil
		}
		return downloadManyAsyncResult{Seq: req.Seq, Count: len(req.Photos), Summary: summary}, nil
	}, func(a, b downloadManyRequest) bool { return a.Seq == b.Seq })
	lastDlSeq := 0
	ui.WatchFunc(func() downloadManyAsyncResult { return dlAsync.Get() }, func(res downloadManyAsyncResult, _ downloadManyAsyncResult) {
		if res.Seq == 0 || res.Seq == lastDlSeq {
			return
		}
		lastDlSeq = res.Seq
		ctrl.downloading.Set(false)
		if res.ErrText != "" {
			components.Toast("下载失败：" + res.ErrText)
			return
		}
		if res.QueueSummary != "" {
			components.Toast(res.QueueSummary + "（已加入任务中心）")
			return
		}
		if res.Count == 1 {
			if res.Summary.Success == 1 {
				components.Toast("已下载到 " + res.Summary.LastPath)
			} else {
				components.Toast("下载失败，请检查设备连接与本地目录权限")
			}
			return
		}
		if res.Summary.Failed > 0 {
			components.Toast(fmt.Sprintf("批量下载完成：成功 %d 项，失败 %d 项，保存目录 %s", res.Summary.Success, res.Summary.Failed, res.Summary.Dir))
			return
		}
		components.Toast(fmt.Sprintf("已将 %d 项保存到 %s", res.Summary.Success, res.Summary.Dir))
	}, func(a, b downloadManyAsyncResult) bool { return a.Seq == b.Seq })

	ctrl.deleteReq = ui.NewSignalFunc(downloadManyRequest{}, func(a, b downloadManyRequest) bool { return a.Seq == b.Seq })
	delAsync := ui.NewAsyncFunc(func() downloadManyRequest { return ctrl.deleteReq.Get() }, func(ctx context.Context, req downloadManyRequest) (deleteManyAsyncResult, error) {
		if req.Seq == 0 {
			return deleteManyAsyncResult{}, nil
		}
		err := svc.DeletePhotos(ctx, req.Photos, m.filter())
		if err != nil {
			return deleteManyAsyncResult{Seq: req.Seq, Count: len(req.Photos), ErrText: err.Error()}, nil
		}
		paths := make([]string, 0, len(req.Photos))
		for _, p := range req.Photos {
			paths = append(paths, p.Path)
		}
		return deleteManyAsyncResult{Seq: req.Seq, Count: len(req.Photos), Paths: paths}, nil
	}, func(a, b downloadManyRequest) bool { return a.Seq == b.Seq })
	lastDelSeq := 0
	ui.WatchFunc(func() deleteManyAsyncResult { return delAsync.Get() }, func(res deleteManyAsyncResult, _ deleteManyAsyncResult) {
		if res.Seq == 0 || res.Seq == lastDelSeq {
			return
		}
		lastDelSeq = res.Seq
		ctrl.deleting.Set(false)
		if res.ErrText != "" {
			components.Toast("删除失败：" + res.ErrText)
			return
		}
		ctrl.deleteOpen.Set(false)
		m.selected.Clear()
		components.Toast(fmt.Sprintf("已将 %d 项移入回收站，可在设备回收站恢复", res.Count))
		svc.InvalidateAlbum()
		m.removePhotos(res.Paths)
		m.reloadTick.Update(func(n int) int { return n + 1 })
	}, func(a, b deleteManyAsyncResult) bool { return a.Seq == b.Seq })

	ctrl.daySelectReq = ui.NewSignal(daySelectReq{})
	daySelectAsync := ui.NewAsync(func() daySelectReq { return ctrl.daySelectReq.Get() }, func(ctx context.Context, req daySelectReq) (daySelectAsyncResult, error) {
		if req.Seq == 0 {
			return daySelectAsyncResult{}, nil
		}
		photos, err := svc.PhotosForSpan(ctx, req.Span, req.Filter)
		if err != nil {
			return daySelectAsyncResult{Seq: req.Seq, Key: req.Span.Key, ErrText: err.Error()}, nil
		}
		return daySelectAsyncResult{Seq: req.Seq, Key: req.Span.Key, Photos: photos}, nil
	})
	lastDaySelSeq := 0
	ui.WatchFunc(func() daySelectAsyncResult { return daySelectAsync.Get() }, func(res daySelectAsyncResult, _ daySelectAsyncResult) {
		if res.Seq == 0 || res.Seq == lastDaySelSeq {
			return
		}
		lastDaySelSeq = res.Seq
		if res.ErrText != "" {
			components.Toast("读取分组照片失败：" + res.ErrText)
			return
		}
		if res.Photos != nil {
			m.absorbSectionPhotos(map[string][]app.PhotoItem{res.Key: res.Photos})
			for _, p := range res.Photos {
				m.selected.Add(p.Path)
			}
		}
	}, func(a, b daySelectAsyncResult) bool { return a.Seq == b.Seq })

	return ctrl
}

func (ctrl *albumBatchController) requestDownload(photos []app.PhotoItem) {
	clean := cleanPhotoTargets(photos)
	if len(clean) == 0 || ctrl.downloading.Peek() {
		return
	}
	ctrl.downloading.Set(true)
	ctrl.downloadReq.Set(downloadManyRequest{Seq: ctrl.downloadReq.Peek().Seq + 1, Photos: clean})
	components.Toast(fmt.Sprintf("开始下载 %d 项", len(clean)))
}

func (ctrl *albumBatchController) requestDelete(photos []app.PhotoItem) {
	clean := cleanPhotoTargets(photos)
	if len(clean) == 0 || ctrl.deleting.Peek() {
		return
	}
	ctrl.deleteTargets = clean
	ctrl.deleteOpen.Set(true)
}

func (ctrl *albumBatchController) confirmDeleteNow() {
	if ctrl.deleting.Peek() || len(ctrl.deleteTargets) == 0 {
		return
	}
	ctrl.deleting.Set(true)
	targets := append([]app.PhotoItem(nil), ctrl.deleteTargets...)
	ctrl.deleteReq.Set(downloadManyRequest{Seq: ctrl.deleteReq.Peek().Seq + 1, Photos: targets})
}

func (ctrl *albumBatchController) renderConfirmDialog() {
	components.ConfirmDialog(ctrl.deleteOpen, func() string {
		if len(ctrl.deleteTargets) == 1 {
			return "将照片移入回收站？"
		}
		return fmt.Sprintf("将选中的 %d 项移入回收站？", len(ctrl.deleteTargets))
	}, func() string {
		if len(ctrl.deleteTargets) == 1 {
			return fmt.Sprintf("确定将「%s」移入回收站吗？回收站保留 30 天。", ctrl.deleteTargets[0].Name)
		}
		return fmt.Sprintf("共 %d 个文件将移入设备回收站，保留 30 天内可恢复。", len(ctrl.deleteTargets))
	}, "移入回收站", ctrl.confirmDeleteNow)
}

func (ctrl *albumBatchController) toggleGroup(groupKey string) {
	if _, loaded := ctrl.m.photos[groupKey]; !loaded {
		span, ok := ctrl.m.sectionSpanByKey(groupKey)
		if !ok {
			return
		}
		ctrl.selectDaySeq++
		ctrl.daySelectReq.Set(daySelectReq{Seq: ctrl.selectDaySeq, Span: span, Filter: ctrl.m.filter()})
		return
	}
	on := !ctrl.m.groupAllSelected(groupKey)
	ctrl.m.setGroupSelected(groupKey, on)
}

func (ctrl *albumBatchController) contextMenu(menu *ui.Menu, photo app.PhotoItem) {
	m := ctrl.m
	if m.selectModeSig.Peek() {
		if m.selected.PeekHas(photo.Path) {
			menu.Item("取消选择此项").OnClick(func() { m.selected.Delete(photo.Path) })
		} else {
			menu.Item("选择此项").OnClick(func() { m.selected.Add(photo.Path) })
		}
		menu.Separator()
	}

	if m.selected.PeekHas(photo.Path) && m.selected.PeekLen() > 1 {
		n := m.selected.PeekLen()
		photos := m.selectedItemsSnapshot()
		menu.Item(fmt.Sprintf("下载选中的 %d 项", n)).OnClick(func() { ctrl.requestDownload(photos) })
		menu.Item(fmt.Sprintf("将选中的 %d 项移入回收站", n)).Danger().OnClick(func() { ctrl.requestDelete(photos) })
		menu.Separator()
		menu.Item("清除全部选择").OnClick(func() { m.selected.Clear() })
		return
	}

	p := photo
	label := "查看大图"
	if p.IsVideo {
		label = "播放视频"
	}
	menu.Item(label).OnClick(func() { ctrl.onOpen(p) })
	menu.Item("下载原图").OnClick(func() { ctrl.requestDownload([]app.PhotoItem{p}) })
	menu.Item("移入回收站").Danger().OnClick(func() { ctrl.requestDelete([]app.PhotoItem{p}) })
	menu.Separator()
	menu.Item("选中此张并进入多选").OnClick(func() {
		m.setSelectMode(true)
		m.selected.Add(p.Path)
	})
}

func cleanPhotoTargets(photos []app.PhotoItem) []app.PhotoItem {
	seen := make(map[string]bool, len(photos))
	out := make([]app.PhotoItem, 0, len(photos))
	for _, p := range photos {
		if p.Path == "" || seen[p.Path] {
			continue
		}
		seen[p.Path] = true
		out = append(out, p)
	}
	return out
}
