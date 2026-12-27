package nas

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
)

func TestListMemberParsesPhotosAndParams(t *testing.T) {
	ca := newTestCA(t)
	var gotBody map[string]any
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cgi-bin/luci/album/list_member" {
			http.NotFound(w, r)
			return
		}
		gotBody = map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"code":0,"data":{"photos":[{"path":"/home/u1/pool0/data/a.jpg","shot_time":"1796799787582000","modify_time":1796799787000000,"size":"10723000","member_id":"m1","location":"广州","live":1},{"path":"/home/u1/pool0/data/v.mp4","shot_time":1796799000000000,"size":2048}]}}`)
	}
	_, client := startTestServer(t, ca, handler)
	photos, err := client.ListMember(context.Background(), ListMemberRequest{
		Offset: "1796831999999999",
		Count:  20,
	})
	if err != nil {
		t.Fatalf("ListMember error = %v", err)
	}
	if gotBody["uuid"] != "1" || gotBody["offset"] != "1796831999999999" {
		t.Fatalf("request body = %v", gotBody)
	}
	if _, exists := gotBody["type"]; exists {
		t.Fatalf("empty type should be omitted: %v", gotBody)
	}
	if len(photos) != 2 {
		t.Fatalf("len(photos) = %d, want 2", len(photos))
	}
	if photos[0].ModifyTime != "1796799787000000" || photos[0].Size != 10723000 || photos[0].ShotTime != "1796799787582000" {
		t.Fatalf("photo[0] = %+v", photos[0])
	}
	if _, err := client.ListMember(context.Background(), ListMemberRequest{Offset: "123", Count: 5, Type: "video"}); err != nil {
		t.Fatal(err)
	}
	if gotBody["type"] != "video" {
		t.Fatalf("type not passed: %v", gotBody)
	}
	if _, err := client.ListMember(context.Background(), ListMemberRequest{Offset: "", Count: 5}); err == nil {
		t.Fatal("empty offset should fail")
	}
}

func TestInfoPhotosAndDeletePhotosBatching(t *testing.T) {
	ca := newTestCA(t)
	var infoCalls atomic.Int32
	var delBatchSizes []int
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/cgi-bin/luci/album/info_photo":
			infoCalls.Add(1)
			var body struct {
				Photos []photoPathItem `json:"photos"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			_, _ = io.WriteString(w, `{"code":0,"data":{"photos":[{"path":"`+body.Photos[0].Path+`","photo_id":"99","attr":"ImageSize=100x200&Model=A%20B","albums":[{"a":1},{"b":2}]}]}}`)
		case "/cgi-bin/luci/album/del_photo":
			var body struct {
				Notrash *int            `json:"notrash"`
				Photos  []photoPathItem `json:"photos"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Notrash == nil || *body.Notrash != 0 {
				t.Errorf("del_photo notrash = %v, want 0", body.Notrash)
			}
			delBatchSizes = append(delBatchSizes, len(body.Photos))
			_, _ = io.WriteString(w, `{"code":0,"data":{"photos":[{"error":"0"},{"error":1606}]}}`)
		default:
			http.NotFound(w, r)
		}
	}
	_, client := startTestServer(t, ca, handler)
	paths := make([]string, 105)
	for i := range paths {
		paths[i] = "/p/" + strconv.Itoa(i) + ".jpg"
	}
	info, err := client.InfoPhotos(context.Background(), "", paths)
	if err != nil {
		t.Fatal(err)
	}
	if infoCalls.Load() != 2 {
		t.Fatalf("infoPhoto calls = %d, want 2", infoCalls.Load())
	}
	if info[0].PhotoID != "99" || len(info[0].Albums) == 0 {
		t.Fatalf("info[0] = %+v", info[0])
	}

	delPaths := make([]string, 501)
	for i := range delPaths {
		delPaths[i] = "/del/" + strconv.Itoa(i) + ".jpg"
	}
	codes, err := client.DeletePhotos(context.Background(), "", delPaths, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(delBatchSizes) != 2 || delBatchSizes[0] != 500 || delBatchSizes[1] != 1 {
		t.Fatalf("delete batch sizes = %v", delBatchSizes)
	}
	if len(codes) != 4 || codes[0] != 0 || codes[1] != 1606 {
		t.Fatalf("codes = %v", codes)
	}
}

func TestTimelineEntryAndWebDAVPathHelpers(t *testing.T) {
	e1 := TimelineEntry{T: json.RawMessage(`"1796774400"`), A: json.RawMessage(`"广州"`)}
	if sec, ok := e1.Seconds(); !ok || sec != 1796774400 || e1.AreaText() != "广州" {
		t.Fatalf("e1 parse failed: %v %q", sec, e1.AreaText())
	}
	e2 := TimelineEntry{T: json.RawMessage(`1796774401`)}
	if sec, ok := e2.Seconds(); !ok || sec != 1796774401 {
		t.Fatalf("e2 parse failed: %v", sec)
	}

	got := WebDAVRequestPath("/home/u123456/pool0/data/我的 照片/a b.jpg", "/home/u123456")
	want := "/pool0/data/%E6%88%91%E7%9A%84%20%E7%85%A7%E7%89%87/a%20b.jpg"
	if got != want {
		t.Fatalf("WebDAVRequestPath = %q, want %q", got, want)
	}
}

func TestDownloadWebDAVFileFallbackAndSizeCheck(t *testing.T) {
	ca := newTestCA(t)
	payload := encodeJPEG(t)
	handler := func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "dav" || pass != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/pool0/data/pic.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(payload)
		default:
			w.WriteHeader(451)
		}
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(handler))
	server.TLS = ca.serverTLSConfig()
	server.StartTLS()
	t.Cleanup(server.Close)
	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(parsed.Port())
	dir := t.TempDir()
	certDir := filepath.Join(dir, "cert")
	if err := os.MkdirAll(certDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ca.writeClientBundle(certDir)
	client, err := NewClient(ClientOptions{
		Host:        "127.0.0.1",
		LuCIPort:    port,
		WebDAVPort:  port,
		CertOptions: CertOptions{Dir: certDir},
	})
	if err != nil {
		t.Fatal(err)
	}
	creds := WebDAVCredentials{Username: "dav", Password: "secret", AliasRoot: "/home/u1"}
	ctx := context.Background()

	dest := filepath.Join(dir, "out.jpg")
	// 完整路径会被服务端 451 拒绝，应回退到去掉 alias_root 的路径成功下载。
	if err := client.DownloadWebDAVFile(ctx, creds, "/home/u1/pool0/data/pic.jpg", dest, int64(len(payload))); err != nil {
		t.Fatalf("DownloadWebDAVFile with fallback error = %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("downloaded file mismatch: len=%d err=%v", len(got), err)
	}
	if _, err := os.Stat(dest + ".part"); !os.IsNotExist(err) {
		t.Fatal("temp .part file should be renamed away")
	}

	badDest := filepath.Join(dir, "bad.jpg")
	err = client.DownloadWebDAVFile(ctx, creds, "/pool0/data/pic.jpg", badDest, int64(len(payload))+5)
	if err == nil {
		t.Fatal("size mismatch should return error")
	}
	if _, statErr := os.Stat(badDest); !os.IsNotExist(statErr) {
		t.Fatal("mismatched file should not exist")
	}
	if _, statErr := os.Stat(badDest + ".part"); !os.IsNotExist(statErr) {
		t.Fatal("mismatched .part file should be cleaned")
	}
}
