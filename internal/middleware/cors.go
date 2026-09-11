package middleware

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// CORSOptions 描述跨域资源共享策略。零值时回退到内置的宽松默认值（仅限开发环境）。
type CORSOptions struct {
	AllowedOrigins   []string
	AllowedMethods   []string
	AllowedHeaders   []string
	AllowCredentials bool
	MaxAge           time.Duration
}

// CORS 默认的兜底取值。
var (
	defaultCORSMethods = []string{
		http.MethodGet, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions,
	}
	defaultCORSHeaders = []string{"Content-Type", "Authorization", "X-Request-ID"}
	defaultCORSMaxAge  = 12 * time.Hour
)

// exposeHeaders 是允许浏览器脚本读取的响应头。
const exposeHeaders = "X-Request-ID, Content-Length"

// CORS 实现跨域资源共享，并直接应答浏览器的预检请求（OPTIONS）。
//
// 规范约束：当 AllowCredentials 为 true 时，Access-Control-Allow-Origin 不得使用 *，
// 必须回显具体来源并附带 Vary: Origin，否则浏览器会拒绝该响应。本实现强制遵守该约束。
func CORS(opts CORSOptions) Middleware {
	allowAll := containsStar(opts.AllowedOrigins)
	originSet := make(map[string]struct{}, len(opts.AllowedOrigins))
	for _, o := range opts.AllowedOrigins {
		if o = strings.TrimSpace(o); o != "" && o != "*" {
			originSet[o] = struct{}{}
		}
	}

	methods := strings.Join(orDefault(opts.AllowedMethods, defaultCORSMethods), ", ")
	headers := strings.Join(orDefault(opts.AllowedHeaders, defaultCORSHeaders), ", ")
	maxAge := opts.MaxAge
	if maxAge <= 0 {
		maxAge = defaultCORSMaxAge
	}
	maxAgeText := strconv.Itoa(int(maxAge / time.Second))

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := strings.TrimSpace(r.Header.Get("Origin"))
			h := w.Header()

			allowed := ""
			switch {
			case origin == "":
				// 同源请求或非浏览器客户端，无需下发 CORS 头。
			case allowAll && !opts.AllowCredentials:
				allowed = "*"
			case allowAll || isAllowedOrigin(originSet, origin):
				allowed = origin
			}

			if allowed != "" {
				h.Set("Access-Control-Allow-Origin", allowed)
				h.Set("Access-Control-Expose-Headers", exposeHeaders)
				if allowed != "*" {
					varyOrigin(h)
				}
				if opts.AllowCredentials {
					h.Set("Access-Control-Allow-Credentials", "true")
				}
			}

			// 预检请求：带 Access-Control-Request-Method 的 OPTIONS。
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				if allowed == "" {
					h.Set("Content-Type", "text/plain; charset=utf-8")
					w.WriteHeader(http.StatusForbidden)
					_, _ = w.Write([]byte("origin not allowed"))
					return
				}
				h.Set("Access-Control-Allow-Methods", methods)
				h.Set("Access-Control-Allow-Headers", headers)
				h.Set("Access-Control-Max-Age", maxAgeText)
				h.Set("Content-Length", "0")
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// isAllowedOrigin 报告来源是否在白名单内（大小写敏感，与浏览器行为一致）。
func isAllowedOrigin(set map[string]struct{}, origin string) bool {
	_, ok := set[origin]
	return ok
}

// containsStar 报告列表中是否包含通配符。
func containsStar(items []string) bool {
	for _, item := range items {
		if strings.TrimSpace(item) == "*" {
			return true
		}
	}
	return false
}

// orDefault 在列表为空时返回兜底值。
func orDefault(items, fallback []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	if len(out) == 0 {
		return fallback
	}
	return out
}

// varyOrigin 幂等地追加 Vary: Origin，避免缓存把不同来源的响应混用。
func varyOrigin(h http.Header) {
	for _, value := range h.Values("Vary") {
		for _, item := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(item), "Origin") {
				return
			}
		}
	}
	h.Add("Vary", "Origin")
}
