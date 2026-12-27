package app

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"minas-go/internal/nas"
)

const (
	// MediaFilterPhoto 与设备接口 type 参数一致，表示只看照片。
	MediaFilterPhoto = "photo"
	// MediaFilterVideo 与设备接口 type 参数一致，表示只看视频。
	MediaFilterVideo = "video"

	// 缩略图质量档位，与设备 size 参数一致。
	ThumbQualitySmall   = nas.QualitySmall
	ThumbQualityMedium  = nas.QualityMedium
	ThumbQualityBig     = nas.QualityBig
	ThumbQualityPreview = nas.QualityPreview

	albumDayCacheSize    = 80
	albumTimelineTTL     = 30 * time.Second
	webdavCredsTTL       = 5 * time.Minute
	thumbMemCacheBytes   = 32 << 20
	thumbDiskFileMaxSize = 64 << 20
	origMemCacheItems    = 6
	origMemCacheBytes    = 64 << 20
	thumbConcurrency     = 4
)

// AlbumFilter 描述相册标识与媒体类型筛选。
type AlbumFilter struct {
	UUID string
	Type string
}

// TimelineDay 是合并后的单日时间线条目。
type TimelineDay struct {
	Date  string
	T     int64
	Count int
	Area  string
}

// PhotoItem 是界面使用的照片摘要。
type PhotoItem struct {
	Path          string
	Name          string
	ShotUnixMilli int64
	ModifyRaw     string
	SizeBytes     uint64
	IsVideo       bool
	IsLive        bool
	Location      string
	MemberID      string
	MovID         string
	PoolID        int
}

// ShotTime 返回拍摄时间，未知时返回零值。
func (p PhotoItem) ShotTime() time.Time {
	if p.ShotUnixMilli <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(p.ShotUnixMilli).Local()
}

// PhotoDetail 是照片详情与原图 EXIF 摘要。
type PhotoDetail struct {
	Path          string
	Width         int
	Height        int
	Make          string
	Model         string
	ISO           string
	Aperture      string
	FNumber       string
	Exposure      string
	Focal         string
	Focal35       string
	Location      string
	ShotUnixMilli int64
	SizeBytes     uint64
	AlbumCount    int
}

// AlbumService 提供相册时间线、照片列表、缩略图缓存、详情、下载与回收站删除用例。
type AlbumService interface {
	Albums(ctx context.Context) ([]AlbumSummary, error)
	TimelineDays(ctx context.Context, filter AlbumFilter) ([]TimelineDay, error)
	PhotosForDay(ctx context.Context, day TimelineDay, filter AlbumFilter) ([]PhotoItem, error)
	PhotosForSpan(ctx context.Context, span PhotoSpan, filter AlbumFilter) ([]PhotoItem, error)
	Thumbnail(ctx context.Context, photo PhotoItem, quality string) ([]byte, error)
	OriginalPreview(ctx context.Context, photo PhotoItem) ([]byte, error)
	PhotoDetail(ctx context.Context, photo PhotoItem) (PhotoDetail, error)
	DownloadPhoto(ctx context.Context, photo PhotoItem, destDir string) (string, error)
	DownloadMany(ctx context.Context, photos []PhotoItem, destDir string) (BatchDownloadSummary, error)
	DeletePhotos(ctx context.Context, photos []PhotoItem, filter AlbumFilter) error
	VideoStreamURL(ctx context.Context, photo PhotoItem) (string, error)
	LiveVideo(ctx context.Context, photo PhotoItem) (LiveVideoSource, error)
	OpenExternalVideo(ctx context.Context, photo PhotoItem) error
	InvalidateAlbum()
}

type timelineCacheEntry struct {
	days      []TimelineDay
	fetchedAt time.Time
}

type albumState struct {
	mu         sync.Mutex
	timeline   map[string]timelineCacheEntry
	albums     []AlbumSummary
	albumsAt   time.Time
	dayCache   *lruCache[[]PhotoItem]
	liveMP4    *lruCache[[]byte]
	dayGroup   inflightGroup[[]PhotoItem]
	thumbMem   *lruCache[[]byte]
	origMem    *lruCache[[]byte]
	thumbSem   chan struct{}
	thumbIn    inflightGroup[[]byte]
	origIn     inflightGroup[[]byte]
	davMu      sync.Mutex
	davCreds   nas.WebDAVCredentials
	davCredsAt time.Time
}

func newAlbumState() *albumState {
	return &albumState{
		timeline: make(map[string]timelineCacheEntry),
		dayCache: newLRUCache[[]PhotoItem](albumDayCacheSize, 0, nil),
		liveMP4:  newLRUCache[[]byte](liveVideoCacheItems, liveVideoCacheBytes, func(b []byte) int { return len(b) }),
		thumbMem: newLRUCache[[]byte](4096, thumbMemCacheBytes, func(b []byte) int { return len(b) }),
		origMem:  newLRUCache[[]byte](origMemCacheItems, origMemCacheBytes, func(b []byte) int { return len(b) }),
		thumbSem: make(chan struct{}, thumbConcurrency),
	}
}

// TimelineDays 读取按天合并后的时间线，结果按时间从新到旧排序，缓存 30 秒。
func (s *Services) TimelineDays(ctx context.Context, filter AlbumFilter) ([]TimelineDay, error) {
	st := s.albumState()
	filter = normalizeAlbumFilter(filter)
	cacheKey := filter.UUID + "|" + filter.Type

	st.mu.Lock()
	if entry, ok := st.timeline[cacheKey]; ok && time.Since(entry.fetchedAt) < albumTimelineTTL {
		days := append([]TimelineDay(nil), entry.days...)
		st.mu.Unlock()
		return days, nil
	}
	st.mu.Unlock()

	client, _, err := s.clientForDevice()
	if err != nil {
		return nil, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	raw, err := client.GetMemberTimeline(ctx, nas.TimelineRequest{
		UUID:     filter.UUID,
		Period:   "day",
		Timezone: nas.LocalTimezoneSeconds(time.Now()),
		Type:     filter.Type,
	})
	if err != nil {
		return nil, wrapAppError(err, "ALB_TIMELINE", "读取相册时间线失败")
	}
	merged := make(map[int64]*TimelineDay, len(raw.Timeline))
	order := make([]int64, 0, len(raw.Timeline))
	for _, entry := range raw.Timeline {
		sec, ok := entry.Seconds()
		if !ok || sec <= 0 {
			continue
		}
		existing, exists := merged[sec]
		if !exists {
			merged[sec] = &TimelineDay{
				Date:  time.Unix(sec, 0).UTC().Format("2006-01-02"),
				T:     sec,
				Count: entry.N,
				Area:  entry.AreaText(),
			}
			order = append(order, sec)
			continue
		}
		existing.Count += entry.N
		if existing.Area == "" {
			existing.Area = entry.AreaText()
		}
	}
	sort.Slice(order, func(i, j int) bool { return order[i] > order[j] })
	days := make([]TimelineDay, 0, len(order))
	for _, sec := range order {
		days = append(days, *merged[sec])
	}
	st.mu.Lock()
	st.timeline[cacheKey] = timelineCacheEntry{days: days, fetchedAt: time.Now()}
	st.mu.Unlock()
	return days, nil
}

// TimelineDayOffsetCursor 计算前端 list_member 使用的微秒游标字符串。
func TimelineDayOffsetCursor(sec int64) string {
	loc := time.Local
	t := time.Unix(sec, 0).In(loc)
	end := time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 999000000, loc)
	return strconv.FormatInt(end.UnixMilli(), 10) + "999"
}

// PhotoSpan 描述一段时间分组内的照片拉取范围。
// Key 为带粒度前缀的缓存键，EndDayT 为组内最晚一天的 Unix 秒，Count 为组内照片数。
type PhotoSpan struct {
	Key     string
	EndDayT int64
	Count   int
}

// PhotosForDay 读取某一天的照片列表，委托给 PhotosForSpan 共享缓存。
func (s *Services) PhotosForDay(ctx context.Context, day TimelineDay, filter AlbumFilter) ([]PhotoItem, error) {
	return s.PhotosForSpan(ctx, PhotoSpan{Key: "d:" + day.Date, EndDayT: day.T, Count: day.Count}, filter)
}

// PhotosForSpan 按分组范围游标读取连续照片列表（可跨天），带内存 LRU 缓存与并发请求合并。
func (s *Services) PhotosForSpan(ctx context.Context, span PhotoSpan, filter AlbumFilter) ([]PhotoItem, error) {
	if span.Count <= 0 || span.EndDayT <= 0 {
		return []PhotoItem{}, nil
	}
	st := s.albumState()
	filter = normalizeAlbumFilter(filter)
	spanKey := strings.TrimSpace(span.Key)
	if spanKey == "" {
		spanKey = "s:" + strconv.FormatInt(span.EndDayT, 10)
	}
	key := filter.UUID + "|" + filter.Type + "|" + spanKey
	if cached, ok := st.dayCache.Get(key); ok {
		return cached, nil
	}
	return st.dayGroup.Do(ctx, key, func() ([]PhotoItem, error) {
		if cached, ok := st.dayCache.Get(key); ok {
			return cached, nil
		}
		client, _, clientErr := s.clientForDevice()
		if clientErr != nil {
			return nil, wrapAppError(clientErr, "CONFIG", "读取设备连接配置失败")
		}
		photos, listErr := client.ListMember(ctx, nas.ListMemberRequest{
			UUID:   filter.UUID,
			Offset: TimelineDayOffsetCursor(span.EndDayT),
			Count:  span.Count,
			Type:   filter.Type,
		})
		if listErr != nil {
			return nil, wrapAppError(listErr, "ALB_LIST", "读取当天照片列表失败")
		}
		out := make([]PhotoItem, 0, len(photos))
		for _, p := range photos {
			if strings.TrimSpace(p.Path) == "" {
				continue
			}
			out = append(out, mapPhotoItem(p))
		}
		st.dayCache.Put(key, out)
		return out, nil
	})
}

// Thumbnail 返回指定档位的缩略图编码字节，按内存 LRU、磁盘缓存与请求合并顺序命中。
// 返回的字节切片与缓存共享，调用方保持只读。
func (s *Services) Thumbnail(ctx context.Context, photo PhotoItem, quality string) ([]byte, error) {
	if strings.TrimSpace(photo.Path) == "" {
		return nil, wrapAppError(fmt.Errorf("照片路径为空"), "ALB_THUMB", "缩略图请求参数错误")
	}
	quality = strings.TrimSpace(quality)
	if quality == "" {
		quality = nas.QualityMedium
	}
	switch quality {
	case nas.QualitySmall, nas.QualityMedium, nas.QualityBig, nas.QualityPreview:
	default:
		return nil, wrapAppError(fmt.Errorf("不支持的缩略图档位 %s", quality), "ALB_THUMB", "缩略图档位错误")
	}
	st := s.albumState()
	key := thumbCacheKey(photo.Path, photo.ModifyRaw, photo.SizeBytes, quality)
	if data, ok := st.thumbMem.Get(key); ok {
		return data, nil
	}
	return st.thumbIn.Do(ctx, key, func() ([]byte, error) {
		if data, ok := st.thumbMem.Get(key); ok {
			return data, nil
		}
		diskFile := s.thumbDiskPath(key)
		if data, err := os.ReadFile(diskFile); err == nil && len(data) <= thumbDiskFileMaxSize && nas.SniffImageKind(data) != "" {
			st.thumbMem.Put(key, data)
			return data, nil
		}
		select {
		case st.thumbSem <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		client, _, clientErr := s.clientForDevice()
		var data []byte
		if clientErr != nil {
			<-st.thumbSem
			return nil, wrapAppError(clientErr, "CONFIG", "读取设备连接配置失败")
		}
		data, err := client.GetThumbnail(ctx, photo.Path, quality)
		<-st.thumbSem
		if err != nil {
			return nil, wrapAppError(err, "ALB_THUMB", "获取缩略图失败")
		}
		st.thumbMem.Put(key, data)
		_ = writeFileAtomic(diskFile, data)
		return data, nil
	})
}

// OriginalPreview 返回查看器可直接解码的大图字节。
// 普通图片优先返回 WebDAV 原图，HEIC 等格式与视频返回设备 preview 档转码图。
func (s *Services) OriginalPreview(ctx context.Context, photo PhotoItem) ([]byte, error) {
	if photo.IsVideo || isDeviceTranscodedExt(photo.Path) {
		return s.Thumbnail(ctx, photo, nas.QualityPreview)
	}
	st := s.albumState()
	key := "orig:" + thumbCacheKey(photo.Path, photo.ModifyRaw, photo.SizeBytes, "webdav")
	if data, ok := st.origMem.Get(key); ok {
		return data, nil
	}
	return st.origIn.Do(ctx, key, func() ([]byte, error) {
		if data, ok := st.origMem.Get(key); ok {
			return data, nil
		}
		data, err := s.fetchOriginalViaWebDAV(ctx, photo, false)
		if err != nil {
			return nil, err
		}
		st.origMem.Put(key, data)
		return data, nil
	})
}

func (s *Services) fetchOriginalViaWebDAV(ctx context.Context, photo PhotoItem, retryAuth bool) ([]byte, error) {
	creds, err := s.webdavCredentials(ctx)
	if err != nil {
		return nil, err
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return nil, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	maxBytes := int64(photo.SizeBytes) + 1024
	if maxBytes < 16<<20 {
		maxBytes = 16 << 20
	}
	if maxBytes > 512<<20 {
		maxBytes = 512 << 20
	}
	data, err := client.GetWebDAVFile(ctx, creds, photo.Path, maxBytes)
	if err != nil && nas.IsAuthError(err) && !retryAuth {
		s.invalidateWebDAVCreds()
		return s.fetchOriginalViaWebDAV(ctx, photo, true)
	}
	if err != nil {
		return nil, wrapAppError(err, "ALB_ORIGIN", "读取原图失败")
	}
	return data, nil
}

// PhotoDetail 查询单张照片的 EXIF 摘要与详情字段。
func (s *Services) PhotoDetail(ctx context.Context, photo PhotoItem) (PhotoDetail, error) {
	client, _, err := s.clientForDevice()
	if err != nil {
		return PhotoDetail{}, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	list, err := client.InfoPhotos(ctx, "1", []string{photo.Path})
	if err != nil {
		return PhotoDetail{}, wrapAppError(err, "ALB_DETAIL", "读取照片详情失败")
	}
	detail := PhotoDetail{
		Path:          photo.Path,
		Location:      photo.Location,
		ShotUnixMilli: photo.ShotUnixMilli,
		SizeBytes:     photo.SizeBytes,
	}
	if len(list) == 0 {
		return detail, nil
	}
	info := list[0]
	detail.Location = firstNonEmptyStr(info.Location, detail.Location)
	if ms := microStringToMilli(info.ShotTime.String()); ms > 0 {
		detail.ShotUnixMilli = ms
	}
	if uint64(info.Size) > 0 {
		detail.SizeBytes = uint64(info.Size)
	}
	if len(info.Albums) > 0 {
		var albums []json.RawMessage
		if json.Unmarshal(info.Albums, &albums) == nil {
			detail.AlbumCount = len(albums)
		}
	}
	attrs := parsePhotoAttr(info.Attr)
	if size := attrs["ImageSize"]; size != "" {
		parts := strings.Split(strings.ToLower(size), "x")
		if len(parts) == 2 {
			detail.Width, _ = strconv.Atoi(strings.TrimSpace(parts[0]))
			detail.Height, _ = strconv.Atoi(strings.TrimSpace(parts[1]))
		}
	}
	detail.Make = attrs["Make"]
	detail.Model = attrs["Model"]
	detail.ISO = attrs["ISO"]
	detail.Aperture = firstNonEmptyStr(attrs["Aperture"], attrs["FNumber"])
	detail.FNumber = attrs["FNumber"]
	detail.Exposure = attrs["ExposureTime"]
	detail.Focal = attrs["FocalLength"]
	detail.Focal35 = attrs["FocalLengthIn35mmFormat"]
	return detail, nil
}

// DownloadPhoto 把原图下载到目标目录；目录为空时使用便携数据目录下的 download 目录。
// 同名同大小文件直接复用，同名不同大小文件自动追加序号。
func (s *Services) DownloadPhoto(ctx context.Context, photo PhotoItem, destDir string) (string, error) {
	if strings.TrimSpace(destDir) == "" {
		root := s.dataRoot()
		if root == "" {
			return "", wrapAppError(fmt.Errorf("便携数据目录不可用"), "CONFIG", "无法确定下载目录")
		}
		destDir = filepath.Join(root, "download")
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", wrapAppError(err, "ALB_DOWNLOAD", "创建下载目录失败")
	}
	name := sanitizeFileName(photo.Name)
	if name == "" {
		name = "photo_" + strconv.FormatInt(time.Now().Unix(), 10) + ".jpg"
	}
	dest := filepath.Join(destDir, name)
	if info, err := os.Stat(dest); err == nil && photo.SizeBytes > 0 && uint64(info.Size()) == photo.SizeBytes {
		return dest, nil
	}
	if _, err := os.Stat(dest); err == nil {
		ext := filepath.Ext(name)
		base := strings.TrimSuffix(name, ext)
		for i := 1; i < 1000; i++ {
			candidate := filepath.Join(destDir, fmt.Sprintf("%s_%d%s", base, i, ext))
			if _, statErr := os.Stat(candidate); os.IsNotExist(statErr) {
				dest = candidate
				break
			}
		}
	}
	dest, err := s.downloadOriginalTo(ctx, photo, dest)
	if err != nil {
		return "", err
	}
	return dest, nil
}

func (s *Services) downloadOriginalTo(ctx context.Context, photo PhotoItem, dest string) (string, error) {
	creds, err := s.webdavCredentials(ctx)
	if err != nil {
		return "", err
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return "", wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	err = client.DownloadWebDAVFile(ctx, creds, photo.Path, dest, int64(photo.SizeBytes))
	if err != nil && nas.IsAuthError(err) {
		s.invalidateWebDAVCreds()
		creds, credErr := s.webdavCredentials(ctx)
		if credErr == nil {
			err = client.DownloadWebDAVFile(ctx, creds, photo.Path, dest, int64(photo.SizeBytes))
		}
	}
	if err != nil {
		return "", wrapAppError(err, "ALB_DOWNLOAD", "下载原图失败")
	}
	return dest, nil
}

// DeletePhotos 把照片移入设备回收站（notrash=0），成功后清理本地相册缓存。
func (s *Services) DeletePhotos(ctx context.Context, photos []PhotoItem, filter AlbumFilter) error {
	paths := make([]string, 0, len(photos))
	for _, p := range photos {
		if strings.TrimSpace(p.Path) != "" {
			paths = append(paths, p.Path)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	codes, err := client.DeletePhotos(ctx, filter.UUID, paths, 0)
	s.InvalidateAlbum()
	if err != nil {
		return wrapAppError(err, "ALB_DELETE", "删除照片失败")
	}
	failed := 0
	for _, code := range codes {
		if code != 0 {
			failed++
		}
	}
	if failed > 0 {
		return &AppError{Code: "ALB_DELETE_PARTIAL", Message: fmt.Sprintf("有 %d 张照片未能移入回收站（共 %d 张）", failed, len(paths))}
	}
	return nil
}

// InvalidateAlbum 清理时间线、单日列表与缩略图内存缓存，下次读取时重新获取。
func (s *Services) InvalidateAlbum() {
	st := s.albumState()
	st.mu.Lock()
	clear(st.timeline)
	st.albums = nil
	st.albumsAt = time.Time{}
	st.mu.Unlock()
	st.dayCache.Clear()
}

func (s *Services) albumState() *albumState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.album == nil {
		s.album = newAlbumState()
	}
	return s.album
}

func (s *Services) dataRoot() string {
	if strings.TrimSpace(s.paths.Root) != "" {
		return s.paths.Root
	}
	if strings.TrimSpace(s.paths.ConfigFile) != "" {
		return filepath.Dir(s.paths.ConfigFile)
	}
	return ""
}

func (s *Services) thumbDiskPath(key string) string {
	return filepath.Join(s.dataRoot(), "cache", "thumb", key+".img")
}

func (s *Services) webdavCredentials(ctx context.Context) (nas.WebDAVCredentials, error) {
	st := s.albumState()
	st.davMu.Lock()
	if st.davCreds.Username != "" && time.Since(st.davCredsAt) < webdavCredsTTL {
		creds := st.davCreds
		st.davMu.Unlock()
		return creds, nil
	}
	st.davMu.Unlock()
	client, _, err := s.clientForDevice()
	if err != nil {
		return nas.WebDAVCredentials{}, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	pool, err := client.GetPoolInfo(ctx)
	if err != nil {
		return nas.WebDAVCredentials{}, wrapAppError(err, "ALB_POOL", "读取 WebDAV 连接信息失败")
	}
	if strings.TrimSpace(pool.WebDAV.Username) == "" {
		return nas.WebDAVCredentials{}, wrapAppError(fmt.Errorf("get_pool_info 未返回 WebDAV 账号"), "ALB_POOL", "设备未下发 WebDAV 凭据")
	}
	st.davMu.Lock()
	st.davCreds = pool.WebDAV
	st.davCredsAt = time.Now()
	st.davMu.Unlock()
	return pool.WebDAV, nil
}

func (s *Services) invalidateWebDAVCreds() {
	st := s.albumState()
	st.davMu.Lock()
	st.davCreds = nas.WebDAVCredentials{}
	st.davCredsAt = time.Time{}
	st.davMu.Unlock()
}

func normalizeAlbumFilter(filter AlbumFilter) AlbumFilter {
	filter.UUID = strings.TrimSpace(filter.UUID)
	if filter.UUID == "" {
		filter.UUID = "1"
	}
	switch filter.Type {
	case MediaFilterPhoto, MediaFilterVideo:
	default:
		filter.Type = ""
	}
	return filter
}

func mapPhotoItem(p nas.PhotoInfo) PhotoItem {
	shotMs := microStringToMilli(p.ShotTime.String())
	return PhotoItem{
		Path:          p.Path,
		Name:          path.Base(strings.ReplaceAll(p.Path, "\\", "/")),
		ShotUnixMilli: shotMs,
		ModifyRaw:     p.ModifyTime.String(),
		SizeBytes:     uint64(p.Size),
		IsVideo:       nas.IsVideoPath(p.Path),
		IsLive:        p.Live != 0,
		Location:      p.Location,
		MemberID:      p.MemberID.String(),
		MovID:         p.MovID.String(),
		PoolID:        p.PoolID,
	}
}

func microStringToMilli(text string) int64 {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	switch {
	case n > 1e14:
		return n / 1000
	case n > 1e11:
		return n
	default:
		return n * 1000
	}
}

func thumbCacheKey(path, modifyRaw string, size uint64, quality string) string {
	raw := fmt.Sprintf("%s|%s|%d|%s", path, modifyRaw, size, quality)
	sum := md5.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func writeFileAtomic(target string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	_ = os.Remove(target)
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func isDeviceTranscodedExt(filePath string) bool {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".heic", ".heif", ".avif":
		return true
	default:
		return false
	}
}

func parsePhotoAttr(attr string) map[string]string {
	values, err := url.ParseQuery(attr)
	if err != nil {
		return map[string]string{}
	}
	out := make(map[string]string, len(values))
	for k, list := range values {
		if len(list) > 0 {
			out[k] = list[0]
		}
	}
	return out
}

func sanitizeFileName(name string) string {
	name = strings.TrimSpace(name)
	replacer := strings.NewReplacer("<", "_", ">", "_", ":", "_", `"`, "_", "|", "_", "?", "_", "*", "_", "/", "_", "\\", "_")
	name = replacer.Replace(name)
	var b strings.Builder
	for _, r := range name {
		if r < 32 {
			continue
		}
		b.WriteRune(r)
	}
	out := strings.TrimRight(b.String(), " .")
	if len(out) > 200 {
		ext := filepath.Ext(out)
		out = out[:200-len(ext)] + ext
	}
	return out
}

func firstNonEmptyStr(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
