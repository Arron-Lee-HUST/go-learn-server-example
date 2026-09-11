package middleware

import (
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"example.com/server/pkg/httpx"
)

// 代理头名称，按优先级从高到低排列。
var forwardedHeaders = []string{"X-Forwarded-For", "X-Real-IP"}

// Logging 输出结构化访问日志：方法、路径、状态码、耗时、客户端 IP 与请求 ID。
//
// skipPaths 中的路径不记录日志，通常用于剔除高频探针，避免淹没真实流量。
// 日志级别按状态码分级：5xx -> Error，4xx -> Warn，其余 -> Info。
func Logging(log *slog.Logger, skipPaths ...string) Middleware {
	if log == nil {
		log = slog.Default()
	}
	skip := make(map[string]struct{}, len(skipPaths))
	for _, p := range skipPaths {
		if p = strings.TrimSpace(p); p != "" {
			skip[p] = struct{}{}
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := skip[r.URL.Path]; ok {
				next.ServeHTTP(w, r)
				return
			}

			start := time.Now()
			rec := newResponseRecorder(w)
			next.ServeHTTP(rec, r)
			latency := time.Since(start)

			attrs := []any{
				"request_id", httpx.RequestIDFromContext(r.Context()),
				"method", r.Method,
				"path", r.URL.Path,
				"query", r.URL.RawQuery,
				"proto", r.Proto,
				"status", rec.status,
				"bytes", rec.bytes,
				"latency", latency.String(),
				"latency_ms", latency.Milliseconds(),
				"remote_ip", ClientIP(r),
				"user_agent", r.UserAgent(),
			}

			switch {
			case rec.status >= http.StatusInternalServerError:
				log.ErrorContext(r.Context(), "http request", attrs...)
			case rec.status >= http.StatusBadRequest:
				log.WarnContext(r.Context(), "http request", attrs...)
			default:
				log.InfoContext(r.Context(), "http request", attrs...)
			}
		})
	}
}

// ClientIP 解析客户端 IP。
//
// 安全提示：X-Forwarded-For / X-Real-IP 可被客户端伪造，只有在服务确实部署于
// 可信反向代理（Nginx、ALB、Cloudflare 等）之后时才应信任它们。若服务直接暴露，
// 建议在反向代理处覆盖这些头，或改为只使用 RemoteAddr。
func ClientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	for _, header := range forwardedHeaders {
		value := strings.TrimSpace(r.Header.Get(header))
		if value == "" {
			continue
		}
		// X-Forwarded-For 形如 "client, proxy1, proxy2"，最左侧为原始客户端。
		if idx := strings.IndexByte(value, ','); idx >= 0 {
			value = strings.TrimSpace(value[:idx])
		}
		if value != "" {
			return value
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}
