package router

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/server/internal/config"
	"example.com/server/internal/controller"
	"example.com/server/internal/dto"
	"example.com/server/internal/model"
	"example.com/server/internal/repository"
	"example.com/server/internal/service"
	"example.com/server/internal/view"
	"example.com/server/pkg/httpx"
	"example.com/server/pkg/logx"
)

// routerTime 提供确定性时间基准。
func routerTime() time.Time {
	return time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
}

// panickingUserService 在 List 时 panic，用于验证 Recovery 中间件确实接入了链路。
type panickingUserService struct {
	service.UserService
}

func (panickingUserService) List(context.Context, service.ListUsersQuery) (model.Page[model.User], error) {
	panic("router boom")
}

// newTestRouter 装配一个可用于 httptest 的完整处理器。
func newTestRouter(t *testing.T, mutate func(*config.Config), log *slog.Logger) (http.Handler, *repository.MemoryUserRepository) {
	t.Helper()
	cfg := config.Default()
	cfg.App.Env = config.EnvTest
	cfg.Seed.DemoData = false
	if mutate != nil {
		mutate(cfg)
	}
	if log == nil {
		log = logx.Nop()
	}

	repo := repository.NewMemoryUserRepository()
	users, err := service.NewUserService(repo,
		service.WithLogger(log),
		service.WithClock(func() time.Time { return routerTime() }),
		service.WithPaging(cfg.API.DefaultPageSize, cfg.API.MaxPageSize),
	)
	if err != nil {
		t.Fatalf("service.NewUserService() error = %v", err)
	}
	renderer, err := view.New(log, view.WithClock(func() time.Time { return routerTime() }))
	if err != nil {
		t.Fatalf("view.New() error = %v", err)
	}

	handler, err := New(Deps{
		Config:    cfg,
		Log:       log,
		View:      renderer,
		Users:     users,
		StartedAt: routerTime(),
	})
	if err != nil {
		t.Fatalf("router.New() error = %v", err)
	}
	return handler, repo
}

// call 执行一次请求。
func call(handler http.Handler, method, target string, body string, headers map[string]string) *httptest.ResponseRecorder {
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, reader)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestNewRequiresDependencies(t *testing.T) {
	cfg := config.Default()
	renderer, err := view.New(logx.Nop())
	if err != nil {
		t.Fatalf("view.New() error = %v", err)
	}
	users, err := service.NewUserService(repository.NewMemoryUserRepository(), service.WithLogger(logx.Nop()))
	if err != nil {
		t.Fatalf("service.NewUserService() error = %v", err)
	}

	tests := []struct {
		name string
		deps Deps
	}{
		{"缺少配置", Deps{View: renderer, Users: users}},
		{"缺少视图", Deps{Config: cfg, Users: users}},
		{"缺少用户服务", Deps{Config: cfg, View: renderer}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler, err := New(tt.deps)
			if err == nil || handler != nil {
				t.Errorf("New() = (%v, %v), want (nil, error)", handler, err)
			}
		})
	}
}

func TestNewToleratesNilLogger(t *testing.T) {
	cfg := config.Default()
	repo := repository.NewMemoryUserRepository()
	users, err := service.NewUserService(repo, service.WithLogger(logx.Nop()))
	if err != nil {
		t.Fatalf("service.NewUserService() error = %v", err)
	}
	renderer, err := view.New(logx.Nop())
	if err != nil {
		t.Fatalf("view.New() error = %v", err)
	}
	handler, err := New(Deps{Config: cfg, View: renderer, Users: users})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if rec := call(handler, http.MethodGet, "/healthz", "", nil); rec.Code != http.StatusOK {
		t.Errorf("状态码 = %d, want 200", rec.Code)
	}
}

func TestAllRoutesAreReachable(t *testing.T) {
	handler, repo := newTestRouter(t, nil, nil)
	user := model.NewUser("11111111-1111-4111-8111-000000000001", "Alice", "alice@example.com", model.UserStatusActive, routerTime())
	if err := repo.Create(context.Background(), user); err != nil {
		t.Fatalf("写入种子用户失败: %v", err)
	}

	form := url.Values{}
	form.Set("name", "Bob")
	form.Set("email", "bob@example.com")

	tests := []struct {
		name        string
		method      string
		target      string
		body        string
		headers     map[string]string
		wantStatus  int
		wantContent string
	}{
		{"HTML 首页", http.MethodGet, "/", "", nil, http.StatusOK, "text/html"},
		{"HTML 用户列表", http.MethodGet, "/users", "", nil, http.StatusOK, "text/html"},
		{"HTML 表单创建", http.MethodPost, "/users", form.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, http.StatusSeeOther, ""},
		{"favicon", http.MethodGet, "/favicon.ico", "", nil, http.StatusNoContent, ""},
		{"存活探针", http.MethodGet, "/healthz", "", nil, http.StatusOK, "application/json"},
		{"就绪探针", http.MethodGet, "/readyz", "", nil, http.StatusOK, "application/json"},
		{"版本探针", http.MethodGet, "/versionz", "", nil, http.StatusOK, "application/json"},
		{"用户列表接口", http.MethodGet, "/api/v1/users", "", nil, http.StatusOK, "application/json"},
		{"用户详情接口", http.MethodGet, "/api/v1/users/" + user.ID, "", nil, http.StatusOK, "application/json"},
		{"创建用户接口", http.MethodPost, "/api/v1/users", `{"name":"Carol","email":"carol@example.com"}`, map[string]string{"Content-Type": "application/json"}, http.StatusCreated, "application/json"},
		{"部分更新接口", http.MethodPatch, "/api/v1/users/" + user.ID, `{"name":"Alice2"}`, map[string]string{"Content-Type": "application/json"}, http.StatusOK, "application/json"},
		{"状态变更接口", http.MethodPatch, "/api/v1/users/" + user.ID + "/status", `{"status":"inactive"}`, map[string]string{"Content-Type": "application/json"}, http.StatusOK, "application/json"},
		{"删除接口", http.MethodDelete, "/api/v1/users/" + user.ID, "", nil, http.StatusNoContent, ""},
		{"未知页面路径返回 HTML 404", http.MethodGet, "/no-such-page", "", nil, http.StatusNotFound, "text/html"},
		{"未知接口路径返回 JSON 404", http.MethodGet, "/api/v1/no-such-route", "", nil, http.StatusNotFound, "application/json"},
		{"方法不匹配返回 405", http.MethodPost, "/healthz", "", nil, http.StatusMethodNotAllowed, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := call(handler, tt.method, tt.target, tt.body, tt.headers)
			if rec.Code != tt.wantStatus {
				t.Errorf("%s %s 状态码 = %d, want %d (body=%.200s)", tt.method, tt.target, rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantContent != "" {
				if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, tt.wantContent) {
					t.Errorf("Content-Type = %q, want 前缀 %q", ct, tt.wantContent)
				}
			}
		})
	}
}

func TestFormRedirectIsFollowableToListPage(t *testing.T) {
	handler, _ := newTestRouter(t, nil, nil)
	form := url.Values{}
	form.Set("name", "Bob")
	form.Set("email", "bob@example.com")

	rec := call(handler, http.MethodPost, "/users", form.Encode(),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("状态码 = %d, want 303", rec.Code)
	}
	location := rec.Header().Get("Location")
	if location != "/users?created=1" {
		t.Fatalf("Location = %q, want /users?created=1", location)
	}

	rec = call(handler, http.MethodGet, location, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("跳转后状态码 = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "用户创建成功") {
		t.Error("跳转后的列表页应展示创建成功提示")
	}
	if !strings.Contains(rec.Body.String(), "bob@example.com") {
		t.Error("跳转后的列表页应展示新用户")
	}
}

func TestMiddlewareChainIsApplied(t *testing.T) {
	handler, _ := newTestRouter(t, func(cfg *config.Config) {
		cfg.CORS.AllowedOrigins = []string{"https://app.example.com"}
		cfg.CORS.AllowCredentials = true
	}, nil)

	rec := call(handler, http.MethodGet, "/api/v1/users", "", map[string]string{"Origin": "https://app.example.com"})
	h := rec.Header()

	if got := h.Get("X-Request-ID"); got == "" {
		t.Error("响应缺少 X-Request-ID")
	}
	if got := h.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := h.Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("X-Frame-Options = %q, want DENY", got)
	}
	if got := h.Get("Content-Security-Policy"); got == "" {
		t.Error("响应缺少 Content-Security-Policy")
	}
	if got := h.Get("Access-Control-Allow-Origin"); got != "https://app.example.com" {
		t.Errorf("ACAO = %q, want 回显来源", got)
	}
	if got := h.Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("Allow-Credentials = %q, want true", got)
	}
}

func TestRequestIDIsReusedAndEchoed(t *testing.T) {
	handler, _ := newTestRouter(t, nil, nil)
	rec := call(handler, http.MethodGet, "/api/v1/users", "", map[string]string{"X-Request-ID": "trace-42"})
	if got := rec.Header().Get("X-Request-ID"); got != "trace-42" {
		t.Errorf("X-Request-ID = %q, want trace-42", got)
	}
	if !strings.Contains(rec.Body.String(), "trace-42") {
		t.Errorf("响应包体应回显 request_id: %s", rec.Body.String())
	}
}

func TestAccessLogSkipsProbePaths(t *testing.T) {
	buf := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	handler, _ := newTestRouter(t, nil, log)

	for _, path := range []string{"/healthz", "/readyz", "/favicon.ico"} {
		call(handler, http.MethodGet, path, "", nil)
	}
	if buf.Len() != 0 {
		t.Errorf("探针路径不应产生访问日志, 实际: %s", buf.String())
	}

	call(handler, http.MethodGet, "/api/v1/users", "", nil)
	out := buf.String()
	if !strings.Contains(out, "http request") || !strings.Contains(out, "path=/api/v1/users") {
		t.Errorf("业务路径应产生访问日志, 实际: %s", out)
	}
	if !strings.Contains(out, "status=200") {
		t.Errorf("访问日志应包含状态码, 实际: %s", out)
	}
}

func TestPanicIsRecoveredIntoUnifiedEnvelope(t *testing.T) {
	cfg := config.Default()
	renderer, err := view.New(logx.Nop())
	if err != nil {
		t.Fatalf("view.New() error = %v", err)
	}
	repo := repository.NewMemoryUserRepository()
	base, err := service.NewUserService(repo, service.WithLogger(logx.Nop()))
	if err != nil {
		t.Fatalf("service.NewUserService() error = %v", err)
	}
	handler, err := New(Deps{Config: cfg, Log: logx.Nop(), View: renderer, Users: panickingUserService{base}})
	if err != nil {
		t.Fatalf("router.New() error = %v", err)
	}

	rec := call(handler, http.MethodGet, "/api/v1/users", "", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("状态码 = %d, want 500 (body=%s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "internal server error") {
		t.Errorf("响应体 = %s, want 统一错误包体", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "router boom") {
		t.Errorf("响应体泄露了 panic 细节: %s", rec.Body.String())
	}
}

func TestConfiguredAPIPrefixIsHonored(t *testing.T) {
	handler, _ := newTestRouter(t, func(cfg *config.Config) {
		cfg.API.Prefix = "/api/v2"
	}, nil)

	if rec := call(handler, http.MethodGet, "/api/v2/users", "", nil); rec.Code != http.StatusOK {
		t.Errorf("/api/v2/users 状态码 = %d, want 200", rec.Code)
	}
	if rec := call(handler, http.MethodGet, "/api/v1/users", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("/api/v1/users 状态码 = %d, want 404", rec.Code)
	}
	if rec := call(handler, http.MethodGet, "/", "", nil); !strings.Contains(rec.Body.String(), "/api/v2/users") {
		t.Error("首页接口清单应使用配置的前缀")
	}
}

func TestReadinessChecksAreWired(t *testing.T) {
	cfg := config.Default()
	renderer, err := view.New(logx.Nop())
	if err != nil {
		t.Fatalf("view.New() error = %v", err)
	}
	repo := repository.NewMemoryUserRepository()
	users, err := service.NewUserService(repo, service.WithLogger(logx.Nop()))
	if err != nil {
		t.Fatalf("service.NewUserService() error = %v", err)
	}
	handler, err := New(Deps{
		Config: cfg,
		Log:    logx.Nop(),
		View:   renderer,
		Users:  users,
		Readiness: []controller.NamedCheck{
			{Name: "repository", Fn: func(context.Context) error { return nil }},
			{Name: "cache", Fn: func(context.Context) error { return errCacheDown }},
		},
	})
	if err != nil {
		t.Fatalf("router.New() error = %v", err)
	}

	rec := call(handler, http.MethodGet, "/readyz", "", nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("状态码 = %d, want 503 (body=%s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "cache") {
		t.Errorf("就绪探针应报告失败的检查项: %s", rec.Body.String())
	}
}

// errCacheDown 模拟依赖不可用，用于验证就绪探针会如实上报失败项。
var errCacheDown = errors.New("cache unreachable")

func TestUnifiedEnvelopeShapeOnAPIRoutes(t *testing.T) {
	handler, _ := newTestRouter(t, nil, nil)
	rec := call(handler, http.MethodGet, "/api/v1/users", "", nil)

	var envelope dto.Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("响应体不是统一包体: %v (body=%s)", err, rec.Body.String())
	}
	if envelope.Code != httpx.CodeOK || envelope.Message != "ok" {
		t.Errorf("包体 = (code=%d, message=%q), want (0, ok)", envelope.Code, envelope.Message)
	}
	if envelope.Timestamp == 0 {
		t.Error("包体应携带 timestamp")
	}
	if envelope.RequestID == "" {
		t.Error("包体应携带 request_id")
	}
}

func TestNotFoundFallbackDistinguishes404From405(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /users", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("list"))
	})

	notFoundCalls := 0
	handler := withNotFoundFallback(mux, func(w http.ResponseWriter, _ *http.Request) {
		notFoundCalls++
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("custom-404"))
	})

	t.Run("命中路由时透传", func(t *testing.T) {
		rec := call(handler, http.MethodGet, "/users", "", nil)
		if rec.Code != http.StatusOK || rec.Body.String() != "list" {
			t.Errorf("响应 = (%d, %q), want (200, list)", rec.Code, rec.Body.String())
		}
		if notFoundCalls != 0 {
			t.Errorf("兜底处理器被调用 %d 次, want 0", notFoundCalls)
		}
	})

	t.Run("未注册路径使用自定义 404", func(t *testing.T) {
		rec := call(handler, http.MethodGet, "/no-such-route", "", nil)
		if rec.Code != http.StatusNotFound || rec.Body.String() != "custom-404" {
			t.Errorf("响应 = (%d, %q), want (404, custom-404)", rec.Code, rec.Body.String())
		}
		if notFoundCalls != 1 {
			t.Errorf("兜底处理器被调用 %d 次, want 1", notFoundCalls)
		}
	})

	t.Run("方法不匹配保留 405 与 Allow 头", func(t *testing.T) {
		rec := call(handler, http.MethodPost, "/users", "", nil)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("状态码 = %d, want 405", rec.Code)
		}
		if allow := rec.Header().Get("Allow"); !strings.Contains(allow, http.MethodGet) {
			t.Errorf("Allow = %q, want 含 GET", allow)
		}
		if notFoundCalls != 1 {
			t.Errorf("方法不匹配不应触发 404 兜底, 调用次数 = %d", notFoundCalls)
		}
	})

	t.Run("未注入兜底时直接返回 mux", func(t *testing.T) {
		passThrough := withNotFoundFallback(mux, nil)
		rec := call(passThrough, http.MethodGet, "/no-such-route", "", nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("状态码 = %d, want 404", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "404 page not found") {
			t.Errorf("应回退到 net/http 默认响应, got %q", rec.Body.String())
		}
	})
}

func TestProbeStatusHandlesNilHandler(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if got := probeStatus(nil, req); got != 0 {
		t.Errorf("probeStatus(nil) = %d, want 0", got)
	}
	if got := probeStatus(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte("discarded"))
	}), req); got != http.StatusTeapot {
		t.Errorf("probeStatus = %d, want 418", got)
	}
}
