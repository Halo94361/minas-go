package nas

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// FlexString 兼容 JSON 字符串与数字形式的字段。
type FlexString string

// UnmarshalJSON 解析字符串或数字。
func (s *FlexString) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*s = ""
		return nil
	}
	if trimmed[0] == '"' {
		var text string
		if err := json.Unmarshal(trimmed, &text); err != nil {
			return err
		}
		*s = FlexString(text)
		return nil
	}
	var num json.Number
	if err := json.Unmarshal(trimmed, &num); err != nil {
		return fmt.Errorf("解析字符串兼容字段: %w", err)
	}
	*s = FlexString(num.String())
	return nil
}

func (s FlexString) String() string { return string(s) }

// FlexInt 兼容 JSON 数字与数字字符串。
type FlexInt int

// UnmarshalJSON 解析数字或数字字符串。
func (v *FlexInt) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(strings.Trim(string(data), `"`))
	if trimmed == "" || trimmed == "null" {
		*v = 0
		return nil
	}
	n, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil {
		return fmt.Errorf("解析整数兼容字段: %w", err)
	}
	*v = FlexInt(n)
	return nil
}

// PhotoInfo 是 list_member 与 info_photo 返回的照片原始结构。
type PhotoInfo struct {
	Path       string          `json:"path"`
	ShotTime   FlexString      `json:"shot_time"`
	ModifyTime FlexString      `json:"modify_time"`
	Size       ByteSize        `json:"size"`
	MemberID   FlexString      `json:"member_id"`
	PhotoID    FlexString      `json:"photo_id"`
	MovID      FlexString      `json:"mov_id"`
	PoolID     int             `json:"pool_id"`
	Location   string          `json:"location"`
	Latitude   FlexString      `json:"latitude"`
	Longitude  FlexString      `json:"longitude"`
	Live       int             `json:"live"`
	Attr       string          `json:"attr"`
	Albums     json.RawMessage `json:"albums"`
}

// ListMemberRequest 是按时间范围查询照片列表的参数。
type ListMemberRequest struct {
	UUID   string `json:"uuid"`
	Offset string `json:"offset"`
	Count  int    `json:"count"`
	Type   string `json:"type,omitempty"`
}

type listMemberData struct {
	Photos []PhotoInfo `json:"photos"`
}

// AlbumInfo 是 list_album 返回的相册原始结构。
type AlbumInfo struct {
	AlbumUUID   FlexString `json:"album_uuid"`
	Name        string     `json:"name"`
	Type        string     `json:"type"`
	PhotoCount  FlexInt    `json:"photo_count"`
	VideoCount  FlexInt    `json:"video_count"`
	CoverPath   string     `json:"cover_path"`
	CoverSize   ByteSize   `json:"cover_size"`
	CoverMTime  FlexString `json:"cover_mtime"`
	CreateTime  FlexString `json:"create_time"`
	UpdateTime  FlexString `json:"update_time"`
	Attr        string     `json:"attr"`
	SourceCount FlexInt    `json:"source_count"`
	ShareCount  FlexInt    `json:"share_count"`
}

type listAlbumData struct {
	Albums []AlbumInfo `json:"albums"`
}

// ListAlbums 读取设备上的全部相册摘要（含系统、备份、AI 分类与用户相册）。
func (c *Client) ListAlbums(ctx context.Context) ([]AlbumInfo, error) {
	var data listAlbumData
	if err := c.doRead(ctx, "/cgi-bin/luci/album/list_album", struct{}{}, &data); err != nil {
		return nil, fmt.Errorf("读取相册列表: %w", err)
	}
	return data.Albums, nil
}

// ListMember 读取从 offset 微秒游标向前的最多 Count 条照片记录。
func (c *Client) ListMember(ctx context.Context, req ListMemberRequest) ([]PhotoInfo, error) {
	if strings.TrimSpace(req.UUID) == "" {
		req.UUID = "1"
	}
	if strings.TrimSpace(req.Offset) == "" {
		return nil, fmt.Errorf("list_member 游标为空")
	}
	if req.Count <= 0 {
		return []PhotoInfo{}, nil
	}
	if req.Count > 5000 {
		req.Count = 5000
	}
	var data listMemberData
	if err := c.doRead(ctx, "/cgi-bin/luci/album/list_member", req, &data); err != nil {
		return nil, fmt.Errorf("读取相册照片列表: %w", err)
	}
	return data.Photos, nil
}

type photoPathItem struct {
	Path string `json:"path"`
}

type memberIDItem struct {
	MemberID string `json:"member_id"`
}

// InfoMembers 按 member_id 批量查询照片成员详情，用于解析 Live 照片 mov_id 对应的配套视频路径。
func (c *Client) InfoMembers(ctx context.Context, uuid string, memberIDs []string) ([]PhotoInfo, error) {
	if strings.TrimSpace(uuid) == "" {
		uuid = "1"
	}
	out := make([]PhotoInfo, 0, len(memberIDs))
	for start := 0; start < len(memberIDs); start += 100 {
		end := start + 100
		if end > len(memberIDs) {
			end = len(memberIDs)
		}
		items := make([]memberIDItem, 0, end-start)
		for _, id := range memberIDs[start:end] {
			id = strings.TrimSpace(id)
			if id != "" {
				items = append(items, memberIDItem{MemberID: id})
			}
		}
		if len(items) == 0 {
			continue
		}
		var data listMemberData
		if err := c.doRead(ctx, "/cgi-bin/luci/album/info_member", struct {
			UUID   string         `json:"uuid"`
			Photos []memberIDItem `json:"photos"`
		}{UUID: uuid, Photos: items}, &data); err != nil {
			return nil, fmt.Errorf("按成员标识读取照片详情: %w", err)
		}
		out = append(out, data.Photos...)
	}
	return out, nil
}

// InfoPhotos 按路径批量查询照片详情，单次最多 100 条路径自动分批。
func (c *Client) InfoPhotos(ctx context.Context, uuid string, paths []string) ([]PhotoInfo, error) {
	if strings.TrimSpace(uuid) == "" {
		uuid = "1"
	}
	out := make([]PhotoInfo, 0, len(paths))
	for start := 0; start < len(paths); start += 100 {
		end := start + 100
		if end > len(paths) {
			end = len(paths)
		}
		items := make([]photoPathItem, 0, end-start)
		for _, p := range paths[start:end] {
			p = strings.TrimSpace(p)
			if p != "" {
				items = append(items, photoPathItem{Path: p})
			}
		}
		if len(items) == 0 {
			continue
		}
		var data listMemberData
		if err := c.doRead(ctx, "/cgi-bin/luci/album/info_photo", struct {
			UUID   string          `json:"uuid"`
			Photos []photoPathItem `json:"photos"`
		}{UUID: uuid, Photos: items}, &data); err != nil {
			return nil, fmt.Errorf("读取照片详情: %w", err)
		}
		out = append(out, data.Photos...)
	}
	return out, nil
}

// DeletePhotos 按路径删除照片，notrash 传 0 表示移入回收站。返回每项的业务错误码。
func (c *Client) DeletePhotos(ctx context.Context, uuid string, paths []string, notrash int) ([]int, error) {
	if strings.TrimSpace(uuid) == "" {
		uuid = "1"
	}
	codes := make([]int, 0, len(paths))
	for start := 0; start < len(paths); start += 500 {
		end := start + 500
		if end > len(paths) {
			end = len(paths)
		}
		items := make([]photoPathItem, 0, end-start)
		for _, p := range paths[start:end] {
			p = strings.TrimSpace(p)
			if p != "" {
				items = append(items, photoPathItem{Path: p})
			}
		}
		if len(items) == 0 {
			continue
		}
		nr := notrash
		var data struct {
			Photos []struct {
				Error FlexInt `json:"error"`
			} `json:"photos"`
		}
		if err := c.do(ctx, "/cgi-bin/luci/album/del_photo", struct {
			UUID    string          `json:"uuid"`
			Photos  []photoPathItem `json:"photos"`
			Notrash *int            `json:"notrash"`
		}{UUID: uuid, Photos: items, Notrash: &nr}, &data, false); err != nil {
			return nil, fmt.Errorf("删除照片: %w", err)
		}
		for _, p := range data.Photos {
			codes = append(codes, int(p.Error))
		}
	}
	return codes, nil
}

// Seconds 解析时间线分组键对应的 Unix 秒。
func (e TimelineEntry) Seconds() (int64, bool) {
	text := strings.TrimSpace(string(e.T))
	if len(text) >= 2 && text[0] == '"' && text[len(text)-1] == '"' {
		var s string
		if json.Unmarshal(e.T, &s) == nil {
			text = strings.TrimSpace(s)
		}
	}
	if text == "" || text == "null" {
		return 0, false
	}
	if v, err := strconv.ParseInt(text, 10, 64); err == nil {
		return v, true
	}
	if f, err := strconv.ParseFloat(text, 64); err == nil {
		return int64(f), true
	}
	return 0, false
}

// AreaText 返回时间线条目的地区文本。
func (e TimelineEntry) AreaText() string {
	var text string
	if len(e.A) > 0 && json.Unmarshal(e.A, &text) == nil {
		return strings.TrimSpace(text)
	}
	return ""
}
