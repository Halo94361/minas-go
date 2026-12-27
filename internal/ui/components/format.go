package components

import (
	"fmt"
	"math"
	"strconv"
)

// FormatBytes 把字节数格式化为 1000 进制的容量文本。
func FormatBytes(bytes uint64) string {
	units := []string{"B", "KB", "MB", "GB", "TB", "PB"}
	value := float64(bytes)
	index := 0
	for value >= 1000 && index < len(units)-1 {
		value /= 1000
		index++
	}
	if index == 0 {
		return fmt.Sprintf("%.0f %s", value, units[index])
	}
	return fmt.Sprintf("%.2f %s", value, units[index])
}

// FormatRate 把每秒字节数格式化为速率文本。
func FormatRate(bytesPerSec float64) string {
	if math.IsNaN(bytesPerSec) || math.IsInf(bytesPerSec, 0) || bytesPerSec < 0 {
		bytesPerSec = 0
	}
	units := []string{"B/s", "KB/s", "MB/s", "GB/s", "TB/s"}
	value := bytesPerSec
	index := 0
	for value >= 1000 && index < len(units)-1 {
		value /= 1000
		index++
	}
	if index == 0 {
		return fmt.Sprintf("%.0f %s", value, units[index])
	}
	if value >= 100 {
		return fmt.Sprintf("%.0f %s", value, units[index])
	}
	return fmt.Sprintf("%.1f %s", value, units[index])
}

// FormatPercent 把百分比格式化为一位小数。
func FormatPercent(value float64) string {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		value = 0
	}
	return fmt.Sprintf("%.1f%%", value)
}

// FormatHours 把小时数格式化为带千分位逗号的文本。
func FormatHours(hours uint64) string {
	digits := strconv.FormatUint(hours, 10)
	if len(digits) <= 3 {
		return digits
	}
	var out []byte
	first := len(digits) % 3
	if first > 0 {
		out = append(out, digits[:first]...)
	}
	for i := first; i < len(digits); i += 3 {
		if len(out) > 0 {
			out = append(out, ',')
		}
		out = append(out, digits[i:i+3]...)
	}
	return string(out)
}
