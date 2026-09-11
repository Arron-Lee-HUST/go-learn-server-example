package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// okHandler 返回一个记录是否被调用的下游处理器。
func okHandler(called *bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		*called = true
		w.WriteHeader(http.StatusOK)
	})
}

// doCORS 以指定来源与方法执行一次请求，返回响应与下游是否被调用。
func doCORS(t *testing.T, opts CORSOptions, method, origin string, headers map[string]string) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	called := false
	handler := CORS(opts)(okHandler(&called))
	req := httptest.NewRequest(method, "/users", nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec, called
}

func TestCORSSkipsSameOriginRequests(t *testing.T) {
	rec, called := doCORS(t, CORSOptions{AllowedOrigins: []string{"*"}}, http.MethodGet, "", nil)
	if !called {
		t.Error("无 Origin 的请求应继续交给下游处理")
	}
	if rec.Code != http.StatusOK {
		t.Errorf("状态码 = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("同源请求不应下发 ACAO, got %q", got)
	}
}

func TestCORSEchoesWhitelistedOrigin(t *testing.T) {
	opts := CORSOptions{AllowedOrigins: []string{"https://app.example.com", "  "}, AllowCredentials: true}
	rec, called := doCORS(t, opts, http.MethodGet, "https://app.example.com", nil)
	if !called || rec.Code != http.StatusOK {
		t.Fatalf("下游未被正常调用: called=%v code=%d", called, rec.Code)
	}
	h := rec.Header()
	if got := h.Get("Access-Control-Allow-Origin"); got != "https://app.example.com" {
		t.Errorf("ACAO = %q, want 回显来源", got)
	}
	if got := h.Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("Allow-Credentials = %q, want true", got)
	}
	if got := h.Get("Access-Control-Expose-Headers"); got != exposeHeaders {
		t.Errorf("Expose-Headers = %q, want %q", got, exposeHeaders)
	}
	if got := h.Values("Vary"); len(got) != 1 || got[0] != "Origin" {
		t.Errorf("Vary = %v, want [Origin]", got)
	}
}

func TestCORSRejectsUnknownOriginForSimpleRequest(t *testing.T) {
	opts := CORSOptions{AllowedOrigins: []string{"https://app.example.com"}}
	rec, called := doCORS(t, opts, http.MethodGet, "https://evil.example.com", nil)
	if !called {
		t.Error("非预检请求仍应交给下游，由业务决定响应")
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("非白名单来源不应下发 ACAO, got %q", got)
	}
}

func TestCORSWildcardWithoutCredentials(t *testing.T) {
	rec, _ := doCORS(t, CORSOptions{AllowedOrigins: []string{"*"}}, http.MethodGet, "https://any.example.com", nil)
	h := rec.Header()
	if got := h.Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("ACAO = %q, want *", got)
	}
	if got := h.Values("Vary"); len(got) != 0 {
		t.Errorf("通配符模式不应追加 Vary, got %v", got)
	}
	if got := h.Get("Access-Control-Allow-Credentials"); got != "" {
		t.Errorf("未开启凭证时不应下发 Allow-Credentials, got %q", got)
	}
}

func TestCORSWildcardWithCredentialsEchoesOrigin(t *testing.T) {
	// 规范约束：AllowCredentials 为 true 时 ACAO 不得为 *。
	opts := CORSOptions{AllowedOrigins: []string{"*"}, AllowCredentials: true}
	rec, _ := doCORS(t, opts, http.MethodGet, "https://any.example.com", nil)
	h := rec.Header()
	if got := h.Get("Access-Control-Allow-Origin"); got != "https://any.example.com" {
		t.Errorf("ACAO = %q, want 回显具体来源", got)
	}
	if got := h.Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("Allow-Credentials = %q, want true", got)
	}
	if got := h.Values("Vary"); len(got) != 1 || got[0] != "Origin" {
		t.Errorf("Vary = %v, want [Origin]", got)
	}
}

func TestCORSPreflightAllowed(t *testing.T) {
	opts := CORSOptions{
		AllowedOrigins: []string{"https://app.example.com"},
		AllowedMethods: []string{"GET", "POST"},
		AllowedHeaders: []string{"X-Api-Key"},
		MaxAge:         time.Minute,
	}
	rec, called := doCORS(t, opts, http.MethodOptions, "https://app.example.com",
		map[string]string{"Access-Control-Request-Method": "POST", "Access-Control-Request-Headers": "X-Api-Key"})

	if called {
		t.Error("预检请求应由中间件直接应答，不应进入下游")
	}
	if rec.Code != http.StatusNoContent {
		t.Errorf("状态码 = %d, want 204", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("预检响应体应为空, got %q", rec.Body.String())
	}
	h := rec.Header()
	if got := h.Get("Access-Control-Allow-Methods"); got != "GET, POST" {
		t.Errorf("Allow-Methods = %q, want %q", got, "GET, POST")
	}
	if got := h.Get("Access-Control-Allow-Headers"); got != "X-Api-Key" {
		t.Errorf("Allow-Headers = %q, want %q", got, "X-Api-Key")
	}
	if got := h.Get("Access-Control-Max-Age"); got != "60" {
		t.Errorf("Max-Age = %q, want 60", got)
	}
	if got := h.Get("Content-Length"); got != "0" {
		t.Errorf("Content-Length = %q, want 0", got)
	}
}

func TestCORSPreflightUsesDefaultMethodsAndMaxAge(t *testing.T) {
	rec, _ := doCORS(t, CORSOptions{AllowedOrigins: []string{"*"}}, http.MethodOptions, "https://any.example.com",
		map[string]string{"Access-Control-Request-Method": "DELETE"})
	h := rec.Header()
	if got := h.Get("Access-Control-Max-Age"); got != "43200" {
		t.Errorf("Max-Age = %q, want 默认 12 小时(43200)", got)
	}
	methods := h.Get("Access-Control-Allow-Methods")
	for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
		if !containsToken(methods, method) {
			t.Errorf("默认 Allow-Methods = %q, 缺少 %s", methods, method)
		}
	}
	headers := h.Get("Access-Control-Allow-Headers")
	for _, header := range []string{"Content-Type", "Authorization", "X-Request-ID"} {
		if !containsToken(headers, header) {
			t.Errorf("默认 Allow-Headers = %q, 缺少 %s", headers, header)
		}
	}
}

func TestCORSPreflightRejectsUnknownOrigin(t *testing.T) {
	opts := CORSOptions{AllowedOrigins: []string{"https://app.example.com"}}
	rec, called := doCORS(t, opts, http.MethodOptions, "https://evil.example.com",
		map[string]string{"Access-Control-Request-Method": "POST"})
	if called {
		t.Error("被拒绝的预检不应进入下游")
	}
	if rec.Code != http.StatusForbidden {
		t.Errorf("状态码 = %d, want 403", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("被拒绝的预检不应下发 ACAO, got %q", got)
	}
	if rec.Body.String() != "origin not allowed" {
		t.Errorf("响应体 = %q, want %q", rec.Body.String(), "origin not allowed")
	}
}

func TestCORSOptionsRequestWithoutPreflightHintFallsThrough(t *testing.T) {
	// 普通的 OPTIONS（不带 Access-Control-Request-Method）不是预检，应交给路由处理。
	rec, called := doCORS(t, CORSOptions{AllowedOrigins: []string{"*"}}, http.MethodOptions, "https://any.example.com", nil)
	if !called {
		t.Error("非预检的 OPTIONS 应进入下游")
	}
	if rec.Code != http.StatusOK {
		t.Errorf("状态码 = %d, want 200", rec.Code)
	}
}

func TestVaryOriginIsIdempotent(t *testing.T) {
	h := http.Header{}
	h.Set("Vary", "Accept-Encoding")
	varyOrigin(h)
	varyOrigin(h)
	if got := h.Values("Vary"); len(got) != 2 || got[1] != "Origin" {
		t.Errorf("Vary = %v, want [Accept-Encoding Origin]", got)
	}
	varyOrigin(h)
	if got := h.Values("Vary"); len(got) != 2 {
		t.Errorf("重复调用后 Vary = %v, want 仍为 2 项", got)
	}
}

func TestCORSHelpers(t *testing.T) {
	if !containsStar([]string{" ", " * "}) {
		t.Error("containsStar 未识别带空白的通配符")
	}
	if containsStar([]string{"https://a.example.com"}) {
		t.Error("containsStar 误判具体来源为通配符")
	}
	if got := orDefault(nil, []string{"GET"}); len(got) != 1 || got[0] != "GET" {
		t.Errorf("orDefault(nil) = %v, want [GET]", got)
	}
	if got := orDefault([]string{"  ", "GET", ""}, []string{"POST"}); len(got) != 1 || got[0] != "GET" {
		t.Errorf("orDefault 未过滤空白项: %v", got)
	}
	set := map[string]struct{}{"https://a.example.com": {}}
	if !isAllowedOrigin(set, "https://a.example.com") {
		t.Error("白名单命中判定失败")
	}
	if isAllowedOrigin(set, "https://A.example.com") {
		t.Error("来源匹配应大小写敏感")
	}
}

// containsToken 报告逗号分隔列表中是否存在指定项。
func containsToken(list, token string) bool {
	for _, item := range strings.Split(list, ",") {
		if strings.TrimSpace(item) == token {
			return true
		}
	}
	return false
}
