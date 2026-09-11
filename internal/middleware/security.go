package middleware

import (
	"net/http"
	"strconv"
	"time"
)

// SecurityOptions 描述基础安全响应头策略。
type SecurityOptions struct {
	// ContentSecurityPolicy 为空时不下发 CSP 头。
	ContentSecurityPolicy string
	// FrameDeny 为 true 时下发 X-Frame-Options: DENY，防止点击劫持。
	FrameDeny bool
	// HSTSMaxAge 大于 0 时下发 Strict-Transport-Security；仅在确认全站 HTTPS 后开启。
	HSTSMaxAge time.Duration
	// ReferrerPolicy 为空时使用 strict-origin-when-cross-origin。
	ReferrerPolicy string
}

// DefaultSecurityOptions 返回适用于本项目的安全头默认值。
func DefaultSecurityOptions() SecurityOptions {
	return SecurityOptions{
		// 页面不加载任何外部资源，因此可以使用最严格的 default-src 'self'。
		ContentSecurityPolicy: "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'",
		FrameDeny:             true,
		HSTSMaxAge:            0,
		ReferrerPolicy:        "strict-origin-when-cross-origin",
	}
}

// SecurityHeaders 为所有响应补充基础安全头。
//
// 说明：不再下发 X-XSS-Protection，现代浏览器已移除该功能，
// 开启它反而可能引入新的攻击面；防护职责由 CSP 承担。
func SecurityHeaders(opts SecurityOptions) Middleware {
	referrer := opts.ReferrerPolicy
	if referrer == "" {
		referrer = "strict-origin-when-cross-origin"
	}
	hsts := ""
	if opts.HSTSMaxAge > 0 {
		hsts = "max-age=" + strconv.Itoa(int(opts.HSTSMaxAge/time.Second))
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Referrer-Policy", referrer)
			h.Set("Cross-Origin-Opener-Policy", "same-origin")
			h.Set("Cross-Origin-Resource-Policy", "same-origin")
			if opts.FrameDeny {
				h.Set("X-Frame-Options", "DENY")
			}
			if opts.ContentSecurityPolicy != "" {
				h.Set("Content-Security-Policy", opts.ContentSecurityPolicy)
			}
			if hsts != "" {
				h.Set("Strict-Transport-Security", hsts)
			}
			next.ServeHTTP(w, r)
		})
	}
}
