package app

import (
	"context"
	"errors"
	"testing"

	"minas-go/internal/config"
)

func TestLiveVideoValidationAndCacheHit(t *testing.T) {
	s := NewWithPaths(config.Paths{Root: t.TempDir()})
	if _, err := s.LiveVideo(context.Background(), PhotoItem{Path: ""}); err == nil {
		t.Fatal("empty path should fail")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Code != "LIVE_VIDEO" {
			t.Fatalf("err = %v, want AppError LIVE_VIDEO", err)
		}
	}
	if _, err := s.LiveVideo(context.Background(), PhotoItem{Path: "/a.mp4", IsVideo: true}); err == nil {
		t.Fatal("video item should be rejected by LiveVideo")
	}

	photo := PhotoItem{Path: "/pool0/live.jpg", ModifyRaw: "12345", SizeBytes: 4096}
	mp4 := []byte{0, 0, 0, 24, 'f', 't', 'y', 'p', 'm', 'p', '4', '2', 1, 2, 3, 4, 5, 6, 7, 8}
	key := thumbCacheKey(photo.Path, photo.ModifyRaw, photo.SizeBytes, "live-mp4")
	s.albumState().liveMP4.Put(key, mp4)

	got, err := s.LiveVideo(context.Background(), photo)
	if err != nil {
		t.Fatalf("cached LiveVideo err = %v", err)
	}
	if string(got.MP4) != string(mp4) {
		t.Fatalf("cached LiveVideo bytes mismatch: %d bytes", len(got.MP4))
	}
}
