package nas

import (
	"context"
	"fmt"
	"strings"
)

// GetSearchHistory 读取设备保存的搜索关键字历史；空历史时设备返回空 data，统一返回非 nil 切片。
func (c *Client) GetSearchHistory(ctx context.Context) ([]string, error) {
	var resp struct {
		History []string `json:"history"`
	}
	if err := c.DoRead(ctx, "/cgi-bin/luci/filemgr/get_search_history", map[string]any{}, &resp); err != nil {
		return nil, fmt.Errorf("读取搜索历史: %w", err)
	}
	out := make([]string, 0, len(resp.History))
	for _, item := range resp.History {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out, nil
}

// CleanSearchHistory 清空设备保存的全部搜索历史。
func (c *Client) CleanSearchHistory(ctx context.Context) error {
	if err := c.Do(ctx, "/cgi-bin/luci/filemgr/clean_search_history", map[string]any{"clean_all": true}, nil); err != nil {
		return fmt.Errorf("清空搜索历史: %w", err)
	}
	return nil
}

// GetOpenHistory 读取最近打开记录；设备返回扁平的 data.files 数组，不分页。
func (c *Client) GetOpenHistory(ctx context.Context) ([]FileEntry, error) {
	var resp struct {
		Files []FileEntry `json:"files"`
	}
	if err := c.DoRead(ctx, "/cgi-bin/luci/filemgr/get_open_history", map[string]any{}, &resp); err != nil {
		return nil, fmt.Errorf("读取最近打开记录: %w", err)
	}
	if resp.Files == nil {
		resp.Files = []FileEntry{}
	}
	return resp.Files, nil
}

// AddOpenHistory 记录一次文件打开。
func (c *Client) AddOpenHistory(ctx context.Context, filePath string) error {
	trimmed := strings.TrimSpace(filePath)
	if trimmed == "" {
		return fmt.Errorf("最近打开记录路径为空")
	}
	return c.filePathAction(ctx, "/cgi-bin/luci/filemgr/add_open_history", "记录最近打开", []string{trimmed})
}

// DeleteOpenHistory 从最近打开记录中移除指定路径。
func (c *Client) DeleteOpenHistory(ctx context.Context, paths []string) error {
	return c.filePathAction(ctx, "/cgi-bin/luci/filemgr/del_open_history", "删除最近打开记录", paths)
}
