package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// runSecurity 用指定策略执行一次请求并返回响应头。
func runSecurity(opts SecurityOptions) http.Header {
	handler := SecurityHeaders(opts)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	return rec.Header()
}

func TestDefaultSecurityOptions(t *testing.T) {
	h := runSecurity(DefaultSecurityOptions())

	wants := map[string]string{
		"X-Content-Type-Options":       "nosniff",
		"Referrer-Policy":              "strict-origin-when-cross-origin",
		"Cross-Origin-Opener-Policy":   "same-origin",
		"Cross-Origin-Resource-Policy": "same-origin",
		"X-Frame-Options":              "DENY",
	}
	for key, want := range wants {
		if got := h.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}

	csp := h.Get("Content-Security-Policy")
	if csp == "" {
		t.Fatal("默认策略应下发 CSP")
	}
	for _, directive := range []string{"default-src", "script-src 'none'", "frame-ancestors 'none'", "base-uri"} {
		if !strings.Contains(csp, directive) {
			t.Errorf("CSP 缺少指令 %q, 实际: %s", directive, csp)
		}
	}
	// HSTS 默认关闭：仅在确认全站 HTTPS 后才应启用。
	if got := h.Get("Strict-Transport-Security"); got != "" {
		t.Errorf("默认不应下发 HSTS, got %q", got)
	}
	// 现代浏览器已移除 XSS Auditor，不应再下发该头。
	if got := h.Get("X-XSS-Protection"); got != "" {
		t.Errorf("不应下发 X-XSS-Protection, got %q", got)
	}
}

func TestSecurityHeadersWithHSTS(t *testing.T) {
	opts := DefaultSecurityOptions()
	opts.HSTSMaxAge = 48 * time.Hour
	h := runSecurity(opts)
	if got, want := h.Get("Strict-Transport-Security"), "max-age=172800"; got != want {
		t.Errorf("HSTS = %q, want %q", got, want)
	}
}

func TestSecurityHeadersZeroValueKeepsSafeBaseline(t *testing.T) {
	h := runSecurity(SecurityOptions{})
	if got := h.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got, want := h.Get("Referrer-Policy"), "strict-origin-when-cross-origin"; got != want {
		t.Errorf("Referrer-Policy = %q, want 兜底值 %q", got, want)
	}
	if got := h.Get("Content-Security-Policy"); got != "" {
		t.Errorf("未配置 CSP 时不应下发, got %q", got)
	}
	if got := h.Get("X-Frame-Options"); got != "" {
		t.Errorf("FrameDeny=false 时不应下发 X-Frame-Options, got %q", got)
	}
	if got := h.Get("Strict-Transport-Security"); got != "" {
		t.Errorf("HSTSMaxAge=0 时不应下发 HSTS, got %q", got)
	}
}

func TestSecurityHeadersHonorsCustomReferrerPolicy(t *testing.T) {
	opts := SecurityOptions{ReferrerPolicy: "no-referrer", ContentSecurityPolicy: "default-src 'none'"}
	h := runSecurity(opts)
	if got := h.Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("Referrer-Policy = %q, want no-referrer", got)
	}
	if got := h.Get("Content-Security-Policy"); got != "default-src 'none'" {
		t.Errorf("CSP = %q, want 自定义值", got)
	}
}

func TestSecurityHeadersDoesNotAlterResponse(t *testing.T) {
	handler := SecurityHeaders(DefaultSecurityOptions())(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("created"))
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/users", nil))
	if rec.Code != http.StatusCreated || rec.Body.String() != "created" {
		t.Errorf("中间件改变了响应: code=%d body=%q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Errorf("Content-Type 被覆盖: %q", got)
	}
}
