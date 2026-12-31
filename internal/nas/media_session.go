package nas

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// 相邻顺序 Range 起点距上游当前游标在该窗口内时直接续读同一上游流，不新开 HTTPS 请求。
	maxSeqReuseSkipBytes = int64(16 << 20)
	seqEntryIdleTTL      = 60 * time.Second
	maxSeqEntries        = 8
)

// sequentialStreamOpener 把播放器高频的小步顺序 Range 请求复用到同一上游长流上。
// Media Foundation 渐进播放会对非 FastStart MP4 发出大量 64 KiB 级碎 Range；每片单独发一次
// WebDAV GET 会因请求周转开销跟不上峰值码率。复用上游流后只需按游标连续读取。
type sequentialStreamOpener struct {
	base MediaOpenStreamFunc
	ctx  context.Context
	stop context.CancelFunc

	mu      sync.Mutex
	closed  bool
	streams map[string]*seqStreamEntry
}

type seqStreamEntry struct {
	mu       sync.Mutex
	rc       io.ReadCloser
	cancel   context.CancelFunc
	pos      int64
	total    int64
	hdr      http.Header
	lastUsed time.Time
}

type seqSection struct {
	entry *seqStreamEntry
	r     io.Reader
	once  sync.Once
}

func (s *seqSection) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	s.entry.pos += int64(n)
	return n, err
}

func (s *seqSection) Close() error {
	s.once.Do(func() {
		s.entry.lastUsed = time.Now()
		s.entry.mu.Unlock()
	})
	return nil
}

func newSequentialStreamOpener(base MediaOpenStreamFunc) *sequentialStreamOpener {
	ctx, cancel := context.WithCancel(context.Background())
	return &sequentialStreamOpener{
		base: base, ctx: ctx, stop: cancel,
		streams: make(map[string]*seqStreamEntry),
	}
}

func (o *sequentialStreamOpener) Close() error {
	o.mu.Lock()
	o.closed = true
	entries := make([]*seqStreamEntry, 0, len(o.streams))
	for k, e := range o.streams {
		entries = append(entries, e)
		delete(o.streams, k)
	}
	o.mu.Unlock()
	o.stop()
	for _, e := range entries {
		if e.mu.TryLock() {
			e.closeStreamLocked()
			e.mu.Unlock()
		}
	}
	return nil
}

func (o *sequentialStreamOpener) Open(ctx context.Context, devicePath, rangeHeader string, headOnly bool) (io.ReadCloser, http.Header, int, error) {
	if headOnly {
		return o.base(ctx, devicePath, rangeHeader, true)
	}
	start, end, ok := parseByteRange(rangeHeader)
	if !ok || o.base == nil {
		return o.base(ctx, devicePath, rangeHeader, false)
	}
	s := o.acquireEntry(devicePath)
	s.mu.Lock()

	o.mu.Lock()
	closed := o.closed
	o.mu.Unlock()
	if closed {
		s.lastUsed = time.Now()
		s.mu.Unlock()
		return nil, nil, 0, fmt.Errorf("媒体流会话已关闭")
	}

	reuse := s.rc != nil && s.total > 0 && start >= s.pos && start-s.pos <= maxSeqReuseSkipBytes
	if reuse && start > s.pos {
		skip := start - s.pos
		if _, err := io.CopyN(io.Discard, s.rc, skip); err != nil {
			s.closeStreamLocked()
			reuse = false
		} else {
			s.pos += skip
		}
	}
	if !reuse {
		s.closeStreamLocked()
		rctx, rcancel := context.WithCancel(o.ctx)
		upRH := fmt.Sprintf("bytes=%d-", start)
		rc, hdr, code, err := o.base(rctx, devicePath, upRH, false)
		if err != nil {
			rcancel()
			s.lastUsed = time.Now()
			s.mu.Unlock()
			return nil, nil, code, err
		}
		ustart, total, rok := parseContentRange(hdr.Get("Content-Range"))
		if code != http.StatusPartialContent || !rok || total <= start || ustart != start {
			// 上游不支持或忽略了开放 Range：不在缓存中留半截流，回退原始请求原样转发。
			_ = rc.Close()
			rcancel()
			s.lastUsed = time.Now()
			s.mu.Unlock()
			return o.base(ctx, devicePath, rangeHeader, false)
		}
		s.rc, s.cancel, s.pos, s.total, s.hdr = rc, rcancel, ustart, total, hdr.Clone()
	}

	sEnd := end
	if sEnd < 0 || sEnd >= s.total {
		sEnd = s.total - 1
	}
	if start > sEnd {
		// 超出文件末尾等边界情况交回上游原样响应（如 416）。
		s.mu.Unlock()
		return o.base(ctx, devicePath, rangeHeader, false)
	}
	n := sEnd - start + 1
	outHdr := s.hdr.Clone()
	outHdr.Set("Content-Length", strconv.FormatInt(n, 10))
	outHdr.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, sEnd, s.total))
	outHdr.Set("Accept-Ranges", "bytes")
	return &seqSection{entry: s, r: io.LimitReader(s.rc, n)}, outHdr, http.StatusPartialContent, nil
}

// closeStreamLocked 调用方必须持有 entry.mu。
func (s *seqStreamEntry) closeStreamLocked() {
	if s.rc != nil {
		_ = s.rc.Close()
		s.rc = nil
	}
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}

func (o *sequentialStreamOpener) acquireEntry(devicePath string) *seqStreamEntry {
	now := time.Now()
	o.mu.Lock()
	defer o.mu.Unlock()

	var oldestKey string
	var oldestUsed time.Time
	var oldestEntry *seqStreamEntry
	for k, e := range o.streams {
		if e.mu.TryLock() {
			used := e.lastUsed
			expired := now.Sub(used) > seqEntryIdleTTL
			e.mu.Unlock()
			if expired {
				o.deleteEntryLocked(k, e)
				continue
			}
			if oldestKey == "" || used.Before(oldestUsed) {
				oldestKey, oldestUsed, oldestEntry = k, used, e
			}
		}
	}

	if e, ok := o.streams[devicePath]; ok {
		return e
	}
	if len(o.streams) >= maxSeqEntries && oldestKey != "" {
		o.deleteEntryLocked(oldestKey, oldestEntry)
	}
	e := &seqStreamEntry{lastUsed: now}
	o.streams[devicePath] = e
	return e
}

func (o *sequentialStreamOpener) deleteEntryLocked(key string, e *seqStreamEntry) {
	if e.mu.TryLock() {
		e.closeStreamLocked()
		e.mu.Unlock()
	}
	delete(o.streams, key)
}

func parseByteRange(rh string) (start, end int64, ok bool) {
	rh = strings.TrimSpace(rh)
	if rh == "" {
		return 0, -1, true
	}
	if len(rh) < 6 || !strings.EqualFold(rh[:6], "bytes=") {
		return 0, 0, false
	}
	spec := strings.TrimSpace(rh[6:])
	if strings.Contains(spec, ",") {
		return 0, 0, false
	}
	dash := strings.IndexByte(spec, '-')
	if dash <= 0 {
		return 0, 0, false
	}
	a, err := strconv.ParseInt(strings.TrimSpace(spec[:dash]), 10, 64)
	if err != nil || a < 0 {
		return 0, 0, false
	}
	rest := strings.TrimSpace(spec[dash+1:])
	if rest == "" {
		return a, -1, true
	}
	b, err := strconv.ParseInt(rest, 10, 64)
	if err != nil || b < a {
		return 0, 0, false
	}
	return a, b, true
}

func parseContentRange(cr string) (start, total int64, ok bool) {
	cr = strings.TrimSpace(cr)
	if len(cr) < 6 || !strings.EqualFold(cr[:6], "bytes ") {
		return 0, 0, false
	}
	spec := cr[6:]
	slash := strings.LastIndexByte(spec, '/')
	if slash < 0 {
		return 0, 0, false
	}
	t, err := strconv.ParseInt(strings.TrimSpace(spec[slash+1:]), 10, 64)
	if err != nil || t <= 0 {
		return 0, 0, false
	}
	rangePart := strings.TrimSpace(spec[:slash])
	dash := strings.IndexByte(rangePart, '-')
	if dash <= 0 {
		return 0, 0, false
	}
	a, err := strconv.ParseInt(strings.TrimSpace(rangePart[:dash]), 10, 64)
	if err != nil || a < 0 {
		return 0, 0, false
	}
	return a, t, true
}
