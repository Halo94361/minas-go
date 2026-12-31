package nas

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPluginProxyAuthRefreshShimAndIsolation(t *testing.T) {
	ca := newTestCA(t)
	mu := sync.Mutex{}
	tokenVersion := 1
	tokenFetches := 0
	staleNext := false
	seenAcceptEncoding := ""

	currentToken := func() string { return "tok-" + strings.Repeat("x", tokenVersion) }

	_, client := startTestServer(t, ca, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/luci/plugincenter/get_app_list":
			_, _ = io.WriteString(w, `{"code":0,"data":{"app":[{"name":"影视","plugin":"mediacenter","installed":true,"url":"https://localhost:443/plugin/u1x/mediacenter/index.html#/filmAndTelevisionWall_pc"},{"name":"迅雷","plugin":"xunlei","installed":true,"url":"https://localhost:443/plugin/u1x/xunlei/xunlei.cgi#/home"},{"name":"百度网盘","plugin":"baidupan","installed":false,"url":"https://localhost:443/plugin/u1x/baidupan/index.html#/baiduNetdisk_pc"}]}}`)
			return
		case "/cgi-bin/luci/plugincenter/get_access_token":
			mu.Lock()
			tokenFetches++
			v := tokenVersion
			mu.Unlock()
			_, _ = io.WriteString(w, `{"code":0,"data":{"token":"`+"tok-"+strings.Repeat("x", v)+`"}}`)
			return
		}

		if strings.HasPrefix(r.URL.Path, "/cgi-bin/") || strings.HasPrefix(r.URL.Path, "/plugin/") {
			mu.Lock()
			ae := r.Header.Get("Accept-Encoding")
			if ae != "" {
				seenAcceptEncoding = ae
			}
			wantTok := currentToken()
			stale := staleNext
			staleNext = false
			mu.Unlock()
			if stale || r.Header.Get("Authorization") != wantTok || r.Header.Get("Cookie") != "token="+wantTok {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = io.WriteString(w, "unauthorized")
				return
			}
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/mediacenter/index.html"):
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<html><body><script src="./js-bridge.js"></script>`+"\n"+`</body>
</html>`)
		case strings.HasSuffix(r.URL.Path, "/static/app.js"):
			w.Header().Set("Content-Type", "application/javascript")
			_, _ = io.WriteString(w, `console.log("ok");`)
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"code":0,"data":{"ok":true}}`)
		}
	})

	var bridgeReq PluginBridgeRequest
	proxy := client.NewPluginProxy(PluginProxyOptions{
		Prefix: "/p_test123",
		BridgeHandler: func(ctx context.Context, req PluginBridgeRequest) (any, error) {
			bridgeReq = req
			return map[string]any{"code": 0, "echo": req.Method}, nil
		},
	})
	prefix := "/p_test123"

	// 前缀隔离与路径白名单。
	for _, badPath := range []string{"/plugin/u1x/mediacenter/index.html", prefix + "/etc/passwd", prefix + "/other/thing"} {
		rec := httptest.NewRecorder()
		proxy.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, badPath, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("path %s got status %d, want 404", badPath, rec.Code)
		}
	}

	// 未安装插件错误提示。
	if _, err := client.FindPluginApp(context.Background(), PluginKindBaiduPan); err == nil || !strings.Contains(err.Error(), "尚未安装") {
		t.Fatalf("expected uninstalled baidupan error, got %v", err)
	}

	// 正常加载 HTML 页面：token 注入、shim 注入位置在 js-bridge.js 之后且在 </html> 前。
	htmlPath := prefix + "/plugin/u1x/mediacenter/index.html"
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, htmlPath, nil)
	req.Header.Set("Accept-Encoding", "br")
	req.Header.Set("Authorization", "stale-wrong")
	proxy.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("page status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	shimTag := `<script src="/p_test123/__minas/shim.js?kind=wall"></script>`
	idxJS := strings.Index(body, "js-bridge.js")
	idxShim := strings.Index(body, shimTag)
	idxEnd := strings.LastIndex(body, "</html>")
	if idxJS < 0 || idxShim < 0 || idxEnd < 0 || !(idxJS < idxShim && idxShim < idxEnd) {
		t.Fatalf("shim placement wrong: %q", body)
	}
	if rec.Header().Get("Content-Length") != strconv.Itoa(len(body)) {
		t.Fatalf("Content-Length header mismatch: %s vs %d", rec.Header().Get("Content-Length"), len(body))
	}
	mu.Lock()
	if seenAcceptEncoding == "br" {
		t.Fatal("client Accept-Encoding br leaked upstream")
	}
	mu.Unlock()

	// 401 触发刷新 token 重试一次。
	mu.Lock()
	staleNext = true
	tokenVersion = 2
	mu.Unlock()
	rec2 := httptest.NewRecorder()
	proxy.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, htmlPath, nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("after refresh status = %d body=%s", rec2.Code, rec2.Body.String())
	}
	mu.Lock()
	fetches := tokenFetches
	mu.Unlock()
	if fetches != 2 {
		t.Fatalf("tokenFetches = %d, want 2 after refresh", fetches)
	}

	// 非 HTML 资源原样透传。
	jsRec := httptest.NewRecorder()
	proxy.ServeHTTP(jsRec, httptest.NewRequest(http.MethodGet, prefix+"/plugin/u1x/mediacenter/static/app.js", nil))
	if jsRec.Code != http.StatusOK || jsRec.Body.String() != `console.log("ok");` || strings.Contains(jsRec.Body.String(), "__minas") {
		t.Fatalf("JS asset corrupted: status=%d body=%q", jsRec.Code, jsRec.Body.String())
	}

	// shim 本身内容与桥接来源推导；插件页 shim 开启 microApp 桥接，影视墙保持 false。
	shimRec := httptest.NewRecorder()
	proxy.ServeHTTP(shimRec, httptest.NewRequest(http.MethodGet, prefix+"/__minas/shim.js?kind=wall", nil))
	shimBody := shimRec.Body.String()
	if !strings.Contains(shimBody, "window.hs_callHandler") || !strings.Contains(shimBody, `"/p_test123/__minas/bridge"`) || !strings.Contains(shimBody, `var PREFIX = "/p_test123"`) || !strings.Contains(shimBody, `var IS_PLUGIN = false`) {
		t.Fatalf("wall shim content missing markers: %s", shimBody)
	}
	pluginShimRec := httptest.NewRecorder()
	proxy.ServeHTTP(pluginShimRec, httptest.NewRequest(http.MethodGet, prefix+"/__minas/shim.js?kind=xunlei", nil))
	if !strings.Contains(pluginShimRec.Body.String(), `var IS_PLUGIN = true`) || !strings.Contains(pluginShimRec.Body.String(), `window.microApp`) {
		t.Fatal("plugin shim should enable microApp bridge")
	}

	bridgeBody := `{"method":"openvideo","params":{"index":2}}`
	bRec := httptest.NewRecorder()
	bReq := httptest.NewRequest(http.MethodPost, prefix+"/__minas/bridge", strings.NewReader(bridgeBody))
	bReq.Header.Set("Referer", "http://127.0.0.1:50000"+prefix+"/plugin/u1x/xunlei/xunlei.cgi")
	proxy.ServeHTTP(bRec, bReq)
	if bRec.Code != http.StatusOK || bridgeReq.Source != PluginKindXunlei || bridgeReq.Method != "openvideo" {
		t.Fatalf("bridge dispatch source=%q status=%d body=%s", bridgeReq.Source, bRec.Code, bRec.Body.String())
	}
	var decoded map[string]any
	if err := json.Unmarshal(bRec.Body.Bytes(), &decoded); err != nil || decoded["echo"] != "openvideo" {
		t.Fatalf("bridge response = %s err=%v", bRec.Body.String(), err)
	}

	// 启动真实回环监听并测试 PageURL 与 Close。
	base, err := proxy.Start()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(base, "http://127.0.0.1:") || !strings.HasSuffix(base, prefix) {
		t.Fatalf("base URL = %s", base)
	}
	u, err := proxy.PageURL(context.Background(), PluginKindWall)
	if err != nil {
		t.Fatal(err)
	}
	wantSuffix := prefix + "/plugin/u1x/mediacenter/index.html#/filmAndTelevisionWall_pc"
	if !strings.HasSuffix(u, wantSuffix) {
		t.Fatalf("PageURL = %s, want suffix %s", u, wantSuffix)
	}
	// 通过真实 HTTP 访问一次页面确认监听可用。
	httpClient := &http.Client{Timeout: 3 * time.Second}
	resp, err := httpClient.Get(u)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("live local proxy GET failed: resp=%v err=%v", resp, err)
	}
	_ = resp.Body.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := proxy.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := httpClient.Get(u); err == nil {
		t.Fatal("request succeeded after proxy Close")
	}
}
