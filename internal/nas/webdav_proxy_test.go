package nas

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestPluginWebDAVReadOnlyForwardAndShimRewrite(t *testing.T) {
	ca := newTestCA(t)
	var gotMethod, gotPath, gotAuth, gotRange string
	writeMethods := 0
	client := startWebDAVTestClient(t, ca, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/plugincenter/get_access_token") {
			_, _ = w.Write([]byte(`{"code":0,"data":{"token":"test-plugin-token"}}`))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/cgi-bin/") {
			_, _ = w.Write([]byte(`{"code":0,"data":{"webDAV":{"username":"u1","password":"secret123","alias_root":"/home/u1","port":5000}}}`))
			return
		}
		switch r.Method {
		case http.MethodHead:
			gotMethod = r.Method
			gotPath = r.URL.EscapedPath()
			gotAuth = r.Header.Get("Authorization")
			if strings.Contains(r.URL.Path, "missing") {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Length", "123456")
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			gotRange = r.Header.Get("Range")
			_, _ = w.Write([]byte("partial-bytes"))
		default:
			if r.Method == "MKCOL" || r.Method == "PUT" || r.Method == "DELETE" || r.Method == "MOVE" {
				writeMethods++
			}
			w.WriteHeader(http.StatusCreated)
		}
	})

	proxy := client.NewPluginProxy(PluginProxyOptions{Prefix: "/p_davtest"})
	const auth = "Basic dTE6c2VjcmV0MTIz"

	// 预播放 HEAD 校验请求经代理 mTLS + Basic 转发到真实设备 WebDAV 端口。
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodHead, "/p_davtest/__webdav/pool0/data/video/%E7%94%B5%E5%BD%B1.mkv", nil)
	req.Header.Set("Authorization", auth)
	proxy.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("HEAD proxy status = %d body=%s", rec.Code, rec.Body.String())
	}
	if gotMethod != http.MethodHead || gotPath != "/pool0/data/video/%E7%94%B5%E5%BD%B1.mkv" || gotAuth != auth {
		t.Fatalf("upstream saw method=%s path=%s auth=%s", gotMethod, gotPath, gotAuth)
	}
	if rec.Header().Get("Content-Length") != "123456" {
		t.Fatalf("Content-Length = %q", rec.Header().Get("Content-Length"))
	}

	// 404 状态透传给页面（页面据此提示「文件路径已失效」而不是「网络超时」）。
	rec404 := httptest.NewRecorder()
	proxy.ServeHTTP(rec404, httptest.NewRequest(http.MethodHead, "/p_davtest/__webdav/pool0/data/missing.mkv", nil))
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("missing HEAD status = %d, want 404", rec404.Code)
	}

	// GET 带 Range 正常转发。
	recGet := httptest.NewRecorder()
	getReq := httptest.NewRequest(http.MethodGet, "/p_davtest/__webdav/pool0/data/video/a.mkv", nil)
	getReq.Header.Set("Range", "bytes=0-15")
	proxy.ServeHTTP(recGet, getReq)
	if recGet.Code != http.StatusOK || gotRange != "bytes=0-15" || recGet.Body.String() != "partial-bytes" {
		t.Fatalf("GET proxy failed: status=%d range=%q body=%q", recGet.Code, gotRange, recGet.Body.String())
	}

	// 写方法一律拒绝且不打到上游。
	for _, m := range []string{"MKCOL", "PUT", "DELETE"} {
		recW := httptest.NewRecorder()
		proxy.ServeHTTP(recW, httptest.NewRequest(m, "/p_davtest/__webdav/pool0/data/a", nil))
		if recW.Code != http.StatusMethodNotAllowed {
			t.Fatalf("method %s status = %d, want 405", m, recW.Code)
		}
	}
	if writeMethods != 0 {
		t.Fatalf("write methods reached upstream: %d", writeMethods)
	}

	// 未带随机前缀直接请求 /__webdav 仍然 404 隔离。
	recRaw := httptest.NewRecorder()
	proxy.ServeHTTP(recRaw, httptest.NewRequest(http.MethodHead, "/__webdav/pool0/data/a", nil))
	if recRaw.Code != http.StatusNotFound {
		t.Fatalf("non-prefixed webdav path status = %d, want 404", recRaw.Code)
	}

	// shim 包含 WebDAV 端口改写规则与实际端口值。
	shimRec := httptest.NewRecorder()
	proxy.ServeHTTP(shimRec, httptest.NewRequest(http.MethodGet, "/p_davtest/__minas/shim.js?kind=wall", nil))
	shim := shimRec.Body.String()
	wantPort := strconv.Quote(strconv.Itoa(client.WebDAVPort()))
	if !strings.Contains(shim, "var WEBDAV_PORT = "+wantPort) || !strings.Contains(shim, "'/__webdav'") || !strings.Contains(shim, "parsed.port === WEBDAV_PORT") {
		t.Fatalf("shim missing webdav rewrite rules: %s", shim[:min(len(shim), 600)])
	}
}
