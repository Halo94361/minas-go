package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"minas-go/internal/nas"
)

func TestLRUCacheCountAndByteEviction(t *testing.T) {
	c := newLRUCache[[]byte](3, 0, nil)
	c.Put("a", []byte("1"))
	c.Put("b", []byte("2"))
	c.Put("c", []byte("3"))
	if _, ok := c.Get("a"); !ok {
		t.Fatal("a should exist")
	}
	c.Put("d", []byte("4"))
	if _, ok := c.Get("b"); ok {
		t.Fatal("b should be evicted (LRU)")
	}
	if c.Len() != 3 {
		t.Fatalf("len = %d, want 3", c.Len())
	}
}

func TestLRUCacheByteLimitEvictsOldest(t *testing.T) {
	c := newLRUCache[[]byte](10, 100, func(b []byte) int { return len(b) })
	c.Put("a", make([]byte, 40))
	c.Put("b", make([]byte, 40))
	c.Put("c", make([]byte, 40))
	if c.bytes != 80 {
		t.Fatalf("bytes = %d, want 80 (a evicted)", c.bytes)
	}
	if _, ok := c.Get("a"); ok {
		t.Fatal("a should be evicted by byte budget")
	}
	c.Put("a2", make([]byte, 40)) // replaces nothing, pushes c out if needed
	c.Put("b", make([]byte, 10))  // update existing entry must subtract old size first
	if c.bytes > 100 {
		t.Fatalf("bytes after update = %d, want <= 100", c.bytes)
	}
}

func TestInflightGroupMergesAndRespectsWaiterCancel(t *testing.T) {
	g := &inflightGroup[int]{}
	var calls atomic.Int32
	release := make(chan struct{})
	started := make(chan struct{})
	go func() {
		v, err := g.Do(context.Background(), "k", func() (int, error) {
			calls.Add(1)
			close(started)
			<-release
			return 42, nil
		})
		if err != nil || v != 42 {
			t.Errorf("leader got %d %v", v, err)
		}
	}()
	<-started

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := g.Do(ctx, "k", func() (int, error) {
		calls.Add(100)
		return 1, nil
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("waiter err = %v, want DeadlineExceeded", err)
	}

	var wg sync.WaitGroup
	results := make([]int, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			v, err := g.Do(context.Background(), "k", func() (int, error) {
				calls.Add(100)
				return 7, nil
			})
			if err == nil {
				results[i] = v
			}
		}(i)
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("fn executed %d times, want 1", calls.Load())
	}
	for i, r := range results {
		if r != 42 {
			t.Fatalf("results[%d] = %d, want 42", i, r)
		}
	}
}

func TestInflightGroupSurvivesPanic(t *testing.T) {
	g := &inflightGroup[string]{}
	_, err := g.Do(context.Background(), "p", func() (string, error) {
		panic("boom")
	})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("panic should become error, got %v", err)
	}
	v, err := g.Do(context.Background(), "p", func() (string, error) { return "ok", nil })
	if err != nil || v != "ok" {
		t.Fatalf("subsequent call failed: %v %v", v, err)
	}
}

func TestAlbumTimeAndKeyHelpers(t *testing.T) {
	origLocal := time.Local
	time.Local = time.FixedZone("CST", 8*3600)
	t.Cleanup(func() { time.Local = origLocal })

	got := TimelineDayOffsetCursor(1796774400)
	if got != "1796831999999999" {
		t.Fatalf("TimelineDayOffsetCursor = %q, want 1796831999999999", got)
	}
	if ms := microStringToMilli("1796799787582000"); ms != 1796799787582 {
		t.Fatalf("microStringToMilli us = %d", ms)
	}
	if ms := microStringToMilli("1796799787582"); ms != 1796799787582 {
		t.Fatalf("microStringToMilli ms = %d", ms)
	}

	attrs := parsePhotoAttr("ImageSize=3072x4096&Make=Xiaomi&Model=Xiaomi%2017%20Pro%20Max&ISO=640&FNumber=2.6")
	if attrs["Model"] != "Xiaomi 17 Pro Max" || attrs["ImageSize"] != "3072x4096" || attrs["ISO"] != "640" {
		t.Fatalf("attrs = %v", attrs)
	}

	k1 := thumbCacheKey("/a.jpg", "1000", 10, "medium")
	k2 := thumbCacheKey("/a.jpg", "1000", 10, "small")
	k3 := thumbCacheKey("/a.jpg", "2000", 10, "medium")
	if k1 == k2 || k1 == k3 || len(k1) != 32 {
		t.Fatalf("cache keys collide or wrong length: %s %s %s", k1, k2, k3)
	}
	if s := sanitizeFileName(`a:b*c?d<>e"img.jpg`); strings.ContainsAny(s, `:*?<>"/\`) {
		t.Fatalf("sanitizeFileName = %q", s)
	}
}

func TestMapPhotoItem(t *testing.T) {
	p := mapPhotoItem(nas.PhotoInfo{
		Path:       "/home/u1/pool0/data/IMG_0001.HEIC",
		ShotTime:   "1796799787582000",
		ModifyTime: "1796799787000000",
		Size:       1024,
		Live:       1,
	})
	if p.Name != "IMG_0001.HEIC" || p.ShotUnixMilli != 1796799787582 || p.SizeBytes != 1024 || !p.IsLive {
		t.Fatalf("mapped = %+v", p)
	}
	if !isDeviceTranscodedExt(p.Path) {
		t.Fatal("heic should use device preview transcode")
	}
	if isDeviceTranscodedExt("/a/b.jpg") {
		t.Fatal("jpg should not be marked transcoded")
	}
}
