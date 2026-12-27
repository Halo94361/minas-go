package nas

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ByteSize 表示以字节为单位的容量字段，兼容字符串与数字形式。
type ByteSize uint64

// UnmarshalJSON 解析容量字段。
func (b *ByteSize) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*b = 0
		return nil
	}
	if data[0] == '"' {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return err
		}
		text = strings.TrimSpace(text)
		if text == "" {
			*b = 0
			return nil
		}
		value, err := strconv.ParseUint(text, 10, 64)
		if err != nil {
			return fmt.Errorf("解析容量字段 %q: %w", text, err)
		}
		*b = ByteSize(value)
		return nil
	}
	var value uint64
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*b = ByteSize(value)
	return nil
}

// StorageInfo 是存储池与磁盘信息。
type StorageInfo struct {
	InternalPool []StoragePoolInfo `json:"internal_pool"`
}

// StoragePoolInfo 描述一个存储池。
type StoragePoolInfo struct {
	DiskNum      int        `json:"disk_num"`
	Disks        []DiskInfo `json:"disks"`
	OtherUsed    ByteSize   `json:"other_used"`
	PersonalUsed ByteSize   `json:"personal_used"`
	PoolID       int        `json:"pool_id"`
	PoolName     string     `json:"pool_name"`
	PoolType     string     `json:"pool_type"`
	Status       string     `json:"status"`
	TotalSize    ByteSize   `json:"total_size"`
	UsedSize     ByteSize   `json:"used_size"`
}

// DiskInfo 描述一块磁盘。
type DiskInfo struct {
	Dev         string   `json:"dev"`
	Health      string   `json:"health"`
	Model       string   `json:"model"`
	RunTime     string   `json:"run_time"`
	Slot        int      `json:"slot"`
	State       string   `json:"state"`
	Temperature string   `json:"temperature"`
	TotalSize   ByteSize `json:"total_size"`
	Type        string   `json:"type"`
	UsedSize    ByteSize `json:"used_size"`
}

// GetStorageInfo 查询存储池与磁盘信息。
func (c *Client) GetStorageInfo(ctx context.Context) (StorageInfo, error) {
	var info StorageInfo
	if err := c.doRead(ctx, "/cgi-bin/luci/storage/get_storage_info", struct{}{}, &info); err != nil {
		return StorageInfo{}, fmt.Errorf("读取存储信息: %w", err)
	}
	return info, nil
}

// CPUStatus 描述设备 CPU 状态。
type CPUStatus struct {
	Temp string `json:"temp"`
	Use  string `json:"use"`
}

// DeviceInfo 描述设备基础信息。
type DeviceInfo struct {
	Model string `json:"model"`
}

// DiskStatus 描述设备状态响应中的磁盘汇总。
type DiskStatus struct {
	TotalSize  ByteSize `json:"totalsize"`
	UsedSize   ByteSize `json:"usedsize"`
	UnusedSize ByteSize `json:"unusedsize"`
	Use        string   `json:"use"`
	Hibernate  string   `json:"hibernate"`
}

// FanStatus 描述风扇状态。
type FanStatus struct {
	Mode string `json:"mode"`
	RPM  string `json:"rpm"`
}

// NetIPv4Status 描述 IPv4 地址配置。
type NetIPv4Status struct {
	Address string `json:"address"`
	Netmask string `json:"netmask"`
	Gateway string `json:"gateway"`
}

// NetStatus 描述网络瞬时速率与地址信息。
type NetStatus struct {
	Download string        `json:"download"`
	Upload   string        `json:"upload"`
	IPv4     NetIPv4Status `json:"ipv4"`
}

// UPSStatus 描述 UPS 状态。
type UPSStatus struct {
	Health string `json:"health"`
	Status string `json:"status"`
}

// DeviceStatus 是设备状态响应。
type DeviceStatus struct {
	CPU        CPUStatus  `json:"cpu"`
	DeviceInfo DeviceInfo `json:"deviceinfo"`
	Disk       DiskStatus `json:"disk"`
	Fan        FanStatus  `json:"fan"`
	Net        NetStatus  `json:"net"`
	UPS        UPSStatus  `json:"ups"`
}

// GetDeviceStatus 查询设备运行状态。
func (c *Client) GetDeviceStatus(ctx context.Context) (DeviceStatus, error) {
	var status DeviceStatus
	if err := c.doRead(ctx, "/cgi-bin/luci/system/get_device_status", struct{}{}, &status); err != nil {
		return DeviceStatus{}, fmt.Errorf("读取设备状态: %w", err)
	}
	return status, nil
}

// SystemVersion 是系统版本响应。
type SystemVersion struct {
	AutoUpgrade bool   `json:"autoupgrade"`
	Channel     string `json:"channel"`
	Version     string `json:"version"`
}

// GetSystemVersion 查询设备系统版本。
func (c *Client) GetSystemVersion(ctx context.Context) (SystemVersion, error) {
	var version SystemVersion
	if err := c.doRead(ctx, "/cgi-bin/luci/system/get_system_version", struct{}{}, &version); err != nil {
		return SystemVersion{}, fmt.Errorf("读取系统版本: %w", err)
	}
	return version, nil
}
