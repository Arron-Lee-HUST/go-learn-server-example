package middleware

import (
	"net/http"
	"strings"

	"example.com/server/pkg/httpx"
	"example.com/server/pkg/uuid"
)

// HeaderRequestID 是贯穿客户端与服务端的请求 ID 头名称。
const HeaderRequestID = "X-Request-ID"

// maxRequestIDLen 限制客户端传入 ID 的长度，防止日志膨胀与日志注入。
const maxRequestIDLen = 128

// RequestID 为每个请求分配唯一 ID：
// 优先复用客户端传入的合法值（便于全链路追踪），否则生成 UUID v4。
// ID 同时写入上下文与响应头，客户端可凭它在服务端日志中检索本次请求。
func RequestID(header string) Middleware {
	if strings.TrimSpace(header) == "" {
		header = HeaderRequestID
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := sanitizeRequestID(r.Header.Get(header))
			if id == "" {
				id = uuid.NewString()
			}
			w.Header().Set(header, id)
			next.ServeHTTP(w, r.WithContext(httpx.WithRequestID(r.Context(), id)))
		})
	}
}

// FromRequest 取出请求上下文中的请求 ID。
func FromRequest(r *http.Request) string {
	if r == nil {
		return ""
	}
	return httpx.RequestIDFromContext(r.Context())
}

// sanitizeRequestID 清洗外部传入的请求 ID：过长或含控制字符时一律丢弃并重新生成。
func sanitizeRequestID(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > maxRequestIDLen {
		return ""
	}
	for _, r := range trimmed {
		if r <= ' ' || r == 0x7f {
			return ""
		}
	}
	return trimmed
}
