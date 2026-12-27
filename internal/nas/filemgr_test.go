package nas

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func TestListDirectoryAndSearchRequestShapes(t *testing.T) {
	ca := newTestCA(t)
	seen := map[string]map[string]any{}
	handler := func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var decoded map[string]any
		_ = json.Unmarshal(body, &decoded)
		seen[r.URL.Path] = decoded
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/cgi-bin/luci/filemgr/list_directory":
			_, _ = io.WriteString(w, `{"code":0,"data":{"files":[{"name":"docs","parent":"/home/u1/pool0/data","size":"0","modified_time":"1797349169706","xattr":{"children":12,"directory":true,"favorite":true}}],"page":{"size":100,"token":"next-token","total_size":"7"}}}`)
		case "/cgi-bin/luci/filemgr/search":
			_, _ = io.WriteString(w, `{"code":0,"data":{"files":[{"name":"clip.mp4","parent":"/home/u1/pool0/data","size":"1024","modified_time":"1797349169706","xattr":{"directory":false}}],"page":{"size":50,"token":"","total_size":1}}}`)
		default:
			http.NotFound(w, r)
		}
	}
	_, client := startTestServer(t, ca, handler)
	ctx := context.Background()

	page, err := client.ListDirectory(ctx, FileListRequest{
		Page:  FilePageRequest{Token: ""},
		Order: FileOrder{Basis: "bad", Desc: true},
		Path:  FilePathSpec{Parent: "/home/u1/pool0/data"},
	})
	if err != nil {
		t.Fatalf("ListDirectory error = %v", err)
	}
	if len(page.Files) != 1 || page.Files[0].FullPath() != "/home/u1/pool0/data/docs" {
		t.Fatalf("page files = %+v", page.Files)
	}
	if !page.Files[0].XAttr.Directory || page.Files[0].XAttr.Children != 12 || !page.Files[0].XAttr.Favorite {
		t.Fatalf("xattr = %+v", page.Files[0].XAttr)
	}
	if page.Page.Token != "next-token" || uint64(page.Page.TotalSize) != 7 {
		t.Fatalf("page info = %+v", page.Page)
	}
	listBody := seen["/cgi-bin/luci/filemgr/list_directory"]
	pageReq := listBody["page"].(map[string]any)
	if pageReq["size"] != float64(100) {
		t.Fatalf("default page size = %v, want 100", pageReq["size"])
	}
	order := listBody["order"].(map[string]any)
	if order["basis"] != FileOrderName || order["desc"] != true {
		t.Fatalf("order = %+v", order)
	}

	result, err := client.SearchFiles(ctx, FileSearchRequest{
		Page:  FilePageRequest{Size: 50},
		Order: FileOrder{Basis: FileOrderModified, Desc: true},
		Options: FileSearchOptions{
			Option: []string{"path", "name"},
			Path:   &FilePathSpec{Parent: "/home/u1/pool0/data", Recursion: true},
			Name:   &FileNameFilter{Value: "clip", WholeWordMatch: false},
		},
	})
	if err != nil {
		t.Fatalf("SearchFiles error = %v", err)
	}
	if result.Files[0].Name != "clip.mp4" {
		t.Fatalf("search files = %+v", result.Files)
	}
	searchBody := seen["/cgi-bin/luci/filemgr/search"]
	if searchBody["type"] != "all" {
		t.Fatalf("search type = %v", searchBody["type"])
	}
	options := searchBody["options"].(map[string]any)
	if name, ok := options["name"].(map[string]any); !ok || name["value"] != "clip" {
		t.Fatalf("search options = %+v", options)
	}
}

func TestGetFileDetailPollsBackgroundCode(t *testing.T) {
	ca := newTestCA(t)
	calls := 0
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cgi-bin/luci/filemgr/get_detail_info" {
			http.NotFound(w, r)
			return
		}
		var body struct {
			Path []string `json:"path"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body.Path) != 1 || body.Path[0] != "/home/u1/pool0/data/docs" {
			t.Errorf("detail path = %+v", body.Path)
		}
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			_, _ = io.WriteString(w, `{"code":1110,"result":"任务后台运行中，稍后获取结果","data":null}`)
			return
		}
		_, _ = io.WriteString(w, `{"code":0,"data":{"type":"directory","info":{"access_time":"1798360439765","create_time":"1783825584245","modified_time":"1797349169706","dir_count":"254","file_count":"2136","size":"3068","owner":"u1","path":"/home/u1/pool0/data/docs"}}}`)
	}
	_, client := startTestServer(t, ca, handler)
	detail, err := client.GetFileDetail(context.Background(), "/home/u1/pool0/data/docs")
	if err != nil {
		t.Fatalf("GetFileDetail error = %v", err)
	}
	if calls != 2 || detail.Type != "directory" || detail.Info.DirCount != "254" || uint64(detail.Info.Size) != 3068 {
		t.Fatalf("detail = %+v calls=%d", detail, calls)
	}
}

func TestFileOperationsAndTrashPayloads(t *testing.T) {
	ca := newTestCA(t)
	seen := map[string]map[string]any{}
	handler := func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var decoded map[string]any
		_ = json.Unmarshal(body, &decoded)
		seen[r.URL.Path] = decoded
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/cgi-bin/luci/filemgr/get_trashbins":
			_, _ = io.WriteString(w, `{"code":0,"data":{"private":[{"trash_id":"priv_1","trash":[{"name":"文件","type":"filemgr"}]}]}}`)
		case "/cgi-bin/luci/filemgr/get_trashes":
			_, _ = io.WriteString(w, `{"code":0,"data":{"trash_files":[{"name":"a.txt","path":"/home/u1/pool0/data","size":"12","modified_time":"1797349169706","deleted_time":"1797349169706","trash_id":"priv_1","xattr":{"directory":false}}],"page":{"size":500,"token":"","total_size":1}}}`)
		case "/cgi-bin/luci/filemgr/xxHashsum":
			_, _ = io.WriteString(w, `{"code":0,"data":{"xxhashsum":"abc123"}}`)
		default:
			_, _ = io.WriteString(w, `{"code":0,"data":{}}`)
		}
	}
	_, client := startTestServer(t, ca, handler)
	ctx := context.Background()

	if err := client.MoveToTrash(ctx, []string{"/home/u1/pool0/data/a.txt"}); err != nil {
		t.Fatalf("MoveToTrash error = %v", err)
	}
	if err := client.CopyFiles(ctx, []string{"/home/u1/pool0/data/a.txt"}, "/home/u1/pool0/data/dst"); err != nil {
		t.Fatalf("CopyFiles error = %v", err)
	}
	if err := client.MoveFiles(ctx, []string{"/home/u1/pool0/data/a.txt"}, "/home/u1/pool0/data/dst"); err != nil {
		t.Fatalf("MoveFiles error = %v", err)
	}
	if paths := seen["/cgi-bin/luci/filemgr/move2trashbin"]["path"].([]any); len(paths) != 1 || paths[0] != "/home/u1/pool0/data/a.txt" {
		t.Fatalf("move2trashbin payload = %+v", seen["/cgi-bin/luci/filemgr/move2trashbin"])
	}
	copyBody := seen["/cgi-bin/luci/filemgr/copy"]
	if copyBody["dst_path"] != "/home/u1/pool0/data/dst/" {
		t.Fatalf("copy payload = %+v", copyBody)
	}
	if seen["/cgi-bin/luci/filemgr/move"]["dst_path"] != "/home/u1/pool0/data/dst/" {
		t.Fatalf("move payload = %+v", seen["/cgi-bin/luci/filemgr/move"])
	}

	bins, err := client.GetTrashBins(ctx)
	if err != nil || len(bins.Private) != 1 || bins.Private[0].TrashID != "priv_1" {
		t.Fatalf("trash bins = %+v err=%v", bins, err)
	}
	binsBody := seen["/cgi-bin/luci/filemgr/get_trashbins"]
	if binsBody["is_private"] != true || binsBody["is_public"] != false {
		t.Fatalf("trash bins payload = %+v", binsBody)
	}
	trashPage, err := client.GetTrashFiles(ctx, TrashListRequest{TrashID: []string{"priv_1"}, Page: FilePageRequest{Size: 500}})
	if err != nil || len(trashPage.Files) != 1 || trashPage.Files[0].Name != "a.txt" {
		t.Fatalf("trash files = %+v err=%v", trashPage, err)
	}
	trashReq := seen["/cgi-bin/luci/filemgr/get_trashes"]
	if trashReq["type"] != "filemgr" {
		t.Fatalf("get_trashes payload = %+v", trashReq)
	}
	order := trashReq["order"].(map[string]any)
	if order["basis"] != FileOrderDeleted {
		t.Fatalf("get_trashes order = %+v", order)
	}

	if err := client.RemoveTrash(ctx, TrashActionRequest{All: true, TrashID: []string{"priv_1"}}); err != nil {
		t.Fatalf("RemoveTrash error = %v", err)
	}
	if err := client.RestoreTrash(ctx, TrashActionRequest{TrashID: []string{"priv_1"}}); err != nil {
		t.Fatalf("RestoreTrash error = %v", err)
	}
	if err := client.RestoreTrashTo(ctx, TrashActionRequest{TrashID: []string{"priv_1"}, DstPath: "/home/u1/pool0/data/dst"}); err != nil {
		t.Fatalf("RestoreTrashTo error = %v", err)
	}
	if seen["/cgi-bin/luci/filemgr/restore_trash_to"]["dst_path"] != "/home/u1/pool0/data/dst" {
		t.Fatalf("restore_trash_to payload = %+v", seen["/cgi-bin/luci/filemgr/restore_trash_to"])
	}
	if seen["/cgi-bin/luci/filemgr/remove_trash"]["type"] != "filemgr" {
		t.Fatalf("remove_trash payload = %+v", seen["/cgi-bin/luci/filemgr/remove_trash"])
	}

	hash, err := client.GetFileXXHash(ctx, "/home/u1/pool0/data/a.txt")
	if err != nil || hash != "abc123" {
		t.Fatalf("GetFileXXHash = %q err=%v", hash, err)
	}
}
