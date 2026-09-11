package view

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"example.com/server/internal/dto"
	"example.com/server/internal/middleware"
	"example.com/server/internal/model"
	"example.com/server/pkg/httpx"
	"example.com/server/pkg/logx"
	"example.com/server/pkg/valid"
)

// 编译期断言：View.Failure 必须能直接作为中间件的错误处理器。
var _ middleware.ErrorHandler = (*View)(nil).Failure

// dquote 是双引号字符，用于构造包含引号的期望字符串。
const dquote = '"'

// viewTime 提供确定性时间基准。
func viewTime() time.Time {
	return time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
}

// newTestView 构造使用内嵌模板的 View。
func newTestView(t *testing.T) *View {
	t.Helper()
	v, err := New(logx.Nop(), WithClock(func() time.Time { return viewTime() }))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return v
}

// requestWithID 构造带请求 ID 的请求。
func requestWithID(method, target, id string) *http.Request {
	r := httptest.NewRequest(method, target, nil)
	return r.WithContext(httpx.WithRequestID(r.Context(), id))
}

// decodeEnvelope 解析统一响应包体。
func decodeEnvelope(t *testing.T, rec *httptest.ResponseRecorder) dto.Envelope {
	t.Helper()
	var env dto.Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("响应体不是合法 JSON: %v (body=%s)", err, rec.Body.String())
	}
	return env
}

func TestNewFromFSRejectsInvalidInput(t *testing.T) {
	if _, err := NewFromFS(nil, logx.Nop()); err == nil {
		t.Error("NewFromFS(nil) 应返回错误")
	}

	// 缺少 layout 时应报错，而不是在运行期渲染失败。
	broken := fstest.MapFS{
		"templates/layout.html": &fstest.MapFile{Data: []byte("no layout define")},
		"templates/home.html":   &fstest.MapFile{Data: []byte("no content")},
	}
	if _, err := NewFromFS(broken, logx.Nop()); err == nil {
		t.Error("缺少 layout 定义时应返回错误")
	}

	// 语法错误的模板应在构造期暴露，而不是等到首次请求。
	const quote = 34 // 双引号，避免与 Go 字符串定界符冲突
	define := func(name, body string) string {
		return "{{define " + string(rune(quote)) + name + string(rune(quote)) + "}}" + body + "{{end}}"
	}
	syntax := fstest.MapFS{
		"templates/layout.html": &fstest.MapFile{Data: []byte(define("layout", "ok"))},
		"templates/home.html":   &fstest.MapFile{Data: []byte(define("content", "{{if}}"))},
	}
	if _, err := NewFromFS(syntax, logx.Nop()); err == nil {
		t.Error("模板语法错误应在构造期返回错误")
	}
}

func TestNewAcceptsNilLoggerAndNilOption(t *testing.T) {
	v, err := New(nil, nil, WithClock(nil))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if v.log == nil {
		t.Error("nil 日志器应回退到 slog.Default()")
	}
	if v.now == nil {
		t.Error("nil 时钟应保留默认时间源")
	}
}

func TestViewSuccess(t *testing.T) {
	v := newTestView(t)
	rec := httptest.NewRecorder()
	payload := map[string]string{"hello": "world"}

	v.Success(rec, requestWithID(http.MethodGet, "/x", "req-view-1"), payload)

	if rec.Code != http.StatusOK {
		t.Errorf("状态码 = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != httpx.ContentTypeJSON {
		t.Errorf("Content-Type = %q, want %q", ct, httpx.ContentTypeJSON)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}

	env := decodeEnvelope(t, rec)
	if env.Code != httpx.CodeOK {
		t.Errorf("code = %d, want %d", env.Code, httpx.CodeOK)
	}
	if env.Message != "ok" {
		t.Errorf("message = %q, want ok", env.Message)
	}
	if env.RequestID != "req-view-1" {
		t.Errorf("request_id = %q, want req-view-1", env.RequestID)
	}
	if env.Timestamp != viewTime().UnixMilli() {
		t.Errorf("timestamp = %d, want %d", env.Timestamp, viewTime().UnixMilli())
	}
	if env.Errors != nil {
		t.Errorf("成功响应不应携带 errors: %v", env.Errors)
	}
	if !strings.Contains(rec.Body.String(), "world") {
		t.Errorf("响应体未包含 data: %s", rec.Body.String())
	}
}

func TestViewCreated(t *testing.T) {
	v := newTestView(t)
	rec := httptest.NewRecorder()
	v.Created(rec, requestWithID(http.MethodPost, "/users", "req-view-2"), dto.UserResponse{ID: "u-1", Name: "张三"})

	if rec.Code != http.StatusCreated {
		t.Errorf("状态码 = %d, want 201", rec.Code)
	}
	env := decodeEnvelope(t, rec)
	if env.Message != "created" || env.Code != httpx.CodeOK {
		t.Errorf("包体 = (code=%d, message=%q), want (0, created)", env.Code, env.Message)
	}
}

func TestViewNoContent(t *testing.T) {
	v := newTestView(t)
	rec := httptest.NewRecorder()
	v.NoContent(rec)
	if rec.Code != http.StatusNoContent {
		t.Errorf("状态码 = %d, want 204", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("204 不应携带响应体, got %q", rec.Body.String())
	}
}

func TestViewFailure(t *testing.T) {
	tests := []struct {
		name        string
		err         *httpx.Error
		wantStatus  int
		wantCode    int
		wantMessage string
	}{
		{"nil 错误回退到 500", nil, http.StatusInternalServerError, httpx.CodeInternal, "internal server error"},
		{"状态码为零回退到 500", &httpx.Error{Message: "boom"}, http.StatusInternalServerError, httpx.CodeInternal, "boom"},
		{"业务码为零回退到 50000", &httpx.Error{Status: http.StatusTeapot, Message: "teapot"}, http.StatusTeapot, httpx.CodeInternal, "teapot"},
		{"消息为空时使用状态文本", &httpx.Error{Status: http.StatusNotFound, Code: httpx.CodeNotFound}, http.StatusNotFound, httpx.CodeNotFound, "not found"},
		{"404", httpx.NotFound("user not found"), http.StatusNotFound, httpx.CodeNotFound, "user not found"},
		{"409", httpx.Conflict("email exists"), http.StatusConflict, httpx.CodeConflict, "email exists"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := newTestView(t)
			rec := httptest.NewRecorder()
			v.Failure(rec, requestWithID(http.MethodGet, "/x", "req-err"), tt.err)

			if rec.Code != tt.wantStatus {
				t.Errorf("状态码 = %d, want %d", rec.Code, tt.wantStatus)
			}
			env := decodeEnvelope(t, rec)
			if env.Code != tt.wantCode {
				t.Errorf("code = %d, want %d", env.Code, tt.wantCode)
			}
			if env.Message != tt.wantMessage {
				t.Errorf("message = %q, want %q", env.Message, tt.wantMessage)
			}
			if env.RequestID != "req-err" {
				t.Errorf("request_id = %q, want req-err", env.RequestID)
			}
			if env.Data != nil {
				t.Errorf("错误响应不应携带 data: %v", env.Data)
			}
		})
	}
}

func TestViewFailureCarriesFieldErrors(t *testing.T) {
	v := newTestView(t)
	fields := valid.Errors{
		{Field: "name", Message: "不能为空"},
		{Field: "email", Message: "格式不正确"},
	}
	err := httpx.Wrap(fields, http.StatusBadRequest, httpx.CodeBadRequest, "validation failed")

	rec := httptest.NewRecorder()
	v.Failure(rec, requestWithID(http.MethodPost, "/users", "req-fields"), err)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("状态码 = %d, want 400", rec.Code)
	}
	env := decodeEnvelope(t, rec)
	if len(env.Errors) != 2 {
		t.Fatalf("errors 长度 = %d, want 2 (body=%s)", len(env.Errors), rec.Body.String())
	}
	if env.Errors[0].Field != "name" || env.Errors[1].Field != "email" {
		t.Errorf("errors = %+v, want 按顺序包含 name 与 email", env.Errors)
	}
	if !strings.Contains(rec.Body.String(), "不能为空") {
		t.Errorf("响应体未包含字段错误消息: %s", rec.Body.String())
	}
	// 内部原因不应出现在响应体中。
	if env.Message != "validation failed" {
		t.Errorf("message = %q, want %q", env.Message, "validation failed")
	}
}

func TestViewFailureWithNilRequest(t *testing.T) {
	v := newTestView(t)
	rec := httptest.NewRecorder()
	v.Failure(rec, nil, httpx.NotFound("gone"))
	env := decodeEnvelope(t, rec)
	if env.RequestID != "" {
		t.Errorf("nil 请求不应产生 request_id, got %q", env.RequestID)
	}
	if rec.Code != http.StatusNotFound {
		t.Errorf("状态码 = %d, want 404", rec.Code)
	}
}

func TestViewJSONWritesRawBody(t *testing.T) {
	v := newTestView(t)
	rec := httptest.NewRecorder()
	v.JSON(rec, http.StatusOK, dto.HealthResponse{Status: dto.StatusOK, Version: "1.2.3"})

	if rec.Code != http.StatusOK {
		t.Errorf("状态码 = %d, want 200", rec.Code)
	}
	var body dto.HealthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应体不是合法 JSON: %v", err)
	}
	if body.Status != dto.StatusOK || body.Version != "1.2.3" {
		t.Errorf("响应体 = %+v", body)
	}
	if rec.Header().Get("Content-Type") != httpx.ContentTypeJSON {
		t.Errorf("Content-Type = %q", rec.Header().Get("Content-Type"))
	}
}

func TestViewJSONLogsMarshalFailure(t *testing.T) {
	// channel 无法被 json.Marshal 序列化，应记录日志而不是 panic。
	v := newTestView(t)
	rec := httptest.NewRecorder()
	v.JSON(rec, http.StatusOK, make(chan int))
	if rec.Code != http.StatusOK {
		t.Errorf("状态码 = %d, want 200", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("序列化失败时不应写出响应体, got %q", rec.Body.String())
	}
}

func TestViewHTMLRendersPages(t *testing.T) {
	v := newTestView(t)
	tests := []struct {
		name     string
		template string
		data     any
		contains []string
	}{
		{
			name:     "首页",
			template: TemplateHome,
			data: dto.HomePageData{
				PageData:   dto.PageData{Title: "概览", AppName: "Go MVC 演示", Env: "test", APIPrefix: "/api/v1", Version: "v0.0.0", Year: 2026, Now: viewTime()},
				Statistics: model.UserStatistics{Total: 3, ByStatus: map[string]int{"active": 2, "inactive": 1}},
				GoVersion:  "go1.24",
				Driver:     "memory",
				Layers:     []dto.LayerDoc{{Name: "Model", Package: "internal/model", Duty: "领域模型"}},
				Endpoints:  []dto.EndpointDoc{{Method: http.MethodGet, Path: "/api/v1/users", Summary: "用户列表"}},
				CurlHints:  []string{"curl http://127.0.0.1:8080/api/v1/users"},
			},
			contains: []string{"概览", "Go MVC 演示", "go1.24", "internal/model", "/api/v1/users", "method-get"},
		},
		{
			name:     "用户列表页",
			template: TemplateUsers,
			data: dto.UsersPageData{
				PageData:   dto.PageData{Title: "用户", AppName: "Go MVC 演示", Env: "test", APIPrefix: "/api/v1", Version: "v0.0.0", Year: 2026, Now: viewTime()},
				Users:      []dto.UserResponse{{ID: "u-1", Name: "张三", Email: "zhangsan@example.com", Status: "active", CreatedAt: viewTime(), UpdatedAt: viewTime()}},
				Statistics: model.UserStatistics{Total: 1, ByStatus: map[string]int{"active": 1}},
				Statuses:   model.UserStatusNames(),
				SortFields: model.SortableUserFields,
				Total:      1, Page: 1, Size: 20, Pages: 1,
				Notice: "用户创建成功",
			},
			contains: []string{"张三", "zhangsan@example.com", "badge-ok", "启用", "用户创建成功"},
		},
		{
			name:     "错误页",
			template: TemplateError,
			data:     dto.ErrorPageData{PageData: dto.PageData{Title: "出错了", AppName: "Go MVC 演示", RequestID: "req-404"}, Status: http.StatusNotFound, Code: httpx.CodeNotFound, Message: "页面不存在", Hint: "请检查地址"},
			contains: []string{"404", "页面不存在", "请检查地址", "req-404"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			v.HTML(rec, requestWithID(http.MethodGet, "/", "req-html"), http.StatusOK, tt.template, tt.data)

			if rec.Code != http.StatusOK {
				t.Errorf("状态码 = %d, want 200", rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); ct != contentTypeHTML {
				t.Errorf("Content-Type = %q, want %q", ct, contentTypeHTML)
			}
			body := rec.Body.String()
			if !strings.HasPrefix(body, "<!DOCTYPE html>") {
				t.Errorf("响应体应以 layout 开头, got %.40q", body)
			}
			for _, want := range tt.contains {
				if !strings.Contains(body, want) {
					t.Errorf("页面缺少 %q", want)
				}
			}
		})
	}
}

func TestViewHTMLEscapesUserData(t *testing.T) {
	v := newTestView(t)
	data := dto.UsersPageData{
		PageData: dto.PageData{Title: "用户", AppName: "App", APIPrefix: "/api/v1", Now: viewTime()},
		Users: []dto.UserResponse{{
			ID: "u-1", Name: "<script>alert(1)</script>", Email: "xss@example.com",
			Status: "active", CreatedAt: viewTime(), UpdatedAt: viewTime(),
		}},
		Statuses: model.UserStatusNames(),
		Total:    1, Page: 1, Size: 20, Pages: 1,
	}
	rec := httptest.NewRecorder()
	v.HTML(rec, requestWithID(http.MethodGet, "/users", "req-xss"), http.StatusOK, TemplateUsers, data)

	body := rec.Body.String()
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Errorf("用户数据未被转义，存在 XSS 风险: %s", body)
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Errorf("期望看到转义后的内容, 实际: %s", body)
	}
}

func TestViewHTMLUnknownTemplateFallsBackToPlainError(t *testing.T) {
	v := newTestView(t)
	rec := httptest.NewRecorder()
	v.HTML(rec, requestWithID(http.MethodGet, "/", "req-bad-tpl"), http.StatusOK, "missing.html", nil)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("状态码 = %d, want 500", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("Content-Type = %q, want text/plain", ct)
	}
	if rec.Body.String() != http.StatusText(http.StatusInternalServerError) {
		t.Errorf("响应体 = %q, want %q", rec.Body.String(), http.StatusText(http.StatusInternalServerError))
	}
}

func TestViewHTMLRenderErrorDoesNotLeakPartialBody(t *testing.T) {
	// funcMap 中的 seq 只接受 int，传入字符串会导致模板执行失败。
	v := newTestView(t)
	rec := httptest.NewRecorder()
	v.HTML(rec, requestWithID(http.MethodGet, "/", "req-render-err"), http.StatusOK, TemplateHome, "not-a-page-data")

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("状态码 = %d, want 500", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "<!DOCTYPE html>") {
		t.Errorf("渲染失败时不应写出半截 HTML: %s", rec.Body.String())
	}
}

func TestViewErrorPageDefaultsTo500(t *testing.T) {
	v := newTestView(t)
	rec := httptest.NewRecorder()
	v.ErrorPage(rec, requestWithID(http.MethodGet, "/nope", "req-ep"), dto.ErrorPageData{
		PageData: dto.PageData{Title: "出错了", AppName: "App"},
		Message:  "internal server error",
	})
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("状态码 = %d, want 500", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "500") {
		t.Errorf("页面应展示状态码 500: %s", rec.Body.String())
	}
}

func TestViewFuncMapHelpers(t *testing.T) {
	t.Run("statusLabel", func(t *testing.T) {
		cases := map[string]string{"active": "启用", "inactive": "停用", "disabled": "禁用", " ACTIVE ": "启用", "ghost": "ghost"}
		for in, want := range cases {
			if got := statusLabel(in); got != want {
				t.Errorf("statusLabel(%q) = %q, want %q", in, got, want)
			}
		}
	})
	t.Run("statusClass", func(t *testing.T) {
		if got := statusClass("active"); got != "badge badge-ok" {
			t.Errorf("statusClass(active) = %q", got)
		}
		if got := statusClass("unknown"); got != "badge" {
			t.Errorf("statusClass(unknown) = %q", got)
		}
	})
	t.Run("methodClass", func(t *testing.T) {
		if got := methodClass("delete"); got != "method method-delete" {
			t.Errorf("methodClass(delete) = %q", got)
		}
		if got := methodClass("TRACE"); got != "method" {
			t.Errorf("methodClass(TRACE) = %q", got)
		}
	})
	t.Run("formatTime", func(t *testing.T) {
		if got := formatTime(time.Time{}); got != "-" {
			t.Errorf("零值时间 = %q, want -", got)
		}
		got := formatTime(viewTime())
		if !strings.Contains(got, "2026-09-10") {
			t.Errorf("formatTime = %q, want 含日期", got)
		}
	})
	t.Run("prettyJSON", func(t *testing.T) {
		got := prettyJSON(map[string]int{"a": 1})
		want := string(dquote) + "a" + string(dquote) + ": 1"
		if !strings.Contains(got, want) {
			t.Errorf("prettyJSON = %q", got)
		}
		if got := prettyJSON(make(chan int)); got != "{}" {
			t.Errorf("无法序列化时应返回 {}, got %q", got)
		}
	})
	t.Run("seq/add/upper", func(t *testing.T) {
		fns := funcMap()
		if got := fns["seq"].(func(int) []int)(3); len(got) != 3 || got[2] != 3 {
			t.Errorf("seq(3) = %v", got)
		}
		if got := fns["seq"].(func(int) []int)(-1); len(got) != 0 {
			t.Errorf("seq(-1) = %v, want 空切片", got)
		}
		if got := fns["add"].(func(int, int) int)(2, 3); got != 5 {
			t.Errorf("add(2, 3) = %d", got)
		}
		if got := fns["upper"].(func(string) string)("get"); got != "GET" {
			t.Errorf("upper(get) = %q", got)
		}
	})
}

func TestRequestContext(t *testing.T) {
	if requestContext(nil) == nil {
		t.Error("requestContext(nil) 不应返回 nil")
	}
	req := requestWithID(http.MethodGet, "/", "ctx-1")
	if httpx.RequestIDFromContext(requestContext(req)) != "ctx-1" {
		t.Error("requestContext 未保留请求上下文")
	}
}
