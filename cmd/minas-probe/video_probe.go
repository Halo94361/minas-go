package main

import (
	"context"
	"fmt"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"minas-go/internal/nas"
)

type videoProbeReport struct {
	TimelineDays   int            `json:"timeline_days"`
	TimelineItems  int            `json:"timeline_items"`
	Extensions     map[string]int `json:"extensions,omitempty"`
	SamplePathTail string         `json:"sample_path_tail,omitempty"`
	SampleSize     uint64         `json:"sample_size"`
	RangeStatus    int            `json:"range_status"`
	RangeCL        string         `json:"range_content_length,omitempty"`
	ContentRange   string         `json:"content_range,omitempty"`
	ContentType    string         `json:"content_type,omitempty"`
	RangeBytesRead int            `json:"range_bytes_read"`
	First12Hex     string         `json:"first12_hex,omitempty"`
	HeadStatus     int            `json:"head_status,omitempty"`
	HeadCL         string         `json:"head_content_length,omitempty"`
	HeadError      string         `json:"head_error,omitempty"`
	Error          string         `json:"error,omitempty"`
}

func runVideoProbe(ctx context.Context, client *nas.Client) *videoProbeReport {
	report := &videoProbeReport{Extensions: map[string]int{}}
	tl, err := client.GetMemberTimeline(ctx, nas.TimelineRequest{
		UUID:     "1",
		Period:   "day",
		Timezone: nas.LocalTimezoneSeconds(time.Now()),
		Type:     "video",
	})
	if err != nil {
		report.Error = "member_timeline(video): " + err.Error()
		return report
	}
	report.TimelineDays = len(tl.Timeline)
	days := tl.Timeline
	if len(days) > 30 {
		days = days[:30]
	}
	var sample nas.PhotoInfo
	foundSample := false
	photoSum := 0
	for _, d := range days {
		sec, ok := d.Seconds()
		if !ok {
			continue
		}
		report.TimelineItems += d.N
		if d.N <= 0 {
			continue
		}
		count := d.N
		if count > 10 {
			count = 10
		}
		photos, lerr := client.ListMember(ctx, nas.ListMemberRequest{
			UUID:   "1",
			Offset: offsetForSec(sec),
			Count:  count,
			Type:   "video",
		})
		if lerr != nil {
			continue
		}
		for _, p := range photos {
			if nas.IsVideoPath(p.Path) {
				ext := strings.ToLower(strings.TrimPrefix(path.Ext(p.Path), "."))
				report.Extensions[ext]++
				photoSum++
				if !foundSample {
					sample = p
					foundSample = true
				}
			}
		}
	}
	report.TimelineItems = photoSum
	if !foundSample {
		report.Error = "前 30 个视频日期未取到视频条目"
		return report
	}

	pool, err := client.GetPoolInfo(ctx)
	if err != nil {
		report.Error = "get_pool_info: " + err.Error()
		return report
	}
	report.SamplePathTail = tailPath(sample.Path, 36)
	report.SampleSize = uint64(sample.Size)

	rc, hdr, status, err := client.OpenWebDAVStream(ctx, pool.WebDAV, sample.Path, "bytes=0-1023", false)
	if err != nil {
		report.Error = "Range GET: " + err.Error()
		return report
	}
	report.RangeStatus = status
	report.RangeCL = hdr.Get("Content-Length")
	report.ContentRange = hdr.Get("Content-Range")
	report.ContentType = hdr.Get("Content-Type")
	buf, _ := io.ReadAll(io.LimitReader(rc, 2048))
	_ = rc.Close()
	report.RangeBytesRead = len(buf)
	if len(buf) >= 12 {
		report.First12Hex = fmt.Sprintf("%x", buf[:12])
	}

	rc2, hdr2, code2, herr := client.OpenWebDAVStream(ctx, pool.WebDAV, sample.Path, "", true)
	if herr != nil {
		report.HeadError = herr.Error()
	} else {
		report.HeadStatus = code2
		report.HeadCL = hdr2.Get("Content-Length")
		_ = rc2.Close()
	}
	return report
}

func printVideoProbe(r *videoProbeReport) {
	fmt.Println("======== 视频与 Range 只读探测 ========")
	if r.Error != "" {
		fmt.Printf("探测失败: %s\n", r.Error)
		return
	}
	keys := make([]string, 0, len(r.Extensions))
	for k := range r.Extensions {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s:%d", k, r.Extensions[k]))
	}
	fmt.Printf("视频时间线天数: %d，抽样视频数: %d，扩展名分布: %s\n", r.TimelineDays, r.TimelineItems, strings.Join(parts, ", "))
	fmt.Printf("样本: ...%s (%d 字节, %s)\n", r.SamplePathTail, r.SampleSize, r.ContentType)
	fmt.Printf("Range GET bytes=0-1023: status=%d Content-Length=%s Content-Range=%s 读取=%d 字节 头12字节=%s\n",
		r.RangeStatus, r.RangeCL, r.ContentRange, r.RangeBytesRead, r.First12Hex)
	if r.HeadError != "" {
		fmt.Printf("HEAD: 失败 %s\n", r.HeadError)
	} else {
		fmt.Printf("HEAD: status=%d Content-Length=%s\n", r.HeadStatus, r.HeadCL)
	}
}

func tailPath(p string, n int) string {
	r := []rune(p)
	if len(r) <= n {
		return p
	}
	return string(r[len(r)-n:])
}

func offsetForSec(sec int64) string {
	loc := time.Local
	t := time.Unix(sec, 0).In(loc)
	end := time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 999000000, loc)
	return strconv.FormatInt(end.UnixMilli(), 10) + "999"
}
