package app

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"

	"minas-go/internal/nas"
)

// SambaAccountSummary 描述一个 SMB 账号的开启状态与共享目录。
type SambaAccountSummary struct {
	Username string
	Dirs     []string
	Enabled  bool
}

// AccessInfo 是概览页局域网快捷访问卡片所需的信息。
type AccessInfo struct {
	LANIP          string
	DeviceName     string
	SMBUncPath     string
	SMBError       string
	SambaAccounts  []SambaAccountSummary
	WebDAVURL      string
	WebDAVUsername string
	WebDAVPassword string
	WebDAVError    string
}

// AccessService 提供局域网访问信息与打开 SMB 共享入口的能力。
type AccessService interface {
	AccessInfo(ctx context.Context) (AccessInfo, error)
	OpenSMB(ctx context.Context) error
}

var startExplorer = func(path string) error {
	cmd := exec.Command("explorer.exe", path)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// AccessInfo 聚合设备内网 IP、SMB 状态与 WebDAV 凭据。
// SMB 与 WebDAV 子项各自容错，单项失败写入对应 Error 字段而不拖垮整张卡片。
func (s *Services) AccessInfo(ctx context.Context) (AccessInfo, error) {
	client, device, err := s.clientForDevice()
	if err != nil {
		return AccessInfo{}, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	info := AccessInfo{}
	deviceName := device.Name

	if status, stErr := client.GetDeviceStatus(ctx); stErr == nil {
		info.LANIP = strings.TrimSpace(status.Net.IPv4.Address)
	}
	if info.LANIP == "" {
		info.LANIP = strings.TrimSpace(device.Host)
	}
	if ip := net.ParseIP(info.LANIP); ip != nil && !nas.IsLANIP(ip) {
		info.LANIP = ""
	}
	info.SMBUncPath = "\\\\" + info.LANIP

	pool, poolErr := client.GetPoolInfo(ctx)
	aliasRoot := ""
	if poolErr != nil {
		info.WebDAVError = poolErr.Error()
	} else {
		wd := pool.WebDAV
		aliasRoot = strings.TrimRight(wd.AliasRoot, "/")
		port := wd.Port
		if port <= 0 {
			port = device.WebDAVPort
		}
		if port <= 0 {
			port = 5000
		}
		hostForURL := info.LANIP
		if hostForURL == "" {
			hostForURL = device.Host
		}
		info.WebDAVURL = "https://" + net.JoinHostPort(hostForURL, strconv.Itoa(port)) + "/"
		info.WebDAVUsername = wd.Username
		info.WebDAVPassword = wd.Password
	}

	smbOK := true
	smbInfo, smbErr := client.GetSambaInfo(ctx)
	if smbErr != nil {
		smbOK = false
		info.SMBError = smbErr.Error()
	} else if smbInfo.Name != "" {
		deviceName = smbInfo.Name
		if info.SMBUncPath == "" || info.LANIP == "" {
			info.SMBUncPath = "\\\\" + smbInfo.IP
		}
	}
	accounts, acctErr := client.GetSambaAccounts(ctx)
	if acctErr != nil {
		smbOK = false
		if info.SMBError != "" {
			info.SMBError += "；" + acctErr.Error()
		} else {
			info.SMBError = acctErr.Error()
		}
	}
	info.DeviceName = deviceName
	if smbOK {
		info.SMBError = ""
	}
	for _, a := range accounts {
		summary := SambaAccountSummary{
			Username: a.Username,
			Enabled:  a.Enabled(),
		}
		for _, dir := range a.ShareDirs {
			clean := strings.TrimSpace(dir)
			if aliasRoot != "" && strings.HasPrefix(clean, aliasRoot+"/") {
				clean = strings.TrimPrefix(clean, aliasRoot)
			}
			if clean != "" {
				summary.Dirs = append(summary.Dirs, clean)
			}
		}
		info.SambaAccounts = append(info.SambaAccounts, summary)
	}
	return info, nil
}

// OpenSMB 通过 Windows 资源管理器打开设备 SMB 根路径。
// 地址只取后端计算出的内网 IPv4 或校验过的局域网地址。
func (s *Services) OpenSMB(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := s.AccessInfo(ctx)
	if err != nil {
		return err
	}
	unc, err := validateSMBUNC(info.SMBUncPath)
	if err != nil {
		return wrapAppError(err, "ACCESS_SMB", "内网 SMB 地址未通过局域网校验")
	}
	if err := startExplorer(unc); err != nil {
		return wrapAppError(err, "ACCESS_SMB", "打开资源管理器失败")
	}
	return nil
}

func validateSMBUNC(unc string) (string, error) {
	trimmed := strings.TrimSpace(unc)
	if !strings.HasPrefix(trimmed, `\\`) {
		return "", fmt.Errorf("SMB 路径需要以双反斜杠开头: %q", trimmed)
	}
	rest := strings.TrimPrefix(trimmed, `\\`)
	if rest == "" || strings.ContainsAny(rest, "\\/ \"") || strings.Contains(rest, "..") {
		return "", fmt.Errorf("SMB 共享主机部分格式无效: %q", rest)
	}
	ip := net.ParseIP(rest)
	if ip == nil || !nas.IsLANIP(ip) {
		return "", fmt.Errorf("SMB 主机需要是局域网 IP 字面量: %q", rest)
	}
	return `\\` + ip.String(), nil
}
