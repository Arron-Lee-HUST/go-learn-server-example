// Package middleware 提供 HTTP 中间件：请求 ID、panic 恢复、访问日志、跨域与安全响应头。
//
// 依赖方向约束：本包只依赖 pkg/* 与标准库，不依赖 internal 的其它业务包。
// 需要写出业务响应体时，通过 ErrorHandler 回调由上层（view）注入实现，
// 从而避免 middleware -> view 的反向依赖。
package middleware

import (
	"net/http"

	"example.com/server/pkg/httpx"
)

// Middleware 把一个 http.Handler 包装成另一个 http.Handler。
type Middleware func(http.Handler) http.Handler

// ErrorHandler 负责把 HTTP 错误写入响应。
//
// view.View 的 Failure 方法与此签名完全一致，可直接作为实现注入。
type ErrorHandler func(w http.ResponseWriter, r *http.Request, err *httpx.Error)

// Chain 按声明顺序包装 handler，列表中第一个中间件位于最外层。
//
// 推荐顺序：RequestID -> Recovery -> Logging -> CORS -> SecurityHeaders -> 路由。
// Recovery 位于 Logging 之外，因此它写出的 500 仍会被访问日志如实记录。
func Chain(handler http.Handler, mws ...Middleware) http.Handler {
	if handler == nil {
		handler = http.NotFoundHandler()
	}
	for i := len(mws) - 1; i >= 0; i-- {
		if mws[i] == nil {
			continue
		}
		handler = mws[i](handler)
	}
	return handler
}

// responseRecorder 包装 ResponseWriter 以捕获状态码与响应字节数。
type responseRecorder struct {
	http.ResponseWriter
	status      int
	bytes       int
	wroteHeader bool
}

// newResponseRecorder 创建记录器，初始状态码为 200，与 net/http 的隐式行为一致。
func newResponseRecorder(w http.ResponseWriter) *responseRecorder {
	return &responseRecorder{ResponseWriter: w, status: http.StatusOK}
}

// WriteHeader 记录状态码，且只允许真正下发一次，避免 "superfluous WriteHeader" 日志。
func (r *responseRecorder) WriteHeader(code int) {
	if r.wroteHeader {
		return
	}
	r.wroteHeader = true
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Write 记录字节数；未显式写头时按 net/http 语义补一个 200。
func (r *responseRecorder) Write(b []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	return n, err
}

// Unwrap 让 http.ResponseController 继续访问底层 ResponseWriter，
// 从而保留 Flush / Hijack / SetReadDeadline 等能力。
func (r *responseRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}
