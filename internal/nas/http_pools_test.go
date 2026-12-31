package nas

import (
	"net/http"
	"testing"
)

func TestHTTPPoolIsolationAndLimits(t *testing.T) {
	ca := newTestCA(t)
	_, client := startTestServer(t, ca, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	c1, err := client.httpClientForRequest()
	if err != nil {
		t.Fatal(err)
	}
	c2, err := client.httpClientForRequest()
	if err != nil || c1 != c2 {
		t.Fatalf("LuCI httpClient should be cached: %p vs %p err=%v", c1, c2, err)
	}
	_, webdav, err := client.httpClientsForRequest()
	if err != nil {
		t.Fatal(err)
	}
	plugin, err := client.pluginHTTPClientForRequest()
	if err != nil {
		t.Fatal(err)
	}
	plugin2, err := client.pluginHTTPClientForRequest()
	if err != nil || plugin != plugin2 {
		t.Fatalf("plugin client should be cached: %p vs %p err=%v", plugin, plugin2, err)
	}
	if c1 == webdav || c1 == plugin || webdav == plugin {
		t.Fatalf("three pools must be distinct clients: luci=%p dav=%p plugin=%p", c1, webdav, plugin)
	}
	tr1 := c1.Transport.(*http.Transport)
	tr2 := webdav.Transport.(*http.Transport)
	tr3 := plugin.Transport.(*http.Transport)
	if tr1.MaxConnsPerHost != 8 || tr2.MaxConnsPerHost != 16 || tr3.MaxConnsPerHost != 24 {
		t.Fatalf("pool caps = %d, %d, %d; want 8, 16, 24", tr1.MaxConnsPerHost, tr2.MaxConnsPerHost, tr3.MaxConnsPerHost)
	}
}
