package nas

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestGetThumbnailBinaryAndErrors(t *testing.T) {
	ca := newTestCA(t)
	jpegData := encodeJPEG(t)
	mediumCalls := atomic.Int32{}
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cgi-bin/luci/filemgr/get_thumbnail" {
			http.NotFound(w, r)
			return
		}
		if r.Host != ca.serverName {
			t.Errorf("Host = %q, want %q", r.Host, ca.serverName)
		}
		var body struct {
			Path string `json:"path"`
			Size string `json:"size"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		switch body.Size {
		case QualitySmall:
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(jpegData)
		case QualityMedium:
			mediumCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"code":1601,"result":"thumb missing"}`)
		default:
			http.Error(w, "unexpected quality", http.StatusBadRequest)
		}
	}
	_, client := startTestServer(t, ca, handler)
	ctx := context.Background()

	data, err := client.GetThumbnail(ctx, "/pool0/data/a.jpg", QualitySmall)
	if err != nil {
		t.Fatalf("GetThumbnail small error = %v", err)
	}
	if !bytes.Equal(data, jpegData) {
		t.Fatalf("thumbnail bytes = %d, want %d", len(data), len(jpegData))
	}

	_, err = client.GetThumbnail(ctx, "/pool0/data/missing.jpg", QualityMedium)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 1601 {
		t.Fatalf("GetThumbnail medium err = %v, want APIError 1601", err)
	}
	if mediumCalls.Load() != 1 {
		t.Fatalf("medium calls = %d, want 1 (API 错误不重试)", mediumCalls.Load())
	}

	if _, err := client.GetThumbnail(ctx, "/pool0/data/a.jpg", "unknown"); err == nil {
		t.Fatal("unknown quality should fail")
	}
	if _, err := client.GetThumbnail(ctx, "", QualitySmall); err == nil {
		t.Fatal("empty path should fail")
	}
}

func TestWebDAVGetUsesMTLSBasicAuthAndPathEscaping(t *testing.T) {
	ca := newTestCA(t)
	pngData := encodePNG(t)
	var requestURI string
	handler := func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "davuser" || pass != "davpass" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		requestURI = r.RequestURI
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngData)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(handler))
	server.TLS = ca.serverTLSConfig()
	server.StartTLS()
	t.Cleanup(server.Close)
	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	ca.writeClientBundle(dir)
	client, err := NewClient(ClientOptions{
		Host:        "127.0.0.1",
		LuCIPort:    port,
		WebDAVPort:  port,
		CertOptions: CertOptions{Dir: dir},
		Timeout:     2 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	creds := WebDAVCredentials{Username: "davuser", Password: "davpass", AliasRoot: "/pool0/data"}
	ctx := context.Background()
	escaped := EncodeWebDAVPath("/pool0/data/我的 图.png")
	if escaped != "/pool0/data/%E6%88%91%E7%9A%84%20%E5%9B%BE.png" {
		t.Fatalf("EncodeWebDAVPath = %q", escaped)
	}
	data, ctype, clen, err := client.WebDAVGet(ctx, creds, escaped, 1<<20)
	if err != nil {
		t.Fatalf("WebDAVGet error = %v", err)
	}
	if !bytes.Equal(data, pngData) || clen != int64(len(pngData)) || ctype != "image/png" {
		t.Fatalf("WebDAVGet data len=%d clen=%d ctype=%s", len(data), clen, ctype)
	}
	if requestURI != escaped {
		t.Fatalf("RequestURI = %q, want %q", requestURI, escaped)
	}

	_, _, _, err = client.WebDAVGet(ctx, WebDAVCredentials{Username: "davuser", Password: "bad"}, escaped, 1<<20)
	if !IsAuthError(err) {
		t.Fatalf("401 err = %v, want IsAuthError", err)
	}
}

func encodeJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func encodePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 5, 2))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestOpenWebDAVStreamForwardsRange(t *testing.T) {
	ca := newTestCA(t)
	payload := encodeJPEG(t) // 仅借用非空字节流，不必是图片语义
	full := append(append([]byte(nil), payload...), make([]byte, 5000)...)
	handler := func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "dav" || pass != "pw" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/pool0/data/v.mp4" {
			w.WriteHeader(451)
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Accept-Ranges", "bytes")
		rg := r.Header.Get("Range")
		if rg == "bytes=100-199" {
			w.Header().Set("Content-Range", "bytes 100-199/"+strconv.Itoa(len(full)))
			w.Header().Set("Content-Length", "100")
			w.WriteHeader(http.StatusPartialContent)
			if r.Method != http.MethodHead {
				_, _ = w.Write(full[100:200])
			}
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(full)))
		if r.Method != http.MethodHead {
			_, _ = w.Write(full)
		}
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(handler))
	server.TLS = ca.serverTLSConfig()
	server.StartTLS()
	t.Cleanup(server.Close)
	parsed, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(parsed.Port())
	dir := t.TempDir()
	ca.writeClientBundle(dir)
	client, err := NewClient(ClientOptions{Host: "127.0.0.1", LuCIPort: port, WebDAVPort: port, CertOptions: CertOptions{Dir: dir}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	creds := WebDAVCredentials{Username: "dav", Password: "pw", AliasRoot: "/home/u1"}

	rc, hdr, code, err := client.OpenWebDAVStream(ctx, creds, "/home/u1/pool0/data/v.mp4", "bytes=100-199", false)
	if err != nil || code != http.StatusPartialContent {
		t.Fatalf("OpenWebDAVStream err=%v code=%d", err, code)
	}
	data, _ := io.ReadAll(rc)
	_ = rc.Close()
	if len(data) != 100 || hdr.Get("Content-Range") == "" {
		t.Fatalf("range body len=%d content-range=%q", len(data), hdr.Get("Content-Range"))
	}

	rc2, hdr2, code2, err := client.OpenWebDAVStream(ctx, creds, "/home/u1/pool0/data/v.mp4", "", true)
	if err != nil || code2 != http.StatusOK {
		t.Fatalf("HEAD err=%v code=%d", err, code2)
	}
	_ = rc2.Close()
	if hdr2.Get("Content-Length") != strconv.Itoa(len(full)) {
		t.Fatalf("HEAD Content-Length = %q", hdr2.Get("Content-Length"))
	}
}
