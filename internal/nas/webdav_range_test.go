package nas

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestWebDAVRemoteFileSizeAndRangeUpload(t *testing.T) {
	ca := newTestCA(t)
	var gotRange, gotMtime, gotMethod, gotPath string
	var gotLen int64
	var gotBody []byte
	handler := func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		switch {
		case r.Method == http.MethodHead:
			switch r.URL.Path {
			case "/pool0/data/part.bin":
				w.Header().Set("Content-Length", "12345")
				w.WriteHeader(http.StatusOK)
			case "/pool0/data/missing.bin":
				w.WriteHeader(http.StatusNotFound)
			default:
				w.WriteHeader(http.StatusServiceUnavailable)
			}
		case r.Method == http.MethodPut:
			gotRange = r.Header.Get("Content-Range")
			gotMtime = r.Header.Get("X-OC-Mtime")
			gotLen = r.ContentLength
			gotBody, _ = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}
	client := startWebDAVTestClient(t, ca, handler)
	creds := WebDAVCredentials{Username: "u1", Password: "secret123", AliasRoot: "/home/u1"}
	ctx := context.Background()

	size, found, err := client.WebDAVRemoteFileSize(ctx, creds, "/home/u1/pool0/data/part.bin")
	if err != nil || !found || size != 12345 {
		t.Fatalf("WebDAVRemoteFileSize found = %d %v %v", size, found, err)
	}
	_, found, err = client.WebDAVRemoteFileSize(ctx, creds, "/home/u1/pool0/data/missing.bin")
	if err != nil || found {
		t.Fatalf("WebDAVRemoteFileSize missing = %v %v", found, err)
	}
	if _, _, err := client.WebDAVRemoteFileSize(ctx, creds, "/home/u1/pool0/data/err.bin"); err == nil {
		t.Fatal("WebDAVRemoteFileSize expected error on 503")
	}

	local := make([]byte, 1000)
	for i := range local {
		local[i] = byte(i % 251)
	}
	filePath := filepath.Join(t.TempDir(), "local.bin")
	if err := os.WriteFile(filePath, local, 0o644); err != nil {
		t.Fatal(err)
	}
	var lastDone, lastTotal int64
	err = client.PutWebDAVFileRange(ctx, creds, "/home/u1/pool0/data/temp.bin", filePath, 400, func(done, total int64) {
		lastDone, lastTotal = done, total
	})
	if err != nil {
		t.Fatalf("PutWebDAVFileRange error = %v", err)
	}
	if gotRange != "bytes 400-999/1000" {
		t.Fatalf("Content-Range = %q", gotRange)
	}
	if gotLen != 600 || len(gotBody) != 600 || string(gotBody) != string(local[400:]) {
		t.Fatalf("upload body len=%d headerLen=%d contentMatch=%v", len(gotBody), gotLen, string(gotBody) == string(local[400:]))
	}
	if lastDone != 1000 || lastTotal != 1000 {
		t.Fatalf("progress last = %d/%d, want 1000/1000", lastDone, lastTotal)
	}
	if gotMtime == "" {
		t.Fatalf("X-OC-Mtime missing")
	}
	if gotMethod != http.MethodPut || gotPath != "/pool0/data/temp.bin" {
		t.Fatalf("unexpected last request %s %s", gotMethod, gotPath)
	}
}
