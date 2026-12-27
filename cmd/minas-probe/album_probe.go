package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"minas-go/internal/nas"
)

type thumbProbeItem struct {
	Quality string `json:"quality"`
	OK      bool   `json:"ok"`
	Bytes   int    `json:"bytes"`
	Format  string `json:"format,omitempty"`
	Width   int    `json:"width,omitempty"`
	Height  int    `json:"height,omitempty"`
	Millis  int64  `json:"millis"`
	Error   string `json:"error,omitempty"`
}

type webdavProbeItem struct {
	Candidate     string `json:"candidate"`
	OK            bool   `json:"ok"`
	Bytes         int    `json:"bytes"`
	ContentLength int64  `json:"content_length"`
	ContentType   string `json:"content_type,omitempty"`
	Kind          string `json:"kind,omitempty"`
	Width         int    `json:"width,omitempty"`
	Height        int    `json:"height,omitempty"`
	Millis        int64  `json:"millis"`
	Error         string `json:"error,omitempty"`
}

type albumProbeReport struct {
	PoolKeys            []string          `json:"pool_keys,omitempty"`
	WebDAVInfo          map[string]any    `json:"webdav_info,omitempty"`
	InternalPoolSample  map[string]any    `json:"internal_pool_sample,omitempty"`
	TimelineTSample     string            `json:"timeline_t_sample,omitempty"`
	TimelineATypeSample string            `json:"timeline_a_sample,omitempty"`
	ListMemberKeys      []string          `json:"list_member_keys,omitempty"`
	ListMemberErr       string            `json:"list_member_err,omitempty"`
	PhotosReturned      int               `json:"photos_returned"`
	PhotoSample         map[string]any    `json:"photo_sample,omitempty"`
	ExpectedDate        string            `json:"expected_date,omitempty"`
	PhotoDates          []string          `json:"photo_dates,omitempty"`
	ListPhotoNote       string            `json:"list_photo_note,omitempty"`
	InfoPhotoNote       string            `json:"info_photo_note,omitempty"`
	Thumbnails          []thumbProbeItem  `json:"thumbnails,omitempty"`
	WebDAVTests         []webdavProbeItem `json:"webdav_tests,omitempty"`
	SambaInfo           map[string]any    `json:"samba_info,omitempty"`
	SambaInfoErr        string            `json:"samba_info_err,omitempty"`
	SambaAccounts       any               `json:"samba_accounts,omitempty"`
	SambaAccountsErr    string            `json:"samba_accounts_err,omitempty"`
	IPv4Address         string            `json:"ipv4_address,omitempty"`
}

func runAlbumProbe(ctx context.Context, client *nas.Client, pool nas.PoolInfo, poolOK bool, timeline nas.MemberTimeline, timelineOK bool) *albumProbeReport {
	report := &albumProbeReport{}
	status, statusErr := client.GetDeviceStatus(ctx)
	if statusErr == nil {
		report.IPv4Address = status.Net.IPv4.Address
	}

	poolRaw := map[string]any{}
	if err := client.DoRead(ctx, "/cgi-bin/luci/filemgr/get_pool_info", struct{}{}, &poolRaw); err == nil {
		report.PoolKeys = sortedKeys(poolRaw)
		if wd, ok := poolRaw["webDAV"].(map[string]any); ok {
			report.WebDAVInfo = summarizeMap(wd)
		}
		if pools, ok := poolRaw["internal_pool"].([]any); ok && len(pools) > 0 {
			if first, ok := pools[0].(map[string]any); ok {
				report.InternalPoolSample = summarizeMap(first)
			}
		}
	}

	var samplePath string
	var sampleSize uint64
	if timelineOK && len(timeline.Timeline) > 0 {
		firstDay := timeline.Timeline[0]
		report.TimelineTSample = firstDay.Date()
		report.TimelineATypeSample = truncateString(string(firstDay.A), 120)
		startSec, parseErr := strconv.ParseInt(strings.TrimSpace(firstDay.Date()), 10, 64)
		if parseErr == nil {
			loc := time.Local
			if startSec > 1e12 {
				startSec = startSec / 1000
			}
			tDay := time.Unix(startSec, 0).In(loc)
			endOfDay := time.Date(tDay.Year(), tDay.Month(), tDay.Day(), 23, 59, 59, 999000000, loc)
			offset := strconv.FormatInt(endOfDay.UnixMilli(), 10) + "999"
			report.ExpectedDate = tDay.Format("2006-01-02")
			count := firstDay.N
			if count <= 0 || count > 50 {
				count = 50
			}
			reqBody := map[string]any{"uuid": "1", "offset": offset, "count": count}
			listData := map[string]any{}
			if err := client.DoRead(ctx, "/cgi-bin/luci/album/list_member", reqBody, &listData); err != nil {
				report.ListMemberErr = err.Error()
			} else {
				report.ListMemberKeys = sortedKeys(listData)
				photos, _ := listData["photos"].([]any)
				report.PhotosReturned = len(photos)
				var times []string
				for i, item := range photos {
					m, ok := item.(map[string]any)
					if !ok {
						continue
					}
					if i == 0 {
						report.PhotoSample = summarizeMap(m)
					}
					if p, ok := m["path"].(string); ok && p != "" && !nas.IsVideoPath(p) {
						if samplePath == "" {
							samplePath = p
							sampleSize = uint64FromAny(m["size"])
						}
					}
					if i < 5 {
						times = append(times, summarizePhotoTimes(m))
					}
				}
				report.PhotoDates = times
			}
			lpData := map[string]any{}
			if err := client.DoRead(ctx, "/cgi-bin/luci/album/list_photo", reqBody, &lpData); err != nil {
				report.ListPhotoNote = "error: " + err.Error()
			} else {
				report.ListPhotoNote = "ok keys=" + strings.Join(sortedKeys(lpData), ",")
			}
		}
	}

	if samplePath != "" {
		infoData := map[string]any{}
		if err := client.DoRead(ctx, "/cgi-bin/luci/album/info_photo", map[string]any{"uuid": "1", "photos": []map[string]any{{"path": samplePath}}}, &infoData); err != nil {
			report.InfoPhotoNote = "error: " + err.Error()
		} else {
			keys := sortedKeys(infoData)
			report.InfoPhotoNote = "ok keys=" + strings.Join(keys, ",")
			if photos, ok := infoData["photos"].([]any); ok && len(photos) > 0 {
				if m, ok := photos[0].(map[string]any); ok {
					report.InfoPhotoNote += " first=" + compactJSON(summarizeMap(m))
				}
			} else {
				report.InfoPhotoNote += " data=" + compactJSON(summarizeMap(infoData))
			}
		}

		for _, q := range []string{nas.QualitySmall, nas.QualityMedium, nas.QualityBig, nas.QualityPreview} {
			item := thumbProbeItem{Quality: q}
			start := time.Now()
			data, err := client.GetThumbnail(ctx, samplePath, q)
			item.Millis = time.Since(start).Milliseconds()
			if err != nil {
				item.Error = err.Error()
			} else {
				item.OK = true
				item.Bytes = len(data)
				cfg, format, decErr := image.DecodeConfig(bytes.NewReader(data))
				if decErr == nil {
					item.Format = format
					item.Width = cfg.Width
					item.Height = cfg.Height
				}
			}
			report.Thumbnails = append(report.Thumbnails, item)
		}

		if poolOK && pool.WebDAV.Username != "" {
			maxBytes := int64(32 << 20)
			if sampleSize > 0 && sampleSize < 64<<20 {
				maxBytes = int64(sampleSize) + 1024
			}
			aliasRoot := strings.TrimRight(pool.WebDAV.AliasRoot, "/")
			trimmedPath := strings.TrimPrefix(samplePath, "/")
			candidates := []string{
				nas.EncodeWebDAVPath(samplePath),
				"/" + url.PathEscape(trimmedPath),
			}
			if aliasRoot != "" && aliasRoot != "/" {
				candidates = append(candidates, nas.EncodeWebDAVPath(strings.TrimPrefix(samplePath, aliasRoot)))
			}
			seen := map[string]bool{}
			for _, cand := range candidates {
				if cand == "" || seen[cand] {
					continue
				}
				seen[cand] = true
				item := webdavProbeItem{Candidate: redactPathForReport(cand)}
				start := time.Now()
				data, ctype, clen, err := client.WebDAVGet(ctx, pool.WebDAV, cand, maxBytes)
				item.Millis = time.Since(start).Milliseconds()
				item.ContentLength = clen
				item.ContentType = ctype
				if err != nil {
					item.Error = err.Error()
				} else {
					item.Bytes = len(data)
					item.Kind = nas.SniffImageKind(data)
					if item.Kind != "" {
						item.OK = true
						if cfg, _, decErr := image.DecodeConfig(bytes.NewReader(data)); decErr == nil {
							item.Width = cfg.Width
							item.Height = cfg.Height
						}
					}
				}
				report.WebDAVTests = append(report.WebDAVTests, item)
				if item.OK {
					break
				}
			}
		}
	}

	smbInfo := map[string]any{}
	if err := client.DoRead(ctx, "/cgi-bin/luci/netshare/get_samba_info", struct{}{}, &smbInfo); err != nil {
		report.SambaInfoErr = err.Error()
	} else {
		report.SambaInfo = summarizeMap(smbInfo)
	}
	smbAccounts := any(nil)
	if err := client.DoRead(ctx, "/cgi-bin/luci/netshare/get_samba_account", struct{}{}, &smbAccounts); err != nil {
		report.SambaAccountsErr = err.Error()
	} else {
		report.SambaAccounts = redactValue(smbAccounts)
	}

	return report
}

func printAlbumProbe(report *albumProbeReport) {
	fmt.Println("======== 相册与访问只读探测 ========")
	fmt.Printf("内网 IPv4: %s\n", report.IPv4Address)
	fmt.Printf("get_pool_info 顶层键: %v\n", report.PoolKeys)
	fmt.Printf("webDAV 字段: %s\n", compactJSON(report.WebDAVInfo))
	fmt.Printf("internal_pool[0] 摘要: %s\n", compactJSON(report.InternalPoolSample))
	fmt.Printf("timeline[0] t=%s a=%s\n", report.TimelineTSample, report.TimelineATypeSample)
	if report.ListMemberErr != "" {
		fmt.Printf("list_member 失败: %s\n", report.ListMemberErr)
	} else {
		fmt.Printf("list_member 返回键: %v，本次取到照片 %d 张（期望日期 %s）\n", report.ListMemberKeys, report.PhotosReturned, report.ExpectedDate)
		fmt.Printf("photo[0] 字段: %s\n", compactJSON(report.PhotoSample))
		for _, line := range report.PhotoDates {
			fmt.Printf("  时间字段核对: %s\n", line)
		}
	}
	fmt.Printf("list_photo 对比: %s\n", report.ListPhotoNote)
	fmt.Printf("info_photo: %s\n", report.InfoPhotoNote)
	for _, th := range report.Thumbnails {
		if th.OK {
			fmt.Printf("缩略图 %-7s: OK %d 字节 %s %dx%d 耗时 %dms\n", th.Quality, th.Bytes, th.Format, th.Width, th.Height, th.Millis)
		} else {
			fmt.Printf("缩略图 %-7s: 失败 %s 耗时 %dms\n", th.Quality, th.Error, th.Millis)
		}
	}
	for _, w := range report.WebDAVTests {
		if w.OK {
			fmt.Printf("WebDAV 候选 %s: OK %d 字节 Content-Length=%d kind=%s %dx%d 耗时 %dms\n", w.Candidate, w.Bytes, w.ContentLength, w.Kind, w.Width, w.Height, w.Millis)
		} else {
			fmt.Printf("WebDAV 候选 %s: 未通过 (bytes=%d Content-Length=%d kind=%s) %s 耗时 %dms\n", w.Candidate, w.Bytes, w.ContentLength, w.Kind, w.Error, w.Millis)
		}
	}
	if report.SambaInfoErr != "" {
		fmt.Printf("get_samba_info 失败: %s\n", report.SambaInfoErr)
	} else {
		fmt.Printf("get_samba_info: %s\n", compactJSON(report.SambaInfo))
	}
	if report.SambaAccountsErr != "" {
		fmt.Printf("get_samba_account 失败: %s\n", report.SambaAccountsErr)
	} else {
		fmt.Printf("get_samba_account: %s\n", compactJSON(report.SambaAccounts))
	}
}

func redactPathForReport(escapedPath string) string {
	if len(escapedPath) <= 24 {
		return escapedPath
	}
	return escapedPath[:12] + "..." + escapedPath[len(escapedPath)-12:] + fmt.Sprintf("(len=%d)", len(escapedPath))
}

func summarizePhotoTimes(m map[string]any) string {
	var parts []string
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		lk := strings.ToLower(k)
		if !strings.Contains(lk, "time") && !strings.Contains(lk, "date") && !strings.Contains(lk, "mtime") {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s=%v", k, m[k]))
	}
	return strings.Join(parts, " ")
}

func summarizeMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		lk := strings.ToLower(k)
		if strings.Contains(lk, "password") || strings.Contains(lk, "token") {
			out[k] = "<redacted>"
			continue
		}
		switch val := v.(type) {
		case string:
			out[k] = truncateString(val, 200)
		case []any:
			out[k] = fmt.Sprintf("[list len=%d]", len(val))
		case map[string]any:
			out[k] = fmt.Sprintf("{map keys=%s}", strings.Join(sortedKeys(val), ","))
		default:
			out[k] = val
		}
	}
	return out
}

func redactValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			lk := strings.ToLower(k)
			if strings.Contains(lk, "password") || strings.Contains(lk, "token") {
				out[k] = "<redacted>"
			} else {
				out[k] = redactValue(item)
			}
		}
		return out
	case []any:
		out := make([]any, 0, len(val))
		for _, item := range val {
			out = append(out, redactValue(item))
		}
		return out
	case string:
		return truncateString(val, 160)
	default:
		return v
	}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func truncateString(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "..."
}

func uint64FromAny(v any) uint64 {
	switch val := v.(type) {
	case float64:
		if val > 0 {
			return uint64(val)
		}
	case string:
		n, _ := strconv.ParseUint(strings.TrimSpace(val), 10, 64)
		return n
	case json.Number:
		n, _ := strconv.ParseUint(val.String(), 10, 64)
		return n
	}
	return 0
}

func compactJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(data)
}
