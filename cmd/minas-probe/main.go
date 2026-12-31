// Command minas-probe 验证设备局域网连通性并输出脱敏摘要。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"minas-go/internal/config"
	"minas-go/internal/nas"
)

type certReport struct {
	UID           string `json:"uid"`
	DID           string `json:"did"`
	ServerName    string `json:"server_name"`
	NotAfter      string `json:"not_after"`
	DaysRemaining int    `json:"days_remaining"`
	NeedsRenewal  bool   `json:"needs_renewal"`
}

type poolReport struct {
	OK             bool   `json:"ok"`
	WebDAVCredsSet bool   `json:"webdav_credentials_present"`
	AliasRoot      string `json:"alias_root,omitempty"`
	Error          string `json:"error,omitempty"`
}

type timelineReport struct {
	OK        bool   `json:"ok"`
	Days      int    `json:"days"`
	Photos    int    `json:"photos"`
	FirstDate string `json:"first_date,omitempty"`
	LastDate  string `json:"last_date,omitempty"`
	Error     string `json:"error,omitempty"`
}

type probeReport struct {
	ConfigPath string            `json:"config_path"`
	Saved      bool              `json:"saved"`
	DeviceName string            `json:"device_name"`
	Host       string            `json:"host"`
	LuCIPort   int               `json:"luci_port"`
	Resolved   []string          `json:"resolved"`
	Cert       certReport        `json:"cert"`
	Pool       poolReport        `json:"pool"`
	Timeline   timelineReport    `json:"timeline"`
	AlbumProbe *albumProbeReport `json:"album_probe,omitempty"`
	VideoProbe *videoProbeReport `json:"video_probe,omitempty"`
	FileProbe  *fileProbeReport  `json:"file_probe,omitempty"`
	M3P1Probe  *m3p1ProbeReport  `json:"m3p1_probe,omitempty"`
}

func main() {
	os.Exit(run())
}

func run() int {
	configFlag := flag.String("config", "", "配置文件路径，默认使用可执行文件同级的 config.json")
	host := flag.String("host", "", "设备局域网地址，覆盖配置文件")
	name := flag.String("name", "", "设备名称，默认使用设备地址")
	luciPort := flag.Int("luci-port", 0, "LuCI 端口，默认 443")
	webdavPort := flag.Int("webdav-port", 0, "WebDAV 端口，默认 5000")
	certDir := flag.String("cert-dir", "", "证书目录，默认使用官方客户端目录")
	certUID := flag.String("cert-uid", "", "指定证书 UID")
	certDID := flag.String("cert-did", "", "指定证书 DID")
	save := flag.Bool("save", false, "将当前设备配置保存到配置文件")
	timeout := flag.Duration("timeout", 0, "单次请求超时，默认使用接口超时策略")
	jsonOutput := flag.Bool("json", false, "以 JSON 输出摘要")
	albumProbeFlag := flag.Bool("album-probe", false, "额外执行相册、缩略图、WebDAV 原图与 SMB 只读探测")
	periodProbeFlag := flag.Bool("period-probe", false, "只读探测 member_timeline 不同 period 粒度")
	videoProbeFlag := flag.Bool("video-probe", false, "额外执行视频列表与 WebDAV Range 只读探测")
	fileProbeFlag := flag.Bool("file-probe", false, "额外执行文件管理目录、详情、回收站与任务只读探测")
	m3p1ProbeFlag := flag.Bool("m3p1-probe", false, "额外执行 M3 P1/M4 搜索、历史、收藏与系统状态只读探测")
	flag.Parse()

	paths, err := config.PortablePaths()
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		return 1
	}
	configPath := paths.ConfigFile
	if *configFlag != "" {
		abs, err := filepath.Abs(*configFlag)
		if err != nil {
			fmt.Fprintln(os.Stderr, "错误:", err)
			return 1
		}
		configPath = abs
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		return 1
	}

	var device config.Device
	if *host != "" {
		device = config.Device{
			Name:       *name,
			Host:       *host,
			LuCIPort:   *luciPort,
			WebDAVPort: *webdavPort,
			CertDir:    *certDir,
			CertUID:    *certUID,
			CertDID:    *certDID,
		}.Normalized()
		if err := device.Validate(); err != nil {
			fmt.Fprintln(os.Stderr, "错误:", err)
			return 1
		}
	} else {
		device, err = cfg.ActiveDevice()
		if err != nil {
			fmt.Fprintf(os.Stderr, "错误: %v；使用 -host 指定设备地址\n", err)
			return 1
		}
		if *name != "" {
			device.Name = *name
		}
		if *luciPort != 0 {
			device.LuCIPort = *luciPort
		}
		if *webdavPort != 0 {
			device.WebDAVPort = *webdavPort
		}
		if *certDir != "" {
			device.CertDir = *certDir
		}
		if *certUID != "" {
			device.CertUID = *certUID
		}
		if *certDID != "" {
			device.CertDID = *certDID
		}
		device = device.Normalized()
		if err := device.Validate(); err != nil {
			fmt.Fprintln(os.Stderr, "错误:", err)
			return 1
		}
	}

	saved := false
	if *save {
		cfg.UpsertDevice(device)
		if err := cfg.SetActive(device.Name); err != nil {
			fmt.Fprintln(os.Stderr, "错误:", err)
			return 1
		}
		if err := config.Save(configPath, cfg); err != nil {
			fmt.Fprintln(os.Stderr, "错误:", err)
			return 1
		}
		saved = true
	}

	effectiveCertDir := device.CertDir
	if effectiveCertDir == "" {
		effectiveCertDir = config.DefaultCertDir()
	}
	client, err := nas.NewClient(nas.ClientOptions{
		Host:        device.Host,
		LuCIPort:    device.LuCIPort,
		WebDAVPort:  device.WebDAVPort,
		CertOptions: nas.CertOptions{Dir: effectiveCertDir, UID: device.CertUID, DID: device.CertDID},
		Timeout:     *timeout,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		return 1
	}
	now := time.Now()
	certInfo := client.CertificateInfo()
	report := probeReport{
		ConfigPath: configPath,
		Saved:      saved,
		DeviceName: device.Name,
		Host:       device.Host,
		LuCIPort:   device.LuCIPort,
		Resolved:   client.ResolvedAddresses(),
		Cert: certReport{
			UID:           certInfo.UID,
			DID:           certInfo.DID,
			ServerName:    certInfo.ServerName,
			NotAfter:      certInfo.NotAfter.Format(time.RFC3339),
			DaysRemaining: certInfo.DaysRemaining(now),
			NeedsRenewal:  certInfo.NeedsRenewal(now),
		},
	}
	overallTimeout := 45 * time.Second
	if *albumProbeFlag || *videoProbeFlag || *periodProbeFlag || *fileProbeFlag || *m3p1ProbeFlag {
		overallTimeout = 120 * time.Second
	}
	if *timeout > 0 && *timeout*3 > overallTimeout {
		overallTimeout = *timeout * 3
	}
	ctx, cancel := context.WithTimeout(context.Background(), overallTimeout)
	defer cancel()
	pool, poolErr := client.GetPoolInfo(ctx)
	if poolErr != nil {
		report.Pool.Error = poolErr.Error()
	} else {
		report.Pool.OK = true
		report.Pool.AliasRoot = pool.WebDAV.AliasRoot
		report.Pool.WebDAVCredsSet = pool.WebDAV.Username != "" && pool.WebDAV.Password != ""
	}
	timeline, timelineErr := client.GetMemberTimeline(ctx, nas.TimelineRequest{
		UUID:     "1",
		Period:   "day",
		Timezone: nas.LocalTimezoneSeconds(now),
	})
	if timelineErr != nil {
		report.Timeline.Error = timelineErr.Error()
	} else {
		report.Timeline.OK = true
		report.Timeline.Days = len(timeline.Timeline)
		for _, entry := range timeline.Timeline {
			report.Timeline.Photos += entry.N
		}
		if len(timeline.Timeline) > 0 {
			report.Timeline.FirstDate = timeline.Timeline[0].Date()
			report.Timeline.LastDate = timeline.Timeline[len(timeline.Timeline)-1].Date()
		}
	}
	var albumReport *albumProbeReport
	if *albumProbeFlag {
		albumReport = runAlbumProbe(ctx, client, pool, poolErr == nil, timeline, timelineErr == nil)
		report.AlbumProbe = albumReport
	}
	var videoReport *videoProbeReport
	if *periodProbeFlag {
		runPeriodProbe(ctx, client)
		runRangeProbe(ctx, client)
	}
	if *videoProbeFlag {
		videoReport = runVideoProbe(ctx, client)
		report.VideoProbe = videoReport
	}
	var fileReport *fileProbeReport
	if *fileProbeFlag {
		fileReport = runFileProbe(ctx, client)
		report.FileProbe = fileReport
	}
	var m3p1Report *m3p1ProbeReport
	if *m3p1ProbeFlag {
		m3p1Report = runM3P1Probe(ctx, client)
		report.M3P1Probe = m3p1Report
	}
	if *jsonOutput {
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			fmt.Fprintln(os.Stderr, "错误:", err)
			return 1
		}
		fmt.Println(string(data))
	} else {
		printReport(report)
		if albumReport != nil {
			printAlbumProbe(albumReport)
		}
		if videoReport != nil {
			printVideoProbe(videoReport)
		}
		if fileReport != nil {
			printFileProbe(fileReport)
		}
		if m3p1Report != nil {
			printM3P1Probe(m3p1Report)
		}
	}
	if poolErr != nil || timelineErr != nil {
		return 1
	}
	return 0
}

func printReport(report probeReport) {
	fmt.Printf("配置文件: %s\n", report.ConfigPath)
	if report.Saved {
		fmt.Println("配置保存: 已保存")
	}
	fmt.Printf("设备: %s (%s:%d)\n", report.DeviceName, report.Host, report.LuCIPort)
	fmt.Printf("解析地址: %v\n", report.Resolved)
	fmt.Printf("证书: UID=%s DID=%s 服务端CN=%s 到期=%s 剩余=%d天 续签提示=%t\n",
		report.Cert.UID, report.Cert.DID, report.Cert.ServerName, report.Cert.NotAfter,
		report.Cert.DaysRemaining, report.Cert.NeedsRenewal)
	if report.Pool.OK {
		fmt.Printf("存储池接口: 成功 WebDAV凭据=%t 根路径=%s\n", report.Pool.WebDAVCredsSet, report.Pool.AliasRoot)
	} else {
		fmt.Printf("存储池接口: 失败 %s\n", report.Pool.Error)
	}
	if report.Timeline.OK {
		fmt.Printf("相册时间线: 成功 天数=%d 照片=%d 日期=%s..%s\n",
			report.Timeline.Days, report.Timeline.Photos, report.Timeline.FirstDate, report.Timeline.LastDate)
	} else {
		fmt.Printf("相册时间线: 失败 %s\n", report.Timeline.Error)
	}
}
