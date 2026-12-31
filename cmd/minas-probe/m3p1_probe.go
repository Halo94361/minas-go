package main

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"minas-go/internal/nas"
)

type m3p1SearchTypeProbe struct {
	Type           string   `json:"type"`
	OK             bool     `json:"ok"`
	Error          string   `json:"error,omitempty"`
	DataKeys       []string `json:"data_keys,omitempty"`
	EntryCount     int      `json:"entry_count"`
	TotalSize      any      `json:"total_size,omitempty"`
	HasToken       bool     `json:"has_token"`
	FirstFileKeys  []string `json:"first_file_keys,omitempty"`
	FirstXAttrKeys []string `json:"first_xattr_keys,omitempty"`
}

type m3p1HistoryProbe struct {
	OK           bool           `json:"ok"`
	Error        string         `json:"error,omitempty"`
	DataKeys     []string       `json:"data_keys,omitempty"`
	HistoryCount int            `json:"history_count,omitempty"`
	HistoryTypes []string       `json:"history_types,omitempty"`
	FilesCount   int            `json:"files_count,omitempty"`
	FirstKeys    []string       `json:"first_keys,omitempty"`
	FirstShape   map[string]any `json:"first_shape,omitempty"`
}

type m3p1SystemProbe struct {
	PowerOK      bool           `json:"power_ok"`
	PowerValue   string         `json:"power_value,omitempty"`
	PowerError   string         `json:"power_error,omitempty"`
	DeviceOK     bool           `json:"device_ok"`
	FanMode      string         `json:"fan_mode,omitempty"`
	FanRPM       string         `json:"fan_rpm,omitempty"`
	UPSStatus    string         `json:"ups_status,omitempty"`
	UPSHealth    string         `json:"ups_health,omitempty"`
	DeviceError  string         `json:"device_error,omitempty"`
	FeatureFlags map[string]any `json:"feature_flags,omitempty"`
}

type m3p1ProbeReport struct {
	SearchTypes   []m3p1SearchTypeProbe `json:"search_types"`
	SearchHistory m3p1HistoryProbe      `json:"search_history"`
	OpenHistory   m3p1HistoryProbe      `json:"open_history"`
	System        m3p1SystemProbe       `json:"system"`
}

func mapFromAny(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func keysOfNested(m map[string]any, key string) []string {
	return sortedKeys(mapFromAny(m[key]))
}

func runM3P1Probe(ctx context.Context, client *nas.Client) *m3p1ProbeReport {
	report := &m3p1ProbeReport{}
	callRead := func(path string, body any, out any) error {
		callCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		return client.DoRead(callCtx, "/cgi-bin/luci/"+path, body, out)
	}

	for _, searchType := range []string{"all", "photo", "video", "document", "audio", "exfile", "favorite"} {
		var raw map[string]any
		err := callRead("filemgr/search", map[string]any{
			"type":         searchType,
			"page":         map[string]any{"size": 3, "token": ""},
			"order":        map[string]any{"basis": "modified_time", "desc": true},
			"show_dotfile": false,
			"options":      map[string]any{"option": []string{}},
		}, &raw)
		item := m3p1SearchTypeProbe{Type: searchType}
		if err != nil {
			item.Error = describeProbeError(err)
		} else {
			item.OK = true
			item.DataKeys = sortedKeys(raw)
			files, _ := raw["files"].([]any)
			item.EntryCount = len(files)
			page := mapFromAny(raw["page"])
			item.TotalSize = page["total_size"]
			token, _ := page["token"].(string)
			item.HasToken = token != ""
			if len(files) > 0 {
				first := mapFromAny(files[0])
				item.FirstFileKeys = sortedKeys(first)
				item.FirstXAttrKeys = keysOfNested(first, "xattr")
			}
		}
		report.SearchTypes = append(report.SearchTypes, item)
	}

	var searchHistory map[string]any
	err := callRead("filemgr/get_search_history", map[string]any{}, &searchHistory)
	report.SearchHistory.OK = err == nil
	if err != nil {
		report.SearchHistory.Error = describeProbeError(err)
	} else {
		report.SearchHistory.DataKeys = sortedKeys(searchHistory)
		history, _ := searchHistory["history"].([]any)
		report.SearchHistory.HistoryCount = len(history)
		typeSet := map[string]bool{}
		for _, item := range history {
			typeSet[fmt.Sprintf("%T", item)] = true
		}
		for t := range typeSet {
			report.SearchHistory.HistoryTypes = append(report.SearchHistory.HistoryTypes, t)
		}
		sort.Strings(report.SearchHistory.HistoryTypes)
	}

	var openHistory map[string]any
	err = callRead("filemgr/get_open_history", map[string]any{}, &openHistory)
	report.OpenHistory.OK = err == nil
	if err != nil {
		report.OpenHistory.Error = describeProbeError(err)
	} else {
		report.OpenHistory.DataKeys = sortedKeys(openHistory)
		files, _ := openHistory["files"].([]any)
		report.OpenHistory.FilesCount = len(files)
		if len(files) > 0 {
			first := mapFromAny(files[0])
			report.OpenHistory.FirstKeys = sortedKeys(first)
			shape := map[string]any{}
			for k, v := range first {
				switch tv := v.(type) {
				case map[string]any:
					shape[k] = "object keys=" + strings.Join(sortedKeys(tv), ",")
				case []any:
					desc := fmt.Sprintf("array[%d]", len(tv))
					if len(tv) > 0 {
						inner := mapFromAny(tv[0])
						if inner != nil {
							desc += " first_keys=" + strings.Join(sortedKeys(inner), ",")
						}
					}
					shape[k] = desc
				default:
					shape[k] = fmt.Sprintf("%T", v)
				}
			}
			report.OpenHistory.FirstShape = shape
		}
	}

	var power map[string]any
	err = callRead("system/get_power_status", map[string]any{}, &power)
	report.System.PowerOK = err == nil
	if err != nil {
		report.System.PowerError = describeProbeError(err)
	} else {
		report.System.PowerValue, _ = power["power"].(string)
	}

	var status nas.DeviceStatus
	err = callRead("system/get_device_status", map[string]any{}, &status)
	report.System.DeviceOK = err == nil
	if err != nil {
		report.System.DeviceError = describeProbeError(err)
	} else {
		report.System.FanMode = status.Fan.Mode
		report.System.FanRPM = status.Fan.RPM
		report.System.UPSStatus = status.UPS.Status
		report.System.UPSHealth = status.UPS.Health
	}

	var feature map[string]any
	if err := callRead("system/get_feature", map[string]any{}, &feature); err == nil {
		flags := map[string]any{}
		if sys := mapFromAny(feature["system"]); sys != nil {
			feats := mapFromAny(sys["features"])
			for _, k := range []string{"device_poweroff", "disable_reboot"} {
				if v, ok := feats[k]; ok {
					flags["system."+k] = v
				}
			}
		}
		if fan := mapFromAny(feature["mifan"]); fan != nil {
			feats := mapFromAny(fan["features"])
			if v, ok := feats["fan_mode"]; ok {
				b, _ := json.Marshal(v)
				flags["mifan.features.fan_mode"] = string(b)
			}
		}
		report.System.FeatureFlags = flags
	}
	return report
}

func printM3P1Probe(r *m3p1ProbeReport) {
	fmt.Println("\n== M3 P1 / M4 只读探测 ==")
	for _, item := range r.SearchTypes {
		fmt.Printf("search type=%-9s ok=%t count=%d total=%v hasToken=%t keys=%v xattr=%v err=%s\n",
			item.Type, item.OK, item.EntryCount, item.TotalSize, item.HasToken, item.FirstFileKeys, item.FirstXAttrKeys, item.Error)
	}
	fmt.Printf("搜索历史: ok=%t keys=%v count=%d types=%v err=%s\n",
		r.SearchHistory.OK, r.SearchHistory.DataKeys, r.SearchHistory.HistoryCount, r.SearchHistory.HistoryTypes, r.SearchHistory.Error)
	fmt.Printf("最近打开: ok=%t keys=%v files=%d firstKeys=%v err=%s\n",
		r.OpenHistory.OK, r.OpenHistory.DataKeys, r.OpenHistory.FilesCount, r.OpenHistory.FirstKeys, r.OpenHistory.Error)
	if r.OpenHistory.FirstShape != nil {
		b, _ := json.Marshal(r.OpenHistory.FirstShape)
		fmt.Printf("最近打开首条结构: %s\n", b)
	}
	fmt.Printf("电源状态: ok=%t power=%q err=%s\n", r.System.PowerOK, r.System.PowerValue, r.System.PowerError)
	fmt.Printf("设备运行: ok=%t fan.mode=%q fan.rpm=%q ups.status=%q ups.health=%q err=%s\n",
		r.System.DeviceOK, r.System.FanMode, r.System.FanRPM, r.System.UPSStatus, r.System.UPSHealth, r.System.DeviceError)
	if r.System.FeatureFlags != nil {
		b, _ := json.Marshal(r.System.FeatureFlags)
		fmt.Printf("能力位摘要: %s\n", b)
	}
}
