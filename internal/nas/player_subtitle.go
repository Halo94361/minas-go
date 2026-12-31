package nas

import (
	"context"
	"fmt"
	"strings"
)

const (
	luCIPlayerSubtitleGetList   = "/cgi-bin/luci/player/subtitle_get_list"
	luCIPlayerSubtitleSearchWeb = "/cgi-bin/luci/player/subtitle_search_online"
	luCIPlayerSubtitleAddOnline = "/cgi-bin/luci/player/subtitle_add_online"
)

// PlayerSubtitleItem 是设备已登记的外部字幕条目，subtitle_path 可通过 WebDAV 读取。
type PlayerSubtitleItem struct {
	Name         string `json:"name"`
	SubtitlePath string `json:"subtitle_path"`
}

// OnlineSubtitleItem 是在线字幕搜索候选项；提交添加时的 index 为该切片下标。
type OnlineSubtitleItem struct {
	Name string `json:"name"`
}

// SubtitleGetList 获取设备为指定视频登记的外部字幕列表（只读）。
func (c *Client) SubtitleGetList(ctx context.Context, videoPath string) ([]PlayerSubtitleItem, error) {
	videoPath = strings.TrimSpace(videoPath)
	if videoPath == "" {
		return nil, fmt.Errorf("视频路径为空")
	}
	var out struct {
		SubtitleList []PlayerSubtitleItem `json:"subtitle_list"`
	}
	if err := c.DoRead(ctx, luCIPlayerSubtitleGetList, map[string]any{"video_path": videoPath}, &out); err != nil {
		return nil, fmt.Errorf("获取外部字幕列表: %w", err)
	}
	if out.SubtitleList == nil {
		out.SubtitleList = []PlayerSubtitleItem{}
	}
	return out.SubtitleList, nil
}

// SubtitleSearchOnline 按关键词搜索在线字幕（只读），返回顺序即添加接口使用的 index 顺序。
func (c *Client) SubtitleSearchOnline(ctx context.Context, keyword, videoPath string) ([]OnlineSubtitleItem, error) {
	keyword = strings.TrimSpace(keyword)
	videoPath = strings.TrimSpace(videoPath)
	if keyword == "" || videoPath == "" {
		return nil, fmt.Errorf("字幕关键词或视频路径为空")
	}
	var out struct {
		SubtitleList []OnlineSubtitleItem `json:"subtitle_list"`
	}
	if err := c.DoRead(ctx, luCIPlayerSubtitleSearchWeb, map[string]any{
		"keyword": keyword, "video_path": videoPath,
	}, &out); err != nil {
		return nil, fmt.Errorf("搜索在线字幕: %w", err)
	}
	if out.SubtitleList == nil {
		out.SubtitleList = []OnlineSubtitleItem{}
	}
	return out.SubtitleList, nil
}

// SubtitleAddOnline 让设备下载指定下标的在线字幕到视频所在目录并登记到字幕列表。
// 该接口有落盘副作用且实测 data 返回数组，因此走非重试 Do 并用 any 接收结果，避免重试重复下载。
func (c *Client) SubtitleAddOnline(ctx context.Context, keyword string, index int, videoPath string) error {
	keyword = strings.TrimSpace(keyword)
	videoPath = strings.TrimSpace(videoPath)
	if keyword == "" || videoPath == "" || index < 0 {
		return fmt.Errorf("添加在线字幕参数无效")
	}
	var data any
	if err := c.Do(ctx, luCIPlayerSubtitleAddOnline, map[string]any{
		"keyword": keyword, "index": index, "video_path": videoPath,
	}, &data); err != nil {
		return fmt.Errorf("添加在线字幕: %w", err)
	}
	return nil
}
