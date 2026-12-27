package nas

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func startTestServer(t *testing.T, ca *testCA, handler http.HandlerFunc) (*httptest.Server, *Client) {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.TLS = ca.serverTLSConfig()
	server.StartTLS()
	t.Cleanup(server.Close)
	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatalf("parse server port: %v", err)
	}
	dir := t.TempDir()
	ca.writeClientBundle(dir)
	client, err := NewClient(ClientOptions{
		Host:        "127.0.0.1",
		LuCIPort:    port,
		CertOptions: CertOptions{Dir: dir},
		Timeout:     2 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	return server, client
}

func TestClientPoolInfoAndTimeline(t *testing.T) {
	ca := newTestCA(t)
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.Host != ca.serverName {
			t.Errorf("Host = %q, want %q", r.Host, ca.serverName)
		}
		if contentType := r.Header.Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
			t.Errorf("Content-Type = %q, want application/json", contentType)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/cgi-bin/luci/filemgr/get_pool_info":
			_, _ = io.WriteString(w, `{"code":0,"result":"","data":{"webDAV":{"username":"user","password":"secret","alias_root":"/pool0/data"}}}`)
		case "/cgi-bin/luci/album/member_timeline":
			var request TimelineRequest
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Errorf("decode timeline request: %v", err)
			}
			if request.UUID != "1" || request.Period != "day" || request.Timezone != -28800 {
				t.Errorf("timeline request = %+v", request)
			}
			_, _ = io.WriteString(w, `{"code":0,"data":{"timeline":[{"t":"2026-12-25","n":2,"a":"home"},{"t":20261224,"n":1}]}}`)
		default:
			http.NotFound(w, r)
		}
	}
	_, client := startTestServer(t, ca, handler)
	ctx := context.Background()
	pool, err := client.GetPoolInfo(ctx)
	if err != nil {
		t.Fatalf("GetPoolInfo() error = %v", err)
	}
	if pool.WebDAV.Username != "user" || pool.WebDAV.Password != "secret" || pool.WebDAV.AliasRoot != "/pool0/data" {
		t.Fatalf("PoolInfo = %+v", pool)
	}
	timeline, err := client.GetMemberTimeline(ctx, TimelineRequest{
		Timezone: LocalTimezoneSeconds(time.Date(2026, 12, 27, 12, 0, 0, 0, time.FixedZone("CST", 8*3600))),
	})
	if err != nil {
		t.Fatalf("GetMemberTimeline() error = %v", err)
	}
	if len(timeline.Timeline) != 2 {
		t.Fatalf("Timeline length = %d, want 2", len(timeline.Timeline))
	}
	if timeline.Timeline[0].Date() != "2026-12-25" || timeline.Timeline[0].N != 2 {
		t.Fatalf("Timeline[0] = %+v", timeline.Timeline[0])
	}
	if timeline.Timeline[1].Date() != "20261224" || timeline.Timeline[1].N != 1 {
		t.Fatalf("Timeline[1] = %+v", timeline.Timeline[1])
	}
}

func TestClientAPIErrorAndHTTPError(t *testing.T) {
	ca := newTestCA(t)
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/cgi-bin/luci/filemgr/get_pool_info":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"code":401}`)
		default:
			_, _ = io.WriteString(w, `{"code":1011,"result":"device is off","data":null}`)
		}
	}
	_, client := startTestServer(t, ca, handler)
	_, err := client.GetPoolInfo(context.Background())
	if err == nil {
		t.Fatal("GetPoolInfo() error = nil, want HTTPError")
	}
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("error = %v, want HTTPError 401", err)
	}
	if !IsAuthError(err) {
		t.Fatalf("IsAuthError(%v) = false, want true", err)
	}
	_, err = client.GetMemberTimeline(context.Background(), TimelineRequest{Timezone: 0})
	if err == nil {
		t.Fatal("GetMemberTimeline() error = nil, want APIError")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 1011 {
		t.Fatalf("error = %v, want APIError 1011", err)
	}
	if !strings.Contains(err.Error(), "设备已关机") {
		t.Fatalf("error text = %q, want device off description", err.Error())
	}
}

func TestClientTimeout(t *testing.T) {
	ca := newTestCA(t)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"code":0,"data":{}}`)
	})
	server := httptest.NewUnstartedServer(handler)
	server.TLS = ca.serverTLSConfig()
	server.StartTLS()
	t.Cleanup(server.Close)
	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatalf("parse server port: %v", err)
	}
	dir := t.TempDir()
	ca.writeClientBundle(dir)
	client, err := NewClient(ClientOptions{
		Host:        "127.0.0.1",
		LuCIPort:    port,
		CertOptions: CertOptions{Dir: dir},
		Timeout:     30 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	_, err = client.GetPoolInfo(context.Background())
	if err == nil {
		t.Fatal("GetPoolInfo() error = nil, want timeout")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context deadline exceeded", err)
	}
}

func TestClientRejectsPublicHost(t *testing.T) {
	ca := newTestCA(t)
	dir := t.TempDir()
	ca.writeClientBundle(dir)
	_, err := NewClient(ClientOptions{
		Host:        "8.8.8.8",
		CertOptions: CertOptions{Dir: dir},
	})
	if !errors.Is(err, ErrNonLANAddress) {
		t.Fatalf("NewClient(public host) error = %v, want ErrNonLANAddress", err)
	}
}

func TestDoRejectsPathOutsideLuCI(t *testing.T) {
	ca := newTestCA(t)
	dir := t.TempDir()
	ca.writeClientBundle(dir)
	client, err := NewClient(ClientOptions{Host: "127.0.0.1", CertOptions: CertOptions{Dir: dir}})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	if err := client.Do(context.Background(), "/other/path", nil, nil); err == nil {
		t.Fatal("Do(outside LuCI) error = nil, want error")
	}
}
