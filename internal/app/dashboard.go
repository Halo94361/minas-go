package app

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"minas-go/internal/config"
	"minas-go/internal/nas"
)

// DashboardSnapshot 是设备概览页使用的数据。
type DashboardSnapshot struct {
	DeviceName     string
	DeviceModel    string
	Host           string
	Version        string
	VersionChannel string
	UpdatedAt      time.Time
	Certificate    CertificateStatus
	Status         DeviceRuntimeStatus
	Storage        StorageSummary
	Network        NetworkSample
}

// CertificateStatus 描述设备证书状态。
type CertificateStatus struct {
	NotAfter      time.Time
	DaysRemaining int
	NeedsRenewal  bool
}

// DeviceRuntimeStatus 描述设备运行状态。
type DeviceRuntimeStatus struct {
	CPUUsePercent       float64
	CPUTemp             string
	FanMode             string
	FanRPM              string
	UPSHealth           string
	UPSStatus           string
	DiskHibernate       string
	DownloadBytesPerSec float64
	UploadBytesPerSec   float64
}

// StorageSummary 汇总存储池与硬盘信息。
type StorageSummary struct {
	Pools       []StoragePool
	Disks       []DiskInfo
	TotalBytes  uint64
	UsedBytes   uint64
	FreeBytes   uint64
	UsedPercent float64
	HealthScore int
}

// StoragePool 描述单个存储池。
type StoragePool struct {
	ID            int
	Name          string
	Type          string
	Status        string
	TotalBytes    uint64
	UsedBytes     uint64
	FreeBytes     uint64
	UsedPercent   float64
	PersonalBytes uint64
	OtherBytes    uint64
}

// DiskInfo 描述单块硬盘。
type DiskInfo struct {
	Slot         int
	Dev          string
	Model        string
	Type         string
	State        string
	Health       string
	TemperatureC int
	TotalBytes   uint64
	UsedBytes    uint64
	UsedPercent  float64
	RunTimeHours uint64
}

// NetworkSample 是一次网络速率采样，同时携带同一次响应中的运行状态。
type NetworkSample struct {
	Time                time.Time
	DownloadBytesPerSec float64
	UploadBytesPerSec   float64
	Runtime             DeviceRuntimeStatus
}

// Snapshot 读取设备概览数据。
func (s *Services) Snapshot(ctx context.Context) (DashboardSnapshot, error) {
	client, device, err := s.clientForDevice()
	if err != nil {
		return DashboardSnapshot{}, err
	}
	callCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	storageInfo, err := client.GetStorageInfo(callCtx)
	if err != nil {
		return DashboardSnapshot{}, err
	}
	status, err := client.GetDeviceStatus(callCtx)
	if err != nil {
		return DashboardSnapshot{}, err
	}
	version, err := client.GetSystemVersion(callCtx)
	if err != nil {
		return DashboardSnapshot{}, err
	}
	now := time.Now()
	return buildSnapshot(device, client.CertificateInfo(), storageInfo, status, version, now), nil
}

// SampleNetwork 读取一次设备网络速率。
func (s *Services) SampleNetwork(ctx context.Context) (NetworkSample, error) {
	client, _, err := s.clientForDevice()
	if err != nil {
		return NetworkSample{}, err
	}
	callCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	status, err := client.GetDeviceStatus(callCtx)
	if err != nil {
		return NetworkSample{}, err
	}
	download := parseRate(status.Net.Download)
	upload := parseRate(status.Net.Upload)
	return NetworkSample{
		Time:                time.Now(),
		DownloadBytesPerSec: download,
		UploadBytesPerSec:   upload,
		Runtime:             buildRuntimeStatus(status, download, upload),
	}, nil
}

func buildRuntimeStatus(status nas.DeviceStatus, downloadRate, uploadRate float64) DeviceRuntimeStatus {
	return DeviceRuntimeStatus{
		CPUUsePercent:       parsePercent(status.CPU.Use),
		CPUTemp:             status.CPU.Temp,
		FanMode:             status.Fan.Mode,
		FanRPM:              status.Fan.RPM,
		UPSHealth:           status.UPS.Health,
		UPSStatus:           status.UPS.Status,
		DiskHibernate:       status.Disk.Hibernate,
		DownloadBytesPerSec: downloadRate,
		UploadBytesPerSec:   uploadRate,
	}
}

func buildSnapshot(device config.Device, cert nas.CertInfo, storageInfo nas.StorageInfo, status nas.DeviceStatus, version nas.SystemVersion, now time.Time) DashboardSnapshot {
	downloadRate := parseRate(status.Net.Download)
	uploadRate := parseRate(status.Net.Upload)
	return DashboardSnapshot{
		DeviceName:     device.Name,
		DeviceModel:    status.DeviceInfo.Model,
		Host:           device.Host,
		Version:        version.Version,
		VersionChannel: version.Channel,
		UpdatedAt:      now,
		Certificate: CertificateStatus{
			NotAfter:      cert.NotAfter,
			DaysRemaining: cert.DaysRemaining(now),
			NeedsRenewal:  cert.NeedsRenewal(now),
		},
		Status:  buildRuntimeStatus(status, downloadRate, uploadRate),
		Storage: buildStorage(storageInfo),
		Network: NetworkSample{
			Time:                now,
			DownloadBytesPerSec: downloadRate,
			UploadBytesPerSec:   uploadRate,
			Runtime:             buildRuntimeStatus(status, downloadRate, uploadRate),
		},
	}
}

func buildStorage(info nas.StorageInfo) StorageSummary {
	summary := StorageSummary{}
	for _, pool := range info.InternalPool {
		total := uint64(pool.TotalSize)
		used := uint64(pool.UsedSize)
		if used > total {
			total = used
		}
		free := total - used
		summary.Pools = append(summary.Pools, StoragePool{
			ID:            pool.PoolID,
			Name:          pool.PoolName,
			Type:          pool.PoolType,
			Status:        pool.Status,
			TotalBytes:    total,
			UsedBytes:     used,
			FreeBytes:     free,
			UsedPercent:   percentOf(used, total),
			PersonalBytes: uint64(pool.PersonalUsed),
			OtherBytes:    uint64(pool.OtherUsed),
		})
		summary.TotalBytes += total
		summary.UsedBytes += used
		summary.FreeBytes += free
		for _, disk := range pool.Disks {
			diskTotal := uint64(disk.TotalSize)
			diskUsed := uint64(disk.UsedSize)
			if diskUsed > diskTotal {
				diskTotal = diskUsed
			}
			summary.Disks = append(summary.Disks, DiskInfo{
				Slot:         disk.Slot,
				Dev:          disk.Dev,
				Model:        disk.Model,
				Type:         disk.Type,
				State:        disk.State,
				Health:       disk.Health,
				TemperatureC: parseTemperature(disk.Temperature),
				TotalBytes:   diskTotal,
				UsedBytes:    diskUsed,
				UsedPercent:  percentOf(diskUsed, diskTotal),
				RunTimeHours: parseUint(disk.RunTime),
			})
		}
	}
	summary.UsedPercent = percentOf(summary.UsedBytes, summary.TotalBytes)
	sort.Slice(summary.Disks, func(i, j int) bool {
		return summary.Disks[i].Slot < summary.Disks[j].Slot
	})
	summary.HealthScore = diskHealthScore(summary.Disks)
	return summary
}

func diskHealthScore(disks []DiskInfo) int {
	if len(disks) == 0 {
		return 0
	}
	score := 100
	for _, disk := range disks {
		health := strings.ToLower(strings.TrimSpace(disk.Health))
		switch {
		case health == "" || health == "normal" || health == "good" || health == "healthy":
		case strings.Contains(health, "warn") || strings.Contains(health, "atten"):
			score -= 30
		default:
			score -= 60
		}
		switch {
		case disk.TemperatureC >= 55:
			score -= 20
		case disk.TemperatureC >= 50:
			score -= 10
		case disk.TemperatureC >= 45:
			score -= 5
		}
	}
	if score < 0 {
		return 0
	}
	if score > 100 {
		return 100
	}
	return score
}

func percentOf(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return float64(used) / float64(total) * 100
}

func parseRate(text string) float64 {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return 0
	}
	if strings.HasSuffix(strings.ToLower(trimmed), "/s") {
		trimmed = strings.TrimSpace(trimmed[:len(trimmed)-2])
	}
	fields := strings.Fields(trimmed)
	if len(fields) < 2 {
		return 0
	}
	value, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || value < 0 {
		return 0
	}
	unit := strings.ToUpper(strings.Join(fields[1:], ""))
	multipliers := map[string]float64{
		"B":    1,
		"BYTE": 1,
		"KB":   1024,
		"KIB":  1024,
		"MB":   1024 * 1024,
		"MIB":  1024 * 1024,
		"GB":   1024 * 1024 * 1024,
		"GIB":  1024 * 1024 * 1024,
		"TB":   1024 * 1024 * 1024 * 1024,
		"TIB":  1024 * 1024 * 1024 * 1024,
	}
	multiplier, ok := multipliers[unit]
	if !ok {
		return 0
	}
	return value * multiplier
}

func parsePercent(text string) float64 {
	trimmed := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text), "%"))
	if trimmed == "" {
		return 0
	}
	value, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || value < 0 {
		return 0
	}
	return value
}

func parseTemperature(text string) int {
	trimmed := strings.TrimSpace(text)
	trimmed = strings.TrimSuffix(trimmed, "℃")
	trimmed = strings.TrimSuffix(trimmed, "°C")
	trimmed = strings.TrimSuffix(trimmed, "C")
	trimmed = strings.TrimSpace(trimmed)
	value, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0
	}
	return value
}

func parseUint(text string) uint64 {
	value, err := strconv.ParseUint(strings.TrimSpace(text), 10, 64)
	if err != nil {
		return 0
	}
	return value
}
