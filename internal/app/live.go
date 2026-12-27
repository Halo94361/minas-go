package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"minas-go/internal/nas"
)

const (
	liveVideoCacheItems = 4
	liveVideoCacheBytes = 96 << 20
)

// LiveVideoSource 描述实况照片视频的来源：内嵌 MP4 字节或配套视频流地址。
type LiveVideoSource struct {
	MP4       []byte
	StreamURL string
}

// LiveVideo 获取 Live 照片的短视频内容：优先提取 JPEG 内嵌 MP4 并缓存，未内嵌时按 mov_id 解析配套视频流。
func (s *Services) LiveVideo(ctx context.Context, photo PhotoItem) (LiveVideoSource, error) {
	if strings.TrimSpace(photo.Path) == "" || photo.IsVideo {
		return LiveVideoSource{}, wrapAppError(fmt.Errorf("实况照片路径无效或类型为视频"), "LIVE_VIDEO", "实况照片参数错误")
	}
	if err := ctx.Err(); err != nil {
		return LiveVideoSource{}, err
	}
	st := s.albumState()
	key := thumbCacheKey(photo.Path, photo.ModifyRaw, photo.SizeBytes, "live-mp4")
	if data, ok := st.liveMP4.Get(key); ok {
		return LiveVideoSource{MP4: data}, nil
	}

	original, err := s.OriginalPreview(ctx, photo)
	if err != nil {
		return LiveVideoSource{}, err
	}
	if mp4 := nas.ExtractEmbeddedVideo(original); len(mp4) > 0 {
		st.liveMP4.Put(key, mp4)
		return LiveVideoSource{MP4: mp4}, nil
	}

	movID := strings.TrimSpace(photo.MovID)
	if movID == "" {
		if resolved, resolveErr := s.lookupPhotoMovID(ctx, photo.Path); resolveErr == nil {
			movID = resolved
		}
	}
	if movID == "" {
		return LiveVideoSource{}, wrapAppError(errors.New("照片未包含内嵌视频且没有 mov_id"), "LIVE_NOT_FOUND", "未找到该实况照片的视频内容")
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return LiveVideoSource{}, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	members, err := client.InfoMembers(ctx, "1", []string{movID})
	if err != nil || len(members) == 0 || strings.TrimSpace(members[0].Path) == "" {
		return LiveVideoSource{}, wrapAppError(fmt.Errorf("info_member 未返回配套视频路径: %v", err), "LIVE_MOV_PATH", "读取配套实况视频路径失败")
	}
	movPhoto := mapPhotoItem(members[0])
	streamURL, err := s.VideoStreamURL(ctx, movPhoto)
	if err != nil {
		return LiveVideoSource{}, err
	}
	return LiveVideoSource{StreamURL: streamURL}, nil
}

func (s *Services) lookupPhotoMovID(ctx context.Context, path string) (string, error) {
	client, _, err := s.clientForDevice()
	if err != nil {
		return "", err
	}
	list, err := client.InfoPhotos(ctx, "1", []string{path})
	if err != nil || len(list) == 0 {
		return "", err
	}
	return strings.TrimSpace(list[0].MovID.String()), nil
}
