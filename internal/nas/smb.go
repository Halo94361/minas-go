package nas

import (
	"context"
	"fmt"
	"strings"
)

// SambaInfo 是 netshare/get_samba_info 返回的 SMB 基础信息。
type SambaInfo struct {
	SMBv1 bool   `json:"SMBv1"`
	IP    string `json:"ip"`
	Name  string `json:"name"`
}

// SambaAccount 是 netshare/get_samba_account 中单个账号的公开信息。
// 密码字段不解析也不保留。
type SambaAccount struct {
	ID        FlexString `json:"id"`
	Username  string     `json:"username"`
	ShareDirs []string   `json:"share_dir"`
	Status    FlexString `json:"status"`
}

// Enabled 报告该 SMB 账号是否已开启共享。
func (a SambaAccount) Enabled() bool {
	s := strings.ToLower(strings.TrimSpace(a.Status.String()))
	return s == "1" || s == "true"
}

// GetSambaInfo 查询 SMB 兼容模式、局域网地址与设备名。
func (c *Client) GetSambaInfo(ctx context.Context) (SambaInfo, error) {
	var info SambaInfo
	if err := c.doRead(ctx, "/cgi-bin/luci/netshare/get_samba_info", struct{}{}, &info); err != nil {
		return SambaInfo{}, fmt.Errorf("读取 SMB 信息: %w", err)
	}
	return info, nil
}

// GetSambaAccounts 查询 SMB 账号及其共享目录与开启状态。
func (c *Client) GetSambaAccounts(ctx context.Context) ([]SambaAccount, error) {
	var data struct {
		Account []SambaAccount `json:"account"`
	}
	if err := c.doRead(ctx, "/cgi-bin/luci/netshare/get_samba_account", struct{}{}, &data); err != nil {
		return nil, fmt.Errorf("读取 SMB 账号: %w", err)
	}
	return data.Account, nil
}
