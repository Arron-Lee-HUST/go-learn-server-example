// Package httpx 收敛 HTTP 层的通用能力：统一错误模型、请求解码、查询参数绑定与 JSON 响应写出。
//
// 本包只依赖标准库与 pkg/valid，不包含任何业务语义，可被任意项目复用。
package httpx

import (
	"context"
	"errors"
	"fmt"
	"net/http"
)

// 业务错误码。约定：<HTTP 状态码> * 100 + 两位序号，0 表示成功。
// 客户端可以据此做精确分支处理，而不必解析自然语言消息。
const (
	CodeOK            = 0
	CodeBadRequest    = 40000
	CodeUnauthorized  = 40100
	CodeForbidden     = 40300
	CodeNotFound      = 40400
	CodeConflict      = 40900
	CodeUnprocessable = 42200
	CodeTooLarge      = 41300
	CodeInternal      = 50000
	CodeUnavailable   = 50300
	CodeTimeout       = 50400
)

// Error 是可以安全返回给客户端的 HTTP 错误。
//
// Message 面向调用方，必须不含内部实现细节；Err 保存内部原因，仅用于服务端日志。
type Error struct {
	Status  int
	Code    int
	Message string
	Err     error
}

// Error 实现 error 接口。
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Err != nil {
		return fmt.Sprintf("httpx: status=%d code=%d message=%q cause=%v", e.Status, e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("httpx: status=%d code=%d message=%q", e.Status, e.Code, e.Message)
}

// Unwrap 暴露内部原因，使 errors.Is / errors.As 能够穿透 *Error。
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// New 创建指定状态码与业务码的错误。
func New(status, code int, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

// Newf 创建带格式化消息的错误。
func Newf(status, code int, format string, args ...any) *Error {
	return &Error{Status: status, Code: code, Message: fmt.Sprintf(format, args...)}
}

// Wrap 在保留内部原因的前提下创建错误，内部原因不会返回给客户端。
func Wrap(err error, status, code int, format string, args ...any) *Error {
	return &Error{Status: status, Code: code, Message: fmt.Sprintf(format, args...), Err: err}
}

// BadRequest 对应 400，请求语法或参数不合法。
func BadRequest(format string, args ...any) *Error {
	return Newf(http.StatusBadRequest, CodeBadRequest, format, args...)
}

// Unauthorized 对应 401，缺少或无效的认证凭据。
func Unauthorized(format string, args ...any) *Error {
	return Newf(http.StatusUnauthorized, CodeUnauthorized, format, args...)
}

// Forbidden 对应 403，已认证但无权限。
func Forbidden(format string, args ...any) *Error {
	return Newf(http.StatusForbidden, CodeForbidden, format, args...)
}

// NotFound 对应 404，资源不存在。
func NotFound(format string, args ...any) *Error {
	return Newf(http.StatusNotFound, CodeNotFound, format, args...)
}

// Conflict 对应 409，与当前资源状态冲突。
func Conflict(format string, args ...any) *Error {
	return Newf(http.StatusConflict, CodeConflict, format, args...)
}

// Unprocessable 对应 422，请求格式正确但语义无法处理。
func Unprocessable(format string, args ...any) *Error {
	return Newf(http.StatusUnprocessableEntity, CodeUnprocessable, format, args...)
}

// PayloadTooLarge 对应 413，请求体超出上限。
func PayloadTooLarge(format string, args ...any) *Error {
	return Newf(http.StatusRequestEntityTooLarge, CodeTooLarge, format, args...)
}

// Internal 对应 500。为避免泄露实现细节，这里不接受自定义消息；
// 需要附带内部原因时请使用 Wrap(err, http.StatusInternalServerError, CodeInternal, "internal server error")。
func Internal() *Error {
	return New(http.StatusInternalServerError, CodeInternal, "internal server error")
}

// Unavailable 对应 503，服务暂不可用（如正在关闭或依赖不可达）。
func Unavailable(format string, args ...any) *Error {
	return Newf(http.StatusServiceUnavailable, CodeUnavailable, format, args...)
}

// FromError 把任意 error 归一化为 *Error；传入 nil 时返回 nil。
func FromError(err error) *Error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return Wrap(err, http.StatusInternalServerError, CodeInternal, "internal server error")
}

// requestIDKey 是存放请求 ID 的私有上下文键类型，避免与其他包冲突。
type requestIDKey struct{}

// WithRequestID 将请求 ID 写入上下文。
func WithRequestID(ctx context.Context, id string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestIDFromContext 读取上下文中的请求 ID，不存在时返回空字符串。
func RequestIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if id, ok := ctx.Value(requestIDKey{}).(string); ok {
		return id
	}
	return ""
}
