package nas

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func TestListAlbumsParsesFields(t *testing.T) {
	ca := newTestCA(t)
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cgi-bin/luci/album/list_album" {
			http.NotFound(w, r)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"code":0,"result":"","data":{"user":{"album_count":2},"albums":[
			{"album_uuid":"1","name":"all","type":"all","photo_count":6280,"video_count":"144","cover_path":"/home/u1/pool0/a.jpg","cover_size":"10723000","cover_mtime":"1796799787000000","attr":"favor_pos=1"},
			{"album_uuid":"0123456789abcde","name":"","type":"AI/face","photo_count":"88","video_count":0,"cover_size":12345}
		]}}`)
	}
	_, client := startTestServer(t, ca, handler)
	albums, err := client.ListAlbums(context.Background())
	if err != nil {
		t.Fatalf("ListAlbums error = %v", err)
	}
	if len(albums) != 2 {
		t.Fatalf("albums len = %d, want 2", len(albums))
	}
	first := albums[0]
	if first.AlbumUUID.String() != "1" || first.PhotoCount != 6280 || first.VideoCount != 144 || uint64(first.CoverSize) != 10723000 || first.CoverMTime.String() != "1796799787000000" {
		t.Fatalf("first album = %+v", first)
	}
	second := albums[1]
	if second.AlbumUUID.String() != "0123456789abcde" || second.PhotoCount != 88 || uint64(second.CoverSize) != 12345 {
		t.Fatalf("second album = %+v", second)
	}
}
