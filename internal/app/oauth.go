package app

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// 官方预加载脚本中使用的第三方 OAuth 授权地址（迅雷与百度网盘各自的回调与 client_id）。
const (
	XunleiOAuthClientID = "aAcS2t5OP0hUa0l_"
	BaiduOAuthClientID  = "aFgkz7E1224oyg8zNOxMuW6XQ6uzPHy3"
)

// BuildXunleiOAuthURL 按官方参数拼接迅雷授权地址，redirect_uri 固定为 http://xiaomi.station.local。
func BuildXunleiOAuthURL(state string) string {
	return "https://i.xunlei.com/center/account/personal/oauth/?response_type=code&scope=user%20pan%20pan.mcp&state=" +
		url.QueryEscape(state) + "&client_id=" + url.QueryEscape(XunleiOAuthClientID) +
		"&redirect_uri=http%3A%2F%2Fxiaomi.station.local&sign_out_uri="
}

// BuildBaiduOAuthURL 返回官方百度网盘隐式 token 授权地址（redirect_uri 为 http://HSTest）。
func BuildBaiduOAuthURL() string {
	return "https://openapi.baidu.com/oauth/2.0/authorize?response_type=token&scope=basic%2Cnetdisk&display=mobile&client_id=" +
		url.QueryEscape(BaiduOAuthClientID) + "&device_id=117666691&redirect_uri=http://HSTest"
}

var (
	callbackCodePattern = regexp.MustCompile(`[?&#]code=([^&#]+)`)
	accessTokenPattern  = regexp.MustCompile(`access_token=([^&#]+)`)
)

// ParseXunleiOAuthCallback 从 http://xiaomi.station.local 回调地址提取 URL 解码后的 code。
func ParseXunleiOAuthCallback(rawURL string) (string, bool) {
	raw := strings.TrimSpace(rawURL)
	lower := strings.ToLower(raw)
	if !strings.HasPrefix(lower, "http://xiaomi.station.local") {
		return "", false
	}
	if u, err := url.Parse(raw); err == nil {
		if code := u.Query().Get("code"); code != "" {
			return code, true
		}
		if frag, err := url.ParseQuery(u.Fragment); err == nil {
			if code := frag.Get("code"); code != "" {
				return code, true
			}
		}
	}
	if m := callbackCodePattern.FindStringSubmatch(raw); len(m) == 2 {
		if code, err := url.QueryUnescape(m[1]); err == nil && code != "" {
			return code, true
		}
	}
	return "", false
}

// ParseBaiduOAuthCallback 从包含 hstest 的百度回调地址提取原始大小写的 access_token（通常位于 # fragment）。
func ParseBaiduOAuthCallback(rawURL string) (string, bool) {
	raw := strings.TrimSpace(rawURL)
	if !strings.Contains(strings.ToLower(raw), "hstest") {
		return "", false
	}
	if m := accessTokenPattern.FindStringSubmatch(raw); len(m) == 2 {
		if token, err := url.QueryUnescape(m[1]); err == nil && token != "" {
			return token, true
		}
	}
	return "", false
}

// BaiduURLWithToken 将 token 写入百度网盘页面查询参数并附带时间戳，保留原 hash 路由（与官方 Wn 行为一致）。
func BaiduURLWithToken(pageURL, token string, nowMillis int64) string {
	u, err := url.Parse(strings.TrimSpace(pageURL))
	if err != nil {
		return pageURL
	}
	q := u.Query()
	q.Set("token", token)
	q.Set("t", strconv.FormatInt(nowMillis, 10))
	u.RawQuery = q.Encode()
	return u.String()
}
