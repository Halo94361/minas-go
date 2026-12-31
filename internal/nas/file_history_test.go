package nas

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func TestFileHistoryEndpoints(t *testing.T) {
	ca := newTestCA(t)
	seen := map[string]map[string]any{}
	historyPayload := `{"history":["invoice","季度报告"]}`
	openPayload := `{"files":[{"name":"a.txt","parent":"/home/u1/pool0/data/docs","size":"12","modified_time":"1797349169706","access_time":"1797350000000","xattr":{"favorite":true}}]}`
	_, client := startTestServer(t, ca, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var decoded map[string]any
		_ = json.Unmarshal(body, &decoded)
		seen[r.URL.Path] = decoded
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/cgi-bin/luci/filemgr/get_search_history":
			_, _ = io.WriteString(w, `{"code":0,"data":`+historyPayload+`}`)
		case "/cgi-bin/luci/filemgr/get_open_history":
			_, _ = io.WriteString(w, `{"code":0,"data":`+openPayload+`}`)
		default:
			_, _ = io.WriteString(w, `{"code":0,"data":{}}`)
		}
	})
	ctx := context.Background()

	keywords, err := client.GetSearchHistory(ctx)
	if err != nil || len(keywords) != 2 || keywords[0] != "invoice" || keywords[1] != "季度报告" {
		t.Fatalf("GetSearchHistory = %v err=%v", keywords, err)
	}
	if len(seen["/cgi-bin/luci/filemgr/get_search_history"]) != 0 {
		t.Fatalf("get_search_history body should be empty object: %v", seen["/cgi-bin/luci/filemgr/get_search_history"])
	}

	entries, err := client.GetOpenHistory(ctx)
	if err != nil || len(entries) != 1 {
		t.Fatalf("GetOpenHistory = %+v err=%v", entries, err)
	}
	if entries[0].FullPath() != "/home/u1/pool0/data/docs/a.txt" || string(entries[0].AccessTime) != "1797350000000" || !entries[0].XAttr.Favorite {
		t.Fatalf("GetOpenHistory entry mapping = %+v", entries[0])
	}

	if err := client.AddOpenHistory(ctx, "/home/u1/pool0/data/a.txt"); err != nil {
		t.Fatalf("AddOpenHistory error = %v", err)
	}
	if body := seen["/cgi-bin/luci/filemgr/add_open_history"]; body["path"] == nil {
		t.Fatalf("add_open_history body = %v", body)
	}
	if err := client.DeleteOpenHistory(ctx, []string{"/home/u1/pool0/data/a.txt", " /home/u1/pool0/data/b.txt "}); err != nil {
		t.Fatalf("DeleteOpenHistory error = %v", err)
	}
	delPaths, _ := seen["/cgi-bin/luci/filemgr/del_open_history"]["path"].([]any)
	if len(delPaths) != 2 || delPaths[1] != "/home/u1/pool0/data/b.txt" {
		t.Fatalf("del_open_history path = %v", delPaths)
	}
	if err := client.CleanSearchHistory(ctx); err != nil {
		t.Fatalf("CleanSearchHistory error = %v", err)
	}
	if seen["/cgi-bin/luci/filemgr/clean_search_history"]["clean_all"] != true {
		t.Fatalf("clean_search_history body = %v", seen["/cgi-bin/luci/filemgr/clean_search_history"])
	}
}

func TestSearchHistoryEmptyDataReturnsNonNilSlice(t *testing.T) {
	ca := newTestCA(t)
	_, client := startTestServer(t, ca, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"code":0,"data":{}}`)
	})
	keywords, err := client.GetSearchHistory(context.Background())
	if err != nil || keywords == nil || len(keywords) != 0 {
		t.Fatalf("GetSearchHistory empty = %#v err=%v", keywords, err)
	}
}
