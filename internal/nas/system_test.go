package nas

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"testing"
)

func TestPowerStatusNASPowerAndStatusObserver(t *testing.T) {
	ca := newTestCA(t)
	var powerBody map[string]any
	_, client := startTestServer(t, ca, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/cgi-bin/luci/system/get_power_status":
			_, _ = io.WriteString(w, `{"code":0,"data":{"power":"on"}}`)
		case "/cgi-bin/luci/system/nas_power":
			_ = json.Unmarshal(body, &powerBody)
			_, _ = io.WriteString(w, `{"code":0,"data":{}}`)
		case "/cgi-bin/luci/system/get_device_status":
			_, _ = io.WriteString(w, `{"code":0,"data":{}}`)
		case "/cgi-bin/luci/filemgr/list_directory":
			_, _ = io.WriteString(w, `{"code":1014,"result":"expanding","data":{}}`)
		case "/cgi-bin/luci/filemgr/get_search_history":
			_, _ = io.WriteString(w, `{"code":0,"data":{}}`)
		default:
			_, _ = io.WriteString(w, `{"code":0,"data":{}}`)
		}
	})

	type event struct {
		code int
		path string
	}
	var mu sync.Mutex
	var events []event
	off := client.OnStatusCode(func(code int, path string) {
		mu.Lock()
		events = append(events, event{code, path})
		mu.Unlock()
	})
	defer off()

	ctx := context.Background()
	power, err := client.GetPowerStatus(ctx)
	if err != nil || power != "on" {
		t.Fatalf("GetPowerStatus = %q err=%v", power, err)
	}
	if err := client.NASPower(ctx, PowerValueOff); err != nil {
		t.Fatalf("NASPower off error = %v", err)
	}
	if powerBody["power"] != "off" {
		t.Fatalf("nas_power body = %v", powerBody)
	}
	if err := client.NASPower(ctx, "sleep"); err == nil {
		t.Fatal("NASPower accepted invalid value")
	}
	if _, err := client.GetDeviceStatus(ctx); err != nil {
		t.Fatal(err)
	}
	_, _ = client.ListDirectory(ctx, FileListRequest{})
	_, _ = client.ListDirectory(ctx, FileListRequest{})
	// 上面两次 list_directory 均返回 1014，应各推送一次。

	mu.Lock()
	got := append([]event(nil), events...)
	mu.Unlock()
	var codes []int
	for _, e := range got {
		codes = append(codes, e.code)
	}
	// get_power_status 与 get_device_status 的 code==0 被排除，nas_power 也被排除；两次 1014 各推一次。
	wantLen := 2
	if len(codes) != wantLen {
		t.Fatalf("observer events = %v, want %d events of 1014", codes, wantLen)
	}
	for _, c := range codes {
		if c != 1014 {
			t.Fatalf("unexpected code in events: %v", codes)
		}
	}

	// 非排除接口 code==0 推送开机状态（0）。
	_, err = client.GetSearchHistory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	lastBeforeOff := events[len(events)-1]
	mu.Unlock()
	if lastBeforeOff.code != 0 {
		t.Fatalf("expected code 0 event on non-excluded success, got %+v", lastBeforeOff)
	}

	off()
	_, _ = client.ListDirectory(ctx, FileListRequest{})
	mu.Lock()
	finalLen := len(events)
	mu.Unlock()
	if finalLen != 3 {
		t.Fatalf("unsubscribed observer still received events: final=%d want 3", finalLen)
	}
}
