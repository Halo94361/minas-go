package nas

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// WebDAVCredentials 保存设备下发的 WebDAV 连接信息。
type WebDAVCredentials struct {
	Username  string `json:"username"`
	Password  string `json:"password"`
	AliasRoot string `json:"alias_root"`
	BaseURL   string `json:"baseURL"`
	Port      int    `json:"port"`
}

// PoolInfo 保存存储池查询结果中与界面相关的字段。
type PoolInfo struct {
	WebDAV WebDAVCredentials `json:"webDAV"`
}

// GetPoolInfo 查询存储池与 WebDAV 连接信息。
func (c *Client) GetPoolInfo(ctx context.Context) (PoolInfo, error) {
	var info PoolInfo
	if err := c.doRead(ctx, "/cgi-bin/luci/filemgr/get_pool_info", struct{}{}, &info); err != nil {
		return PoolInfo{}, fmt.Errorf("读取存储池信息: %w", err)
	}
	return info, nil
}

// TimelineRequest 是相册时间线查询参数。
type TimelineRequest struct {
	UUID     string `json:"uuid"`
	Period   string `json:"period"`
	Timezone int    `json:"timezone"`
	Type     string `json:"type,omitempty"`
}

// TimelineEntry 是时间线中的单日条目。
type TimelineEntry struct {
	T json.RawMessage `json:"t"`
	N int             `json:"n"`
	A json.RawMessage `json:"a,omitempty"`
}

// Date 返回时间线条目的日期文本。
func (e TimelineEntry) Date() string {
	if len(e.T) == 0 || string(e.T) == "null" {
		return ""
	}
	var text string
	if json.Unmarshal(e.T, &text) == nil {
		return text
	}
	return strings.TrimSpace(string(e.T))
}

// MemberTimeline 保存时间线响应。
type MemberTimeline struct {
	Timeline []TimelineEntry `json:"timeline"`
}

// GetMemberTimeline 查询相册成员时间线。
func (c *Client) GetMemberTimeline(ctx context.Context, request TimelineRequest) (MemberTimeline, error) {
	if request.UUID == "" {
		request.UUID = "1"
	}
	if request.Period == "" {
		request.Period = "day"
	}
	var result MemberTimeline
	if err := c.doRead(ctx, "/cgi-bin/luci/album/member_timeline", request, &result); err != nil {
		return MemberTimeline{}, fmt.Errorf("读取相册时间线: %w", err)
	}
	return result, nil
}

// LocalTimezoneSeconds 返回与 JavaScript 时区参数一致的秒数。
func LocalTimezoneSeconds(now time.Time) int {
	_, offset := now.Zone()
	return -offset
}
