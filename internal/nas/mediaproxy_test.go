package nas

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestMediaProxyServesRangeAndGuardsToken(t *testing.T) {
	full := make([]byte, 4096)
	for i := range full {
		full[i] = byte(i % 251)
	}
	openFn := func(ctx context.Context, devicePath, rangeHeader string, headOnly bool) (io.ReadCloser, http.Header, int, error) {
		hdr := http.Header{}
		hdr.Set("Content-Type", "application/octet-stream")
		hdr.Set("Accept-Ranges", "bytes")
		if rangeHeader == "bytes=100-199" {
			hdr.Set("Content-Length", "100")
			hdr.Set("Content-Range", "bytes 100-199/4096")
			if headOnly {
				return io.NopCloser(bytes.NewReader(nil)), hdr, http.StatusPartialContent, nil
			}
			return io.NopCloser(bytes.NewReader(full[100:200])), hdr, http.StatusPartialContent, nil
		}
		hdr.Set("Content-Length", "4096")
		return io.NopCloser(bytes.NewReader(full)), hdr, http.StatusOK, nil
	}
	proxy := NewMediaProxy(openFn, func(id string) (string, bool) {
		if id != "vid1" {
			return "", false
		}
		return "/home/u1/pool0/data/clip.mp4", true
	})
	t.Cleanup(func() { _ = proxy.Close() })

	u, err := proxy.StreamURL("vid1", ".mp4")
	if err != nil {
		t.Fatal(err)
	}
	u2, _ := proxy.StreamURL("vid1", ".mp4")
	if u != u2 {
		t.Fatalf("StreamURL 应幂等复用监听: %s vs %s", u, u2)
	}
	if !strings.Contains(u, "127.0.0.1:") || !strings.HasSuffix(u, ".mp4") {
		t.Fatalf("StreamURL 格式错误: %s", u)
	}

	// Range 请求透传并修正视频 MIME
	req, _ := http.NewRequest(http.MethodGet, u, nil)
	req.Header.Set("Range", "bytes=100-199")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || !bytes.Equal(body, full[100:200]) {
		t.Fatalf("Range status=%d len=%d", resp.StatusCode, len(body))
	}
	if resp.Header.Get("Content-Type") != "video/mp4" {
		t.Fatalf("Content-Type = %q, want video/mp4", resp.Header.Get("Content-Type"))
	}
	if resp.Header.Get("Content-Range") != "bytes 100-199/4096" {
		t.Fatalf("Content-Range = %q", resp.Header.Get("Content-Range"))
	}

	// HEAD 请求
	headReq, _ := http.NewRequest(http.MethodHead, u, nil)
	headResp, err := http.DefaultClient.Do(headReq)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, headResp.Body)
	_ = headResp.Body.Close()
	if headResp.StatusCode != http.StatusOK || headResp.Header.Get("Content-Length") != "4096" {
		t.Fatalf("HEAD status=%d cl=%s", headResp.StatusCode, headResp.Header.Get("Content-Length"))
	}

	// 错误 token 或未知 ID 返回 404
	badTokenURL := strings.Replace(u, "/stream/", "/x/", 1)
	r1, err := http.Get(badTokenURL)
	if err != nil {
		t.Fatal(err)
	}
	_ = r1.Body.Close()
	if r1.StatusCode != http.StatusNotFound {
		t.Fatalf("bad path status = %d, want 404", r1.StatusCode)
	}
	uUnknown, _ := proxy.StreamURL("other-id", ".mp4")
	r2, err := http.Get(uUnknown)
	if err != nil {
		t.Fatal(err)
	}
	_ = r2.Body.Close()
	if r2.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown id status = %d, want 404", r2.StatusCode)
	}

	// 非 GET/HEAD 方法返回 405
	r3, err := http.Post(u, "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	_ = r3.Body.Close()
	if r3.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d, want 405", r3.StatusCode)
	}
}

func TestMediaProxyStreamEndToEndWithWebDAVClient(t *testing.T) {
	full := bytes.Repeat([]byte("0123456789abcdef"), 2000) // 32 KB
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "u" || pass != "p" {
			w.WriteHeader(401)
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/v.mp4") {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Accept-Ranges", "bytes")
		if rg := r.Header.Get("Range"); rg == "bytes=16-31" {
			w.Header().Set("Content-Range", "bytes 16-31/32000")
			w.Header().Set("Content-Length", "16")
			w.WriteHeader(206)
			_, _ = w.Write(full[16:32])
			return
		}
		w.Header().Set("Content-Length", "32000")
		_, _ = w.Write(full)
	})
	ca := newTestCA(t)
	srv := httptest.NewUnstartedServer(handler)
	srv.TLS = ca.serverTLSConfig()
	srv.StartTLS()
	t.Cleanup(srv.Close)
	parsed, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(parsed.Port())
	dir := t.TempDir()
	ca.writeClientBundle(dir)
	client, err := NewClient(ClientOptions{Host: "127.0.0.1", LuCIPort: port, WebDAVPort: port, CertOptions: CertOptions{Dir: dir}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	proxy := NewMediaProxy(func(ctx context.Context, devicePath, rangeHeader string, headOnly bool) (io.ReadCloser, http.Header, int, error) {
		rc, h, code, err := client.OpenWebDAVStream(ctx, WebDAVCredentials{Username: "u", Password: "p", AliasRoot: "/home/u1"}, devicePath, rangeHeader, headOnly)
		return rc, h, code, err
	}, func(id string) (string, bool) {
		return "/home/u1/pool0/data/v.mp4", id == "abc"
	})
	t.Cleanup(func() { _ = proxy.Close() })
	u, err := proxy.StreamURL("abc", ".mp4")
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	req.Header.Set("Range", "bytes=16-31")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 206 || !bytes.Equal(b, full[16:32]) || resp.Header.Get("Content-Type") != "video/mp4" {
		t.Fatalf("端到端 Range 不符: code=%d b=%q ct=%s", resp.StatusCode, b, resp.Header.Get("Content-Type"))
	}
}
