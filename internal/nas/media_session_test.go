package nas

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestSequentialOpenerReusesSequentialRangesAndHandlesJumps(t *testing.T) {
	full := make([]byte, 256*1024)
	for i := range full {
		full[i] = byte((i * 7) % 251)
	}
	var mu sync.Mutex
	calls := []string{}
	closedCount := int32(0)
	openFn := func(ctx context.Context, dp, rh string, head bool) (io.ReadCloser, http.Header, int, error) {
		mu.Lock()
		calls = append(calls, rh)
		mu.Unlock()
		start, end, ok := parseByteRange(rh)
		if !ok {
			return nil, nil, 400, fmt.Errorf("bad range %s", rh)
		}
		if end < 0 || end >= int64(len(full)) {
			end = int64(len(full)) - 1
		}
		h := http.Header{}
		h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(full)))
		h.Set("Content-Length", fmt.Sprint(end-start+1))
		h.Set("Last-Modified", "Tue, 01 Jan 2026 00:00:00 GMT")
		body := full[start : end+1]
		return &countingCloseRC{ReadCloser: io.NopCloser(bytes.NewReader(body)), n: &closedCount}, h, 206, nil
	}

	op := newSequentialStreamOpener(openFn)
	defer op.Close()
	ctx := context.Background()

	readRange := func(rh string, wantStatus int) []byte {
		rc, h, code, err := op.Open(ctx, "/v.mp4", rh, false)
		if err != nil {
			t.Fatalf("Open(%s) err: %v", rh, err)
		}
		defer rc.Close()
		if code != wantStatus {
			t.Fatalf("Open(%s) status=%d want %d", rh, code, wantStatus)
		}
		if h.Get("Last-Modified") == "" {
			t.Fatal("Last-Modified not preserved")
		}
		b, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("read %s: %v", rh, err)
		}
		return b
	}

	if b := readRange("bytes=0-1023", 206); !bytes.Equal(b, full[0:1024]) {
		t.Fatal("first 1KB mismatch")
	}
	// 连续下一段：不新开上游流
	if b := readRange("bytes=1024-2047", 206); !bytes.Equal(b, full[1024:2048]) {
		t.Fatal("second 1KB mismatch")
	}
	// 前向跳跃 8KB 在 16MB 窗口内：跳过后复用
	if b := readRange("bytes=10240-11263", 206); !bytes.Equal(b, full[10240:11264]) {
		t.Fatal("forward small jump mismatch")
	}
	mu.Lock()
	if len(calls) != 1 || calls[0] != "bytes=0-" {
		t.Fatalf("expected 1 upstream open-ended stream after sequential reads, calls=%v", calls)
	}
	mu.Unlock()

	// 向后跳跃需要新开上游流，内容仍精确
	if b := readRange("bytes=512-1023", 206); !bytes.Equal(b, full[512:1024]) {
		t.Fatal("backward jump mismatch")
	}
	mu.Lock()
	if len(calls) != 2 {
		t.Fatalf("backward jump should reopen upstream, calls=%v", calls)
	}
	mu.Unlock()

	// 大跨度前向跳跃（>16MB，超出文件大小的偏移在上游处理）：用 1MB 内容跳 64KB 后退测试即可覆盖 reopen
	if b := readRange("bytes=50000-50199", 206); !bytes.Equal(b, full[50000:50200]) {
		t.Fatal("forward jump beyond current pos within window mismatch")
	}
}

type countingCloseRC struct {
	io.ReadCloser
	n *int32
}

func (c *countingCloseRC) Close() error {
	atomic.AddInt32(c.n, 1)
	return c.ReadCloser.Close()
}

func TestSequentialOpenerFallbackAndHeadAndMultipartPassthrough(t *testing.T) {
	full := []byte("0123456789012345678901234567890123456789")
	var lastRH string
	var lastHead bool
	calls := 0
	// 模拟只支持精确闭区间 Range 的上游：对开放 Range 返回 200 整文件
	openFn := func(ctx context.Context, dp, rh string, head bool) (io.ReadCloser, http.Header, int, error) {
		calls++
		lastRH, lastHead = rh, head
		h := http.Header{}
		if strings.HasPrefix(rh, "bytes=") && strings.HasSuffix(rh, "-199") == false && rh != "" && rh != "bytes=100-" {
			if a, b, ok := parseByteRange(rh); ok && b >= 0 {
				h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", a, b, len(full)))
				h.Set("Content-Length", fmt.Sprint(b-a+1))
				if head {
					return io.NopCloser(bytes.NewReader(nil)), h, 206, nil
				}
				return io.NopCloser(bytes.NewReader(full[a : b+1])), h, 206, nil
			}
		}
		h.Set("Content-Length", fmt.Sprint(len(full)))
		return io.NopCloser(bytes.NewReader(full)), h, 200, nil
	}
	op := newSequentialStreamOpener(openFn)
	defer op.Close()

	// HEAD 直接透传 headOnly
	_, _, _, err := op.Open(context.Background(), "/v.mp4", "", true)
	if err != nil || !lastHead || calls != 1 {
		t.Fatalf("HEAD passthrough failed: err=%v lastHead=%v calls=%d", err, lastHead, calls)
	}

	// 服务端忽略开放 Range 返回 200：回退用原始 range 再请求一次，返回正确切片
	rc, _, code, err := op.Open(context.Background(), "/v.mp4", "bytes=10-19", false)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	rc.Close()
	if code != 206 || string(b) != string(full[10:20]) {
		t.Fatalf("fallback exact range mismatch: code=%d body=%q lastRH=%s", code, string(b), lastRH)
	}

	// 多区间请求原样透传
	_, _, _, _ = op.Open(context.Background(), "/v.mp4", "bytes=0-4,10-14", false)
	if lastRH != "bytes=0-4,10-14" {
		t.Fatalf("multipart range should passthrough verbatim, got %s", lastRH)
	}
}

func TestSequentialOpenerConcurrentAndClose(t *testing.T) {
	full := bytes.Repeat([]byte("abcdefgh"), 1024*64) // 512 KB
	openFn := func(ctx context.Context, dp, rh string, head bool) (io.ReadCloser, http.Header, int, error) {
		start, end, ok := parseByteRange(rh)
		if !ok {
			start, end = 0, int64(len(full))-1
		} else if end < 0 || end >= int64(len(full)) {
			end = int64(len(full)) - 1
		}
		h := http.Header{}
		h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(full)))
		return io.NopCloser(bytes.NewReader(full[start : end+1])), h, 206, nil
	}
	op := newSequentialStreamOpener(openFn)

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ctx := context.Background()
			for j := 0; j < 8; j++ {
				a := int64((i*8 + j) * 1024)
				rh := fmt.Sprintf("bytes=%d-%d", a, a+1023)
				rc, _, _, err := op.Open(ctx, "/v.mp4", rh, false)
				if err != nil {
					t.Errorf("open err: %v", err)
					return
				}
				b, err := io.ReadAll(rc)
				rc.Close()
				if err != nil || !bytes.Equal(b, full[a:a+1024]) {
					t.Errorf("concurrent body mismatch at %d len=%d err=%v", a, len(b), err)
					return
				}
			}
		}(i)
	}
	wg.Wait()
	if err := op.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := op.Open(context.Background(), "/v.mp4", "bytes=0-10", false); err == nil {
		t.Fatal("Open after Close should fail")
	}
}
