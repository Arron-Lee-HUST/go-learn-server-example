package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	"example.com/server/pkg/httpx"
)

// Recovery 捕获 handler 链中的 panic：记录堆栈后返回统一 500 响应，
// 避免单个请求的异常导致整个进程退出。
//
// 注意：若响应头已经下发（handler 在写出部分内容后才 panic），状态码无法再改写，
// 此时只记录日志，避免产生 "superfluous WriteHeader" 之类的二次错误。
func Recovery(log *slog.Logger, onError ErrorHandler) Middleware {
	if log == nil {
		log = slog.Default()
	}
	if onError == nil {
		onError = defaultErrorHandler
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rec := newResponseRecorder(w)

			defer func() {
				recovered := recover()
				if recovered == nil {
					return
				}

				requestID := httpx.RequestIDFromContext(r.Context())
				log.ErrorContext(r.Context(), "panic recovered",
					"panic", fmt.Sprintf("%v", recovered),
					"method", r.Method,
					"path", r.URL.Path,
					"request_id", requestID,
					"remote_ip", ClientIP(r),
					"stack", string(debug.Stack()),
				)

				if rec.wroteHeader {
					// 响应已部分写出，无法安全地改写为 500。
					return
				}
				onError(rec, r, httpx.Wrap(
					fmt.Errorf("panic: %v", recovered),
					http.StatusInternalServerError, httpx.CodeInternal, "internal server error"))
			}()

			next.ServeHTTP(rec, r)
		})
	}
}

// defaultErrorHandler 在未注入 view 时的兜底错误响应，保证中间件可独立使用。
func defaultErrorHandler(w http.ResponseWriter, r *http.Request, err *httpx.Error) {
	he := err
	if he == nil {
		he = httpx.Internal()
	}
	status := he.Status
	if status == 0 {
		status = http.StatusInternalServerError
	}
	payload := map[string]any{
		"code":       he.Code,
		"message":    he.Message,
		"request_id": httpx.RequestIDFromContext(r.Context()),
	}
	if writeErr := httpx.WriteJSON(w, status, payload); writeErr != nil {
		http.Error(w, http.StatusText(status), status)
	}
}
