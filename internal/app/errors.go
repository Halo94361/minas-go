package app

import (
	"context"
	"errors"
	"fmt"

	"minas-go/internal/nas"
)

// AppError 是后端向界面返回的结构化错误，包含错误码、可读说明与原始原因。
type AppError struct {
	Code    string
	Message string
	Cause   error
}

func (e *AppError) Error() string {
	switch {
	case e.Message != "" && e.Cause != nil:
		return e.Message + "：" + e.Cause.Error()
	case e.Message != "":
		return e.Message
	case e.Cause != nil:
		return e.Cause.Error()
	default:
		return e.Code
	}
}

func (e *AppError) Unwrap() error { return e.Cause }

func wrapAppError(err error, code, message string) error {
	if err == nil {
		return nil
	}
	var appErr *AppError
	if errors.As(err, &appErr) {
		return err
	}
	switch {
	case errors.Is(err, context.Canceled):
		return &AppError{Code: "CANCELED", Message: "操作已取消", Cause: err}
	case errors.Is(err, context.DeadlineExceeded):
		return &AppError{Code: "TIMEOUT", Message: "连接设备超时，请确认设备在线", Cause: err}
	case nas.IsAuthError(err):
		return &AppError{Code: "AUTH", Message: "设备鉴权失败，请确认证书有效或 WebDAV 凭据可用", Cause: err}
	}
	var apiErr *nas.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.Code {
		case 1011, 1012, 1013, 1014, 1015, 1016, 1017, 1019:
			return &AppError{Code: "DEVICE_BUSY", Message: nas.APIErrorDescription(apiErr.Code) + "，当前操作暂不可用", Cause: err}
		}
		return &AppError{Code: fmt.Sprintf("API_%d", apiErr.Code), Message: message, Cause: err}
	}
	return &AppError{Code: code, Message: message, Cause: err}
}
