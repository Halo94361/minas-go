package nas

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// APIError 表示设备 LuCI 返回的业务错误。
type APIError struct {
	Code    int
	Message string
}

// Error 返回业务错误描述。
func (e *APIError) Error() string {
	description := APIErrorDescription(e.Code)
	message := strings.TrimSpace(e.Message)
	switch {
	case description != "" && message != "":
		return fmt.Sprintf("设备接口返回错误 %d（%s）: %s", e.Code, description, message)
	case description != "":
		return fmt.Sprintf("设备接口返回错误 %d（%s）", e.Code, description)
	case message != "":
		return fmt.Sprintf("设备接口返回错误 %d: %s", e.Code, message)
	default:
		return fmt.Sprintf("设备接口返回错误 %d", e.Code)
	}
}

// HTTPError 表示设备接口返回非 2xx 状态码。
type HTTPError struct {
	StatusCode int
	Status     string
}

// Error 返回 HTTP 错误描述。
func (e *HTTPError) Error() string {
	if e.Status != "" {
		return fmt.Sprintf("设备接口返回 HTTP %s", e.Status)
	}
	return fmt.Sprintf("设备接口返回 HTTP %d", e.StatusCode)
}

// IsAuthError 报告错误是否来自 401 或 403 响应。
func IsAuthError(err error) bool {
	var httpErr *HTTPError
	return errors.As(err, &httpErr) && (httpErr.StatusCode == 401 || httpErr.StatusCode == 403)
}

// APIErrorDescription 返回已知业务错误码的说明。
func APIErrorDescription(code int) string {
	switch code {
	case 1011:
		return "设备已关机"
	case 1012:
		return "用户受限"
	case 1013:
		return "设备升级中"
	case 1014:
		return "设备扩容中"
	case 1015, 1016, 1017:
		return "设备正在删除数据"
	case 1019:
		return "设备关机中"
	case 1110:
		return "设备正在后台计算哈希"
	default:
		return ""
	}
}

// DeviceStatusDescription 返回设备状态码的说明。
func DeviceStatusDescription(status int) string {
	switch status {
	case 0:
		return "关机"
	case 1:
		return "开机"
	case 2:
		return "扩容中"
	case 3:
		return "升级中"
	case 4:
		return "删除数据中"
	case 5:
		return "用户超限"
	case 10:
		return "关机中"
	default:
		return ""
	}
}

func resultMessage(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return strings.TrimSpace(text)
	}
	var object struct {
		Message string `json:"message"`
		Msg     string `json:"msg"`
		Error   string `json:"error"`
	}
	if json.Unmarshal(raw, &object) == nil {
		for _, value := range []string{object.Message, object.Msg, object.Error} {
			if trimmed := strings.TrimSpace(value); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}
