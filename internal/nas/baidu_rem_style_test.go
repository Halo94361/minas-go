package nas

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBaiduRemRootFixStyleInjection(t *testing.T) {
	ca := newTestCA(t)
	client := startWebDAVTestClient(t, ca, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/plugincenter/get_access_token") {
			_, _ = io.WriteString(w, `{"code":0,"data":{"token":"tok"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<html><head><meta charset="utf-8"></head><body><div id="root"></div><script src="./js-bridge.js"></script></body>
</html>`)
	})
	proxy := client.NewPluginProxy(PluginProxyOptions{Prefix: "/p_remtest"})

	rec := httptest.NewRecorder()
	proxy.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/p_remtest/plugin/u1/baidupan/index.html", nil))
	body := rec.Body.String()
	styleIdx := strings.Index(body, baiduRemFixStyle)
	headEndIdx := strings.Index(strings.ToLower(body), "</head>")
	scriptIdx := strings.Index(body, `/__minas/shim.js?kind=baidupan`)
	if styleIdx < 0 || headEndIdx < 0 || styleIdx > headEndIdx {
		t.Fatalf("baidu rem fix style must be inside head: %s", body)
	}
	if scriptIdx < 0 || styleIdx > scriptIdx {
		t.Fatalf("style and plugin shim both expected: %s", body)
	}

	// 影视墙页面不注入该根字号覆盖，避免干扰正常页面。
	wallRec := httptest.NewRecorder()
	proxy.ServeHTTP(wallRec, httptest.NewRequest(http.MethodGet, "/p_remtest/plugin/u1/mediacenter/index.html", nil))
	if strings.Contains(wallRec.Body.String(), "39.2px !important") {
		t.Fatal("wall HTML must not get baidupan rem root override")
	}

	// 无 </head> 时回退到 <head> 开标签之后或文档开头，均有效包含样式。
	for _, h := range []string{`<html><head><title>x</title></head><body></body></html>`, `<html><head><title>x</title><body></body></html>`, `<html><body></body></html>`} {
		if !strings.Contains(injectBaiduRemRootFix(h), "39.2px !important") {
			t.Fatalf("fallback injection failed for %q", h)
		}
	}
}
