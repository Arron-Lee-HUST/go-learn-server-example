package controller

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strings"
	"testing"
	"time"

	"example.com/server/internal/model"
	"example.com/server/internal/service"
	"example.com/server/pkg/httpx"
	"example.com/server/pkg/logx"
)

// pageOptions 返回测试用的页面选项。
func pageOptions() PageOptions {
	return PageOptions{AppName: "测试应用", Env: "test", APIPrefix: "/api/v1", Driver: "memory", Runtime: "go-test"}
}

// newPageMux 注册页面控制器并返回处理器与控制器实例。
func newPageMux(t *testing.T, svc service.UserService, opts PageOptions) (http.Handler, *PageController) {
	t.Helper()
	c, err := NewPageController(svc, newTestView(t), logx.Nop(), opts, controllerTime())
	if err != nil {
		t.Fatalf("NewPageController() error = %v", err)
	}
	mux := http.NewServeMux()
	c.Register(mux)
	return mux, c
}

// doForm 以 application/x-www-form-urlencoded 提交表单。
func doForm(t *testing.T, handler http.Handler, target, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	req = req.WithContext(httpx.WithRequestID(req.Context(), "req-test"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

const formContentType = "application/x-www-form-urlencoded"

// assertHTML 校验响应是 HTML 且包含全部期望片段。
func assertHTML(t *testing.T, rec *httptest.ResponseRecorder, wants ...string) {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, "<!DOCTYPE html>") {
		t.Errorf("响应体不是完整 HTML 页面: %.60q", body)
	}
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("页面缺少 %q", want)
		}
	}
}

func TestPageHomeRendersArchitectureOverview(t *testing.T) {
	svc, repo := newTestService(t)
	seedUser(t, repo, "11111111-1111-4111-8111-000000000001", "Alice", "alice@example.com", model.UserStatusActive)
	handler, _ := newPageMux(t, svc, pageOptions())

	rec := do(t, handler, http.MethodGet, "/", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	assertHTML(t, rec,
		"测试应用", "go-test", "memory", "/api/v1",
		"internal/controller", "internal/view", "internal/model",
		"GET", "/api/v1/users", "req-test",
	)
	// curl 速查中的前缀占位符必须被替换。
	if strings.Contains(rec.Body.String(), "__PREFIX__") {
		t.Error("首页仍包含未替换的 __PREFIX__ 占位符")
	}
	if !strings.Contains(rec.Body.String(), "BASE/api/v1/users") {
		t.Error("curl 速查未使用配置的 API 前缀")
	}
}

func TestPageHomeFallsBackToDefaults(t *testing.T) {
	svc, _ := newTestService(t)
	handler, c := newPageMux(t, svc, PageOptions{})

	if c.opts.AppName == "" || c.opts.Env == "" || c.opts.Driver == "" {
		t.Errorf("空选项应被填充默认值: %+v", c.opts)
	}
	if c.opts.APIPrefix != defaultAPIPrefix {
		t.Errorf("APIPrefix = %q, want %q", c.opts.APIPrefix, defaultAPIPrefix)
	}
	if c.opts.Runtime != runtime.Version() {
		t.Errorf("Runtime = %q, want %q", c.opts.Runtime, runtime.Version())
	}

	rec := do(t, handler, http.MethodGet, "/", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 = %d, want 200", rec.Code)
	}
	assertHTML(t, rec, c.opts.AppName, runtime.Version())
}

func TestPageUsersListsRecords(t *testing.T) {
	svc, repo := newTestService(t)
	seedUser(t, repo, "22222222-2222-4222-8222-000000000001", "Alice", "alice@example.com", model.UserStatusActive)
	seedUser(t, repo, "22222222-2222-4222-8222-000000000002", "Bob", "bob@example.com", model.UserStatusDisabled)
	handler, _ := newPageMux(t, svc, pageOptions())

	rec := do(t, handler, http.MethodGet, "/users", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	assertHTML(t, rec, "Alice", "alice@example.com", "Bob", "badge-ok", "badge-bad", "禁用")
	if !strings.Contains(rec.Body.String(), "共 <strong>2</strong> 条记录") {
		t.Errorf("页面未展示记录总数: %s", rec.Body.String())
	}
}

func TestPageUsersAppliesFiltersAndSorting(t *testing.T) {
	svc, repo := newTestService(t)
	seedUser(t, repo, "33333333-3333-4333-8333-000000000001", "Alice", "alice@example.com", model.UserStatusActive)
	seedUser(t, repo, "33333333-3333-4333-8333-000000000002", "Bob", "bob@example.com", model.UserStatusInactive)
	handler, _ := newPageMux(t, svc, pageOptions())

	rec := do(t, handler, http.MethodGet, "/users?keyword=bob&sort_by=name&order=asc&page_size=10", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "bob@example.com") {
		t.Error("过滤结果应包含 Bob")
	}
	if strings.Contains(body, "alice@example.com") {
		t.Error("过滤结果不应包含 Alice")
	}
	// 过滤条件应回填到表单控件，便于继续调整。
	if !strings.Contains(body, "selected") {
		t.Error("排序/状态控件应回填当前选择")
	}

	rec = do(t, handler, http.MethodGet, "/users?status=inactive", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("状态过滤状态码 = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "alice@example.com") {
		t.Error("状态过滤未生效")
	}
}

func TestPageUsersShowsNoticeAfterCreate(t *testing.T) {
	svc, _ := newTestService(t)
	handler, _ := newPageMux(t, svc, pageOptions())

	rec := do(t, handler, http.MethodGet, "/users?created=1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 = %d, want 200", rec.Code)
	}
	assertHTML(t, rec, "用户创建成功")

	rec = do(t, handler, http.MethodGet, "/users", "")
	if strings.Contains(rec.Body.String(), "用户创建成功") {
		t.Error("未带 created 参数时不应展示提示")
	}
}

func TestPageUsersRejectsInvalidQuery(t *testing.T) {
	svc, _ := newTestService(t)
	handler, _ := newPageMux(t, svc, pageOptions())

	for _, query := range []string{"?status=ghost", "?sort_by=password", "?page=-1"} {
		rec := do(t, handler, http.MethodGet, "/users"+query, "")
		if rec.Code != http.StatusBadRequest {
			t.Errorf("GET /users%s 状态码 = %d, want 400", query, rec.Code)
			continue
		}
		assertHTML(t, rec, "查询参数不合法", "400")
	}
}

func TestPageUserFormCreatesAndRedirects(t *testing.T) {
	svc, _ := newTestService(t)
	handler, _ := newPageMux(t, svc, pageOptions())

	form := url.Values{}
	form.Set("name", "  张三  ")
	form.Set("email", " ZhangSan@Example.com ")
	form.Set("status", "ACTIVE")

	rec := doForm(t, handler, "/users", formContentType, form.Encode())
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("状态码 = %d, want 303 (body=%s)", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Location"); got != "/users?created=1" {
		t.Errorf("Location = %q, want /users?created=1", got)
	}

	users, err := svc.List(t.Context(), service.ListUsersQuery{Size: 10})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if users.Total != 1 || users.Items[0].Email != "zhangsan@example.com" {
		t.Errorf("表单创建结果 = %+v", users.Items)
	}
}

func TestPageUserFormValidationFailure(t *testing.T) {
	svc, _ := newTestService(t)
	handler, _ := newPageMux(t, svc, pageOptions())

	form := url.Values{}
	form.Set("name", "")
	form.Set("email", "not-an-email")

	rec := doForm(t, handler, "/users", formContentType, form.Encode())
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("状态码 = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}
	assertHTML(t, rec, "表单字段校验未通过", "email")
}

func TestPageUserFormDuplicateEmail(t *testing.T) {
	svc, repo := newTestService(t)
	seedUser(t, repo, "44444444-4444-4444-8444-000000000001", "Alice", "alice@example.com", model.UserStatusActive)
	handler, _ := newPageMux(t, svc, pageOptions())

	form := url.Values{}
	form.Set("name", "Alice 二号")
	form.Set("email", "ALICE@example.com")

	rec := doForm(t, handler, "/users", formContentType, form.Encode())
	if rec.Code != http.StatusConflict {
		t.Fatalf("状态码 = %d, want 409 (body=%s)", rec.Code, rec.Body.String())
	}
	assertHTML(t, rec, "创建用户失败，邮箱可能已被占用", "409")
}

func TestPageUserFormRejectsMalformedBody(t *testing.T) {
	svc, _ := newTestService(t)
	handler, _ := newPageMux(t, svc, pageOptions())

	rec := doForm(t, handler, "/users", formContentType, "%zz=1")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("状态码 = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}
	assertHTML(t, rec, "表单解析失败")
}

func TestPageUserFormRejectsOversizedBody(t *testing.T) {
	svc, _ := newTestService(t)
	handler, _ := newPageMux(t, svc, pageOptions())

	form := url.Values{}
	form.Set("name", strings.Repeat("a", int(maxFormBytes)))
	form.Set("email", "big@example.com")

	rec := doForm(t, handler, "/users", formContentType, form.Encode())
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("状态码 = %d, want 413 (body=%s)", rec.Code, rec.Body.String())
	}
	assertHTML(t, rec, "表单解析失败")
}

func TestPageUserFormWithWrongContentTypeFailsValidation(t *testing.T) {
	// Content-Type 不是 urlencoded 时 ParseForm 不报错但 PostForm 为空，应落到字段校验。
	svc, _ := newTestService(t)
	handler, _ := newPageMux(t, svc, pageOptions())

	rec := doForm(t, handler, "/users", "text/plain", "name=Alice&email=alice@example.com")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("状态码 = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}
	assertHTML(t, rec, "表单字段校验未通过")
}

func TestPageFaviconReturnsNoContent(t *testing.T) {
	svc, _ := newTestService(t)
	handler, _ := newPageMux(t, svc, pageOptions())
	rec := do(t, handler, http.MethodGet, "/favicon.ico", "")
	if rec.Code != http.StatusNoContent {
		t.Errorf("状态码 = %d, want 204", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("204 不应携带响应体, got %q", rec.Body.String())
	}
}

func TestNotFoundChoosesRepresentationByPath(t *testing.T) {
	svc, _ := newTestService(t)
	_, c := newPageMux(t, svc, pageOptions())

	t.Run("API 路径返回 JSON", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/unknown", nil)
		req = req.WithContext(httpx.WithRequestID(req.Context(), "req-404-api"))
		rec := httptest.NewRecorder()
		c.NotFound(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("状态码 = %d, want 404", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != httpx.ContentTypeJSON {
			t.Errorf("Content-Type = %q, want JSON", ct)
		}
		if !strings.Contains(rec.Body.String(), "req-404-api") {
			t.Errorf("响应体应回显 request_id: %s", rec.Body.String())
		}
	})

	t.Run("页面路径返回 HTML", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/unknown-page", nil)
		req = req.WithContext(httpx.WithRequestID(req.Context(), "req-404-html"))
		rec := httptest.NewRecorder()
		c.NotFound(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("状态码 = %d, want 404", rec.Code)
		}
		assertHTML(t, rec, "页面不存在", "/unknown-page", "req-404-html")
	})

	t.Run("前缀本身也算 API 路径", func(t *testing.T) {
		if !c.isAPIPath("/api/v1") || !c.isAPIPath("/api/v1/users") {
			t.Error("isAPIPath 未识别 API 前缀")
		}
		if c.isAPIPath("/users") || c.isAPIPath("/api/v10/users") {
			t.Error("isAPIPath 误判了非 API 路径")
		}
	})
}

func TestPageServiceFailureRenders500(t *testing.T) {
	handler, _ := newPageMux(t, failingUserService{}, pageOptions())

	rec := do(t, handler, http.MethodGet, "/", "")
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("首页状态码 = %d, want 500", rec.Code)
	}
	assertHTML(t, rec, "无法读取用户统计信息")

	rec = do(t, handler, http.MethodGet, "/users", "")
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("列表页状态码 = %d, want 500", rec.Code)
	}
	assertHTML(t, rec, "无法加载用户列表")
	if strings.Contains(rec.Body.String(), "boom") {
		t.Errorf("页面泄露了内部错误细节: %s", rec.Body.String())
	}
}

func TestNewPageControllerRequiresDependencies(t *testing.T) {
	svc, _ := newTestService(t)
	v := newTestView(t)
	if _, err := NewPageController(nil, v, logx.Nop(), PageOptions{}, controllerTime()); err == nil {
		t.Error("缺少 service 时应返回错误")
	}
	if _, err := NewPageController(svc, nil, logx.Nop(), PageOptions{}, controllerTime()); err == nil {
		t.Error("缺少 view 时应返回错误")
	}
	c, err := NewPageController(svc, v, nil, PageOptions{}, time.Time{})
	if err != nil {
		t.Fatalf("NewPageController() error = %v", err)
	}
	if c.log == nil {
		t.Error("nil 日志器应回退到 slog.Default()")
	}
	if c.startedAt.IsZero() {
		t.Error("零值 startedAt 应回退到当前时间")
	}
}

func TestNoticeFromQuery(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/users?created=1", nil)
	if got := noticeFromQuery(req); got == "" {
		t.Error("created=1 应产生提示文案")
	}
	req = httptest.NewRequest(http.MethodGet, "/users?created=0", nil)
	if got := noticeFromQuery(req); got != "" {
		t.Errorf("created=0 不应产生提示, got %q", got)
	}
}
