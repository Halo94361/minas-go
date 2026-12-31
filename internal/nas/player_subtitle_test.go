package nas

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPlayerSubtitleEndpoints(t *testing.T) {
	ca := newTestCA(t)
	var addCalls atomic.Int32
	handler := func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		if err := json.Unmarshal(body, &req); err != nil {
			t.Errorf("request body not json: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/cgi-bin/luci/player/subtitle_get_list":
			if req["video_path"] != "/pool0/data/movie/ep1.mkv" {
				t.Errorf("get_list video_path = %v", req["video_path"])
			}
			_, _ = io.WriteString(w, `{"code":0,"data":{"count":1,"subtitle_list":[{"name":"ep1.chs.srt","subtitle_path":"/pool0/data/movie/ep1.chs.srt"}]}}`)
		case "/cgi-bin/luci/player/subtitle_search_online":
			if req["keyword"] != "Cyberpunk Edgerunners S02E01" {
				t.Errorf("search keyword = %v", req["keyword"])
			}
			_, _ = io.WriteString(w, `{"code":0,"data":{"count":2,"subtitle_list":[{"downloaded":0,"name":"a.srt-简体"},{"downloaded":0,"name":"b.ass"}]}}`)
		case "/cgi-bin/luci/player/subtitle_add_online":
			addCalls.Add(1)
			if req["index"] != float64(4) || req["keyword"] != "k" {
				t.Errorf("add_online body = %v", req)
			}
			// 真机实测该接口 data 为数组
			_, _ = io.WriteString(w, `{"code":0,"data":[{"name":"ok"}]}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}
	_, client := startTestServer(t, ca, handler)
	ctx := context.Background()

	items, err := client.SubtitleGetList(ctx, "/pool0/data/movie/ep1.mkv")
	if err != nil || len(items) != 1 || items[0].SubtitlePath != "/pool0/data/movie/ep1.chs.srt" {
		t.Fatalf("SubtitleGetList = %+v, err=%v", items, err)
	}

	results, err := client.SubtitleSearchOnline(ctx, "Cyberpunk Edgerunners S02E01", "/pool0/data/movie/ep1.mkv")
	if err != nil || len(results) != 2 || results[1].Name != "b.ass" {
		t.Fatalf("SubtitleSearchOnline = %+v, err=%v", results, err)
	}

	if err := client.SubtitleAddOnline(ctx, "k", 4, "/pool0/data/movie/ep1.mkv"); err != nil {
		t.Fatalf("SubtitleAddOnline array data failed: %v", err)
	}
	if addCalls.Load() != 1 {
		t.Fatalf("add_online calls = %d, want 1", addCalls.Load())
	}

	if _, err := client.SubtitleGetList(ctx, " "); err == nil || !strings.Contains(err.Error(), "视频路径为空") {
		t.Fatalf("empty videoPath error = %v", err)
	}
	if _, err := client.SubtitleSearchOnline(ctx, " ", "p"); err == nil {
		t.Fatal("expected empty keyword error")
	}
	if err := client.SubtitleAddOnline(ctx, "k", -1, "p"); err == nil {
		t.Fatal("expected negative index error")
	}
}
