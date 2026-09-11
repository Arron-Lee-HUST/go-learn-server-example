package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/server/internal/dto"
	"example.com/server/internal/model"
	"example.com/server/internal/repository"
	"example.com/server/internal/service"
	"example.com/server/internal/view"
	"example.com/server/pkg/httpx"
	"example.com/server/pkg/logx"
	"example.com/server/pkg/valid"
)

// controllerTime 提供确定性时间基准。
func controllerTime() time.Time {
	return time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
}

// newTestView 构造使用内嵌模板与固定时钟的 View。
func newTestView(t *testing.T) *view.View {
	t.Helper()
	v, err := view.New(logx.Nop(), view.WithClock(func() time.Time { return controllerTime() }))
	if err != nil {
		t.Fatalf("view.New() error = %v", err)
	}
	return v
}

// newTestService 构造基于内存仓储的用户服务，并返回仓储以便布置数据。
func newTestService(t *testing.T, opts ...service.Option) (service.UserService, *repository.MemoryUserRepository) {
	t.Helper()
	repo := repository.NewMemoryUserRepository()
	base := []service.Option{
		service.WithLogger(logx.Nop()),
		service.WithClock(func() time.Time { return controllerTime() }),
	}
	svc, err := service.NewUserService(repo, append(base, opts...)...)
	if err != nil {
		t.Fatalf("service.NewUserService() error = %v", err)
	}
	return svc, repo
}

// seedUser 直接向仓储写入一个用户并返回它。
func seedUser(t *testing.T, repo *repository.MemoryUserRepository, id, name, email string, status model.UserStatus) model.User {
	t.Helper()
	u := model.NewUser(id, name, email, status, controllerTime().Add(-time.Hour))
	if err := repo.Create(context.Background(), u); err != nil {
		t.Fatalf("写入种子用户 %s 失败: %v", email, err)
	}
	return *u
}

// jsonBody 把值序列化为 JSON 字符串。
func jsonBody(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("序列化请求体失败: %v", err)
	}
	return string(data)
}

// do 以指定方法、路径与请求体执行一次调用，返回响应记录器。
func do(t *testing.T, handler http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req = req.WithContext(httpx.WithRequestID(req.Context(), "req-test"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

// decode 把响应体解析到目标结构。
func decode(t *testing.T, rec *httptest.ResponseRecorder, dst any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), dst); err != nil {
		t.Fatalf("响应体不是合法 JSON: %v (body=%s)", err, rec.Body.String())
	}
}

// errBoom 是下层故障的哨兵错误。
var errBoom = errors.New("boom")

// failingUserService 让所有业务用例都失败，用于验证控制器的错误映射。
type failingUserService struct{}

var _ service.UserService = failingUserService{}

func (failingUserService) Create(context.Context, service.CreateUserCommand) (*model.User, error) {
	return nil, errBoom
}
func (failingUserService) Get(context.Context, string) (*model.User, error) { return nil, errBoom }
func (failingUserService) List(context.Context, service.ListUsersQuery) (model.Page[model.User], error) {
	return model.Page[model.User]{}, errBoom
}
func (failingUserService) Update(context.Context, string, service.UpdateUserCommand) (*model.User, error) {
	return nil, errBoom
}
func (failingUserService) ChangeStatus(context.Context, string, model.UserStatus) (*model.User, error) {
	return nil, errBoom
}
func (failingUserService) Delete(context.Context, string) error { return errBoom }
func (failingUserService) Statistics(context.Context) (model.UserStatistics, error) {
	return model.UserStatistics{}, errBoom
}

func TestToHTTPErrorMapping(t *testing.T) {
	fieldErrs := valid.Errors{{Field: "email", Message: "格式不正确"}}
	tests := []struct {
		name        string
		err         error
		wantStatus  int
		wantCode    int
		wantMessage string
	}{
		{"nil 返回 nil", nil, 0, 0, ""},
		{"字段校验失败映射 400", fieldErrs, http.StatusBadRequest, httpx.CodeBadRequest, "request validation failed"},
		{"邮箱冲突映射 409", model.ErrUserEmailExists, http.StatusConflict, httpx.CodeConflict, "email already registered"},
		{"非法状态流转映射 409", model.ErrUserStatusIllegal, http.StatusConflict, httpx.CodeConflict, "illegal user status transition"},
		{"用户不存在映射 404", model.ErrUserNotFound, http.StatusNotFound, httpx.CodeNotFound, "user not found"},
		{"通用不存在映射 404", model.ErrNotFound, http.StatusNotFound, httpx.CodeNotFound, "resource not found"},
		{"通用冲突映射 409", model.ErrConflict, http.StatusConflict, httpx.CodeConflict, "resource conflict"},
		{"领域非法映射 422", model.ErrInvalid, http.StatusUnprocessableEntity, httpx.CodeUnprocessable, "invalid request payload"},
		{"上游超时映射 504", context.DeadlineExceeded, http.StatusGatewayTimeout, httpx.CodeTimeout, "upstream timeout"},
		{"请求取消映射 503", context.Canceled, http.StatusServiceUnavailable, httpx.CodeUnavailable, "request canceled"},
		{"未知错误映射 500", errBoom, http.StatusInternalServerError, httpx.CodeInternal, "internal server error"},
		{
			name:        "包装后的错误仍可识别",
			err:         fmt.Errorf("service: load user: %w", model.ErrUserNotFound),
			wantStatus:  http.StatusNotFound,
			wantCode:    httpx.CodeNotFound,
			wantMessage: "user not found",
		},
		{
			name:        "已是 HTTP 错误时原样返回",
			err:         httpx.PayloadTooLarge("too big"),
			wantStatus:  http.StatusRequestEntityTooLarge,
			wantCode:    httpx.CodeTooLarge,
			wantMessage: "too big",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := toHTTPError(tt.err)
			if tt.err == nil {
				if got != nil {
					t.Fatalf("toHTTPError(nil) = %+v, want nil", got)
				}
				return
			}
			if got == nil {
				t.Fatalf("toHTTPError(%v) = nil, want 非 nil", tt.err)
			}
			if got.Status != tt.wantStatus || got.Code != tt.wantCode {
				t.Errorf("映射结果 = (status=%d, code=%d), want (%d, %d)", got.Status, got.Code, tt.wantStatus, tt.wantCode)
			}
			if got.Message != tt.wantMessage {
				t.Errorf("message = %q, want %q", got.Message, tt.wantMessage)
			}
			// valid.Errors 是切片，errors.Is 无法用 == 比较，此处按类型跳过。
			if _, isFields := tt.err.(valid.Errors); !isFields && !errors.Is(got, tt.err) {
				t.Errorf("对外错误应保留内部原因链: %v", got)
			}
		})
	}
}

func TestToHTTPErrorPrefersSpecificDomainError(t *testing.T) {
	// ErrUserEmailExists 同时包装了 ErrConflict，必须优先命中更具体的分支。
	got := toHTTPError(fmt.Errorf("service: create user: %w", model.ErrUserEmailExists))
	if got.Message != "email already registered" {
		t.Errorf("message = %q, want 更具体的邮箱冲突提示", got.Message)
	}
}

func TestToHTTPErrorKeepsFieldDetails(t *testing.T) {
	fields := valid.Errors{
		{Field: "name", Message: "不能为空"},
		{Field: "email", Message: "格式不正确"},
	}
	got := toHTTPError(fields)
	if got.Status != http.StatusBadRequest {
		t.Fatalf("状态码 = %d, want 400", got.Status)
	}
	details := valid.FieldsOrNil(got)
	if len(details) != 2 {
		t.Fatalf("字段明细 = %v, want 2 条", details)
	}
	if strings.Contains(got.Message, "不能为空") {
		t.Errorf("message 不应直接拼接字段明细: %q", got.Message)
	}
}

func TestToHTTPErrorDoesNotLeakInternalCause(t *testing.T) {
	got := toHTTPError(fmt.Errorf("dial tcp 10.0.0.1:3306: %w", errBoom))
	if strings.Contains(got.Message, "10.0.0.1") || strings.Contains(got.Message, "boom") {
		t.Errorf("对外消息泄露了内部细节: %q", got.Message)
	}
	if got.Err == nil || !errors.Is(got.Err, errBoom) {
		t.Errorf("内部原因应保留在 Err 字段供日志使用: %+v", got)
	}
}

func TestNormalizePrefix(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", defaultAPIPrefix},
		{"   ", defaultAPIPrefix},
		{"/api/v1", "/api/v1"},
		{"/api/v1/", "/api/v1"},
		{"/api/v1///", "/api/v1"},
		{"api/v2", "/api/v2"},
		{"/", defaultAPIPrefix},
		{"  /api/v3  ", "/api/v3"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			if got := normalizePrefix(tt.in); got != tt.want {
				t.Errorf("normalizePrefix(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestUserOptionsAreDefensive(t *testing.T) {
	c, err := NewUserController(failingUserService{}, newTestView(t), logx.Nop())
	if err != nil {
		t.Fatalf("NewUserController() error = %v", err)
	}
	if c.Prefix() != defaultAPIPrefix {
		t.Errorf("默认前缀 = %q, want %q", c.Prefix(), defaultAPIPrefix)
	}
	if c.maxBodyBytes != httpx.DefaultMaxBodyBytes {
		t.Errorf("默认请求体上限 = %d, want %d", c.maxBodyBytes, httpx.DefaultMaxBodyBytes)
	}

	// 非法选项应被忽略而不是破坏默认值。
	WithAPIPrefix("   ")(c)
	WithMaxBodyBytes(0)(c)
	WithMaxBodyBytes(-1)(c)
	if c.Prefix() != defaultAPIPrefix || c.maxBodyBytes != httpx.DefaultMaxBodyBytes {
		t.Errorf("非法选项改写了配置: prefix=%q maxBody=%d", c.Prefix(), c.maxBodyBytes)
	}

	WithAPIPrefix("/api/v9")(c)
	WithMaxBodyBytes(2048)(c)
	if c.Prefix() != "/api/v9" {
		t.Errorf("Prefix = %q, want /api/v9", c.Prefix())
	}
	if c.maxBodyBytes != 2048 {
		t.Errorf("maxBodyBytes = %d, want 2048", c.maxBodyBytes)
	}

	// 前缀归一化只在构造期发生，因此带尾斜杠的前缀应通过构造函数验证。
	normalized, err := NewUserController(failingUserService{}, newTestView(t), logx.Nop(), WithAPIPrefix("/api/v9/"))
	if err != nil {
		t.Fatalf("NewUserController() error = %v", err)
	}
	if normalized.Prefix() != "/api/v9" {
		t.Errorf("构造期归一化 Prefix = %q, want /api/v9", normalized.Prefix())
	}
}

func TestNewUserControllerRequiresDependencies(t *testing.T) {
	svc, _ := newTestService(t)
	v := newTestView(t)

	if _, err := NewUserController(nil, v, logx.Nop()); err == nil {
		t.Error("缺少 service 时应返回错误")
	}
	if _, err := NewUserController(svc, nil, logx.Nop()); err == nil {
		t.Error("缺少 view 时应返回错误")
	}
	// nil 日志器应回退到 slog.Default()。
	c, err := NewUserController(svc, v, nil, nil)
	if err != nil {
		t.Fatalf("NewUserController() error = %v", err)
	}
	if c.log == nil {
		t.Error("nil 日志器应被替换为默认日志器")
	}
}

func TestRegisterIgnoresNilMux(t *testing.T) {
	svc, _ := newTestService(t)
	v := newTestView(t)
	userController, err := NewUserController(svc, v, logx.Nop())
	if err != nil {
		t.Fatalf("NewUserController() error = %v", err)
	}
	pageController, err := NewPageController(svc, v, logx.Nop(), PageOptions{}, controllerTime())
	if err != nil {
		t.Fatalf("NewPageController() error = %v", err)
	}
	healthController := NewHealthController(v, logx.Nop(), controllerTime())

	userController.Register(nil)
	pageController.Register(nil)
	healthController.Register(nil)
}

func TestDTOEnvelopeIsStable(t *testing.T) {
	// 统一响应包体是对外契约，字段名一旦发布就不应随意变更。
	env := dto.Envelope{Code: 0, Message: "ok", Timestamp: 1}
	data, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	for _, want := range []string{"code", "message", "timestamp"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("响应包体缺少字段 %q: %s", want, data)
		}
	}
	for _, absent := range []string{"data", "errors", "request_id"} {
		if strings.Contains(string(data), absent) {
			t.Errorf("空值字段 %q 不应出现在响应体中: %s", absent, data)
		}
	}
}
