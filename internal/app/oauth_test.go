package app

import (
	"strings"
	"testing"
)

func TestOAuthURLAndCallbackParsing(t *testing.T) {
	xu := BuildXunleiOAuthURL("20261231120000_abcd")
	for _, want := range []string{"https://i.xunlei.com/center/account/personal/oauth/", "client_id=aAcS2t5OP0hUa0l_", "redirect_uri=http%3A%2F%2Fxiaomi.station.local", "state=20261231120000_abcd"} {
		if !strings.Contains(xu, want) {
			t.Fatalf("xunlei url missing %s: %s", want, xu)
		}
	}
	if code, ok := ParseXunleiOAuthCallback("http://xiaomi.station.local/?code=abc%2B123&state=xyz"); !ok || code != "abc+123" {
		t.Fatalf("xunlei callback parse = %q %v", code, ok)
	}
	if _, ok := ParseXunleiOAuthCallback("http://evil.example/?code=bad"); ok {
		t.Fatal("non-xiaomi.station.local callback must be rejected")
	}
	if _, ok := ParseXunleiOAuthCallback("http://xiaomi.station.local/?state=nocode"); ok {
		t.Fatal("missing code must return false")
	}

	bu := BuildBaiduOAuthURL()
	if !strings.Contains(bu, "redirect_uri=http://HSTest") || !strings.Contains(bu, "client_id="+BaiduOAuthClientID) {
		t.Fatalf("baidu url = %s", bu)
	}
	if token, ok := ParseBaiduOAuthCallback("http://HSTest/#access_token=AbC.Tok123-xyz&expires_in=2592000"); !ok || token != "AbC.Tok123-xyz" {
		t.Fatalf("baidu callback parse = %q %v", token, ok)
	}
	if _, ok := ParseBaiduOAuthCallback("https://openapi.baidu.com/other#access_token=nope"); ok {
		t.Fatal("non-hstest URL must be rejected")
	}

	page := "http://127.0.0.1:18080/p_ab/plugin/u1/baidupan/index.html?foo=1#/baiduNetdisk_pc"
	withTok := BaiduURLWithToken(page, "Tok.123", 1700000000000)
	if !strings.Contains(withTok, "#/baiduNetdisk_pc") || !strings.Contains(withTok, "foo=1") {
		t.Fatalf("baidu page URL lost hash or query: %s", withTok)
	}
	if _, ok := ParseBaiduOAuthCallback(withTok); ok {
		t.Fatal("plugin page URL is not OAuth callback")
	}
	uIdx := strings.Index(withTok, "token=Tok.123")
	if uIdx < 0 || strings.Index(withTok, "token=") > strings.LastIndex(withTok, "#") && strings.LastIndex(withTok, "#") >= 0 {
		// token= 参数必须位于 hash 之前。
		hashIdx := strings.Index(withTok, "#")
		if hashIdx >= 0 && uIdx > hashIdx {
			t.Fatalf("token query placed after hash: %s", withTok)
		}
	}
}
