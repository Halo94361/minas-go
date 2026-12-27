package nas

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func startWebDAVTestClient(t *testing.T, ca *testCA, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.TLS = ca.serverTLSConfig()
	server.StartTLS()
	t.Cleanup(server.Close)
	parsed, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(parsed.Port())
	dir := t.TempDir()
	ca.writeClientBundle(dir)
	client, err := NewClient(ClientOptions{Host: "127.0.0.1", LuCIPort: port, WebDAVPort: port, CertOptions: CertOptions{Dir: dir}})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	return client
}

func TestWebDAVWriteOperations(t *testing.T) {
	ca := newTestCA(t)
	var methods []string
	var putBody string
	var moveDestination, moveOverwrite, mkcolPath string
	handler := func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "dav" || pass != "pw" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		methods = append(methods, r.Method)
		switch r.Method {
		case "MKCOL":
			mkcolPath = r.URL.Path
			if strings.Contains(r.URL.Path, "exists") {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			w.WriteHeader(http.StatusCreated)
		case http.MethodPut:
			data, _ := io.ReadAll(r.Body)
			putBody = string(data)
			if r.ContentLength != int64(len(data)) {
				t.Errorf("PUT Content-Length = %d, want %d", r.ContentLength, len(data))
			}
			w.WriteHeader(http.StatusCreated)
		case "MOVE":
			moveDestination = r.Header.Get("Destination")
			moveOverwrite = r.Header.Get("Overwrite")
			w.WriteHeader(http.StatusCreated)
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case http.MethodHead:
			if strings.HasSuffix(r.URL.Path, "/missing") {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}
	client := startWebDAVTestClient(t, ca, handler)
	ctx := context.Background()
	creds := WebDAVCredentials{Username: "dav", Password: "pw", AliasRoot: "/home/u1"}

	if err := client.MakeWebDAVCollection(ctx, creds, "/home/u1/pool0/data/newdir"); err != nil {
		t.Fatalf("MakeWebDAVCollection error = %v", err)
	}
	if mkcolPath != "/pool0/data/newdir/" {
		t.Fatalf("MKCOL path = %q", mkcolPath)
	}
	if err := client.MakeWebDAVCollection(ctx, creds, "/home/u1/pool0/data/exists"); err != nil {
		t.Fatalf("MakeWebDAVCollection exists error = %v", err)
	}

	local := filepath.Join(t.TempDir(), "upload.txt")
	if err := os.WriteFile(local, []byte("hello-webdav"), 0o644); err != nil {
		t.Fatal(err)
	}
	var lastDone, lastTotal int64
	if err := client.PutWebDAVFile(ctx, creds, "/home/u1/pool0/data/.temp_upload_dir/t.tmp", local, func(done, total int64) {
		lastDone, lastTotal = done, total
	}); err != nil {
		t.Fatalf("PutWebDAVFile error = %v", err)
	}
	if putBody != "hello-webdav" || lastDone != 12 || lastTotal != 12 {
		t.Fatalf("PUT body=%q progress=%d/%d", putBody, lastDone, lastTotal)
	}

	if err := client.MoveWebDAVPath(ctx, creds, "/home/u1/pool0/data/.temp_upload_dir/t.tmp", "/home/u1/pool0/data/dst file.txt", false); err != nil {
		t.Fatalf("MoveWebDAVPath error = %v", err)
	}
	if !strings.HasSuffix(moveDestination, "/pool0/data/dst%20file.txt") || !strings.HasPrefix(moveDestination, "https://") {
		t.Fatalf("MOVE Destination = %q", moveDestination)
	}
	if moveOverwrite != "F" {
		t.Fatalf("MOVE Overwrite = %q, want F", moveOverwrite)
	}
	if err := client.MoveWebDAVPath(ctx, creds, "/home/u1/pool0/data/a", "/home/u1/pool0/data/b", true); err != nil {
		t.Fatalf("MoveWebDAVPath overwrite error = %v", err)
	}
	if moveOverwrite != "T" {
		t.Fatalf("MOVE Overwrite = %q, want T", moveOverwrite)
	}

	if err := client.DeleteWebDAVPath(ctx, creds, "/home/u1/pool0/data/dst.txt"); err != nil {
		t.Fatalf("DeleteWebDAVPath error = %v", err)
	}
	exists, err := client.WebDAVPathExists(ctx, creds, "/home/u1/pool0/data/missing")
	if err != nil || exists {
		t.Fatalf("exists missing = %v err=%v", exists, err)
	}
	exists, err = client.WebDAVPathExists(ctx, creds, "/home/u1/pool0/data/present")
	if err != nil || !exists {
		t.Fatalf("exists present = %v err=%v", exists, err)
	}
	if len(methods) == 0 {
		t.Fatal("no WebDAV requests observed")
	}
}

func TestDownloadWebDAVFileProgressResume(t *testing.T) {
	ca := newTestCA(t)
	payload := []byte("0123456789")
	var gotRange string
	handler := func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "dav" || pass != "pw" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		gotRange = r.Header.Get("Range")
		if gotRange == "bytes=5-" {
			w.Header().Set("Content-Range", "bytes 5-9/10")
			w.Header().Set("Content-Length", "5")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[5:])
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
	}
	client := startWebDAVTestClient(t, ca, handler)
	ctx := context.Background()
	creds := WebDAVCredentials{Username: "dav", Password: "pw", AliasRoot: "/home/u1"}
	dest := filepath.Join(t.TempDir(), "movie.mp4")
	if err := os.WriteFile(dest+".part", payload[:5], 0o644); err != nil {
		t.Fatal(err)
	}
	var done, total int64
	if err := client.DownloadWebDAVFileProgress(ctx, creds, "/home/u1/pool0/data/movie.mp4", dest, int64(len(payload)), func(d, t int64) {
		done, total = d, t
	}); err != nil {
		t.Fatalf("DownloadWebDAVFileProgress error = %v", err)
	}
	if gotRange != "bytes=5-" {
		t.Fatalf("Range header = %q, want bytes=5-", gotRange)
	}
	data, err := os.ReadFile(dest)
	if err != nil || string(data) != string(payload) {
		t.Fatalf("downloaded = %q err=%v", data, err)
	}
	if _, err := os.Stat(dest + ".part"); !os.IsNotExist(err) {
		t.Fatalf("part file still exists: %v", err)
	}
	if done != 10 || total != 10 {
		t.Fatalf("progress = %d/%d", done, total)
	}
}
