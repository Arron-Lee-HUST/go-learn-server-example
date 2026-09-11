package controller

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"example.com/server/internal/dto"
	"example.com/server/internal/model"
	"example.com/server/internal/service"
	"example.com/server/pkg/httpx"
	"example.com/server/pkg/logx"
)

// newUsersMux 注册用户控制器并返回可直接调用的处理器与底层服务。
func newUsersMux(t *testing.T, opts ...UserOption) (http.Handler, *UserController) {
	t.Helper()
	svc, _ := newTestService(t)
	v := newTestView(t)
	c, err := NewUserController(svc, v, logx.Nop(), opts...)
	if err != nil {
		t.Fatalf("NewUserController() error = %v", err)
	}
	mux := http.NewServeMux()
	c.Register(mux)
	return mux, c
}

func TestUserCreateAndGetFlow(t *testing.T) {
	handler, c := newUsersMux(t)
	base := c.Prefix() + "/users"

	createBody := jsonBody(t, dto.CreateUserRequest{Name: "  张三  ", Email: " ZhangSan@Example.com ", Status: "ACTIVE"})
	rec := do(t, handler, http.MethodPost, base, createBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("创建状态码 = %d, want 201 (body=%s)", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != httpx.ContentTypeJSON {
		t.Errorf("Content-Type = %q, want %q", ct, httpx.ContentTypeJSON)
	}

	var env dto.Envelope
	decode(t, rec, &env)
	if env.Code != httpx.CodeOK || env.Message != "created" {
		t.Errorf("包体 = (code=%d, message=%q), want (0, created)", env.Code, env.Message)
	}
	if env.RequestID != "req-test" {
		t.Errorf("request_id = %q, want req-test", env.RequestID)
	}
	raw, err := json.Marshal(env.Data)
	if err != nil {
		t.Fatalf("序列化 data 失败: %v", err)
	}
	var created dto.UserResponse
	if err := json.Unmarshal(raw, &created); err != nil {
		t.Fatalf("data 不是 UserResponse: %v", err)
	}
	if created.Name != "张三" {
		t.Errorf("Name = %q, want 张三", created.Name)
	}
	if created.Email != "zhangsan@example.com" {
		t.Errorf("Email = %q, want 归一化后的小写邮箱", created.Email)
	}
	if created.Status != "active" {
		t.Errorf("Status = %q, want active", created.Status)
	}
	if want := c.Prefix() + "/users/" + created.ID; rec.Header().Get("Location") != want {
		t.Errorf("Location = %q, want %q", rec.Header().Get("Location"), want)
	}

	// 按 ID 查询刚创建的资源。
	rec = do(t, handler, http.MethodGet, base+"/"+created.ID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("查询状态码 = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	env = dto.Envelope{}
	decode(t, rec, &env)
	raw, _ = json.Marshal(env.Data)
	var fetched dto.UserResponse
	if err := json.Unmarshal(raw, &fetched); err != nil {
		t.Fatalf("data 不是 UserResponse: %v", err)
	}
	if fetched.ID != created.ID {
		t.Errorf("ID = %q, want %q", fetched.ID, created.ID)
	}

	// 列表接口应能查到该用户。
	rec = do(t, handler, http.MethodGet, base, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("列表状态码 = %d, want 200", rec.Code)
	}
	env = dto.Envelope{}
	decode(t, rec, &env)
	raw, _ = json.Marshal(env.Data)
	var list dto.UserListResponse
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatalf("data 不是 UserListResponse: %v", err)
	}
	if list.Total != 1 || len(list.Items) != 1 {
		t.Errorf("列表 = (total=%d, items=%d), want (1, 1)", list.Total, len(list.Items))
	}
	if list.Items[0].Email != "zhangsan@example.com" {
		t.Errorf("列表首项 = %+v", list.Items[0])
	}
}

func TestUserListQueryParameters(t *testing.T) {
	svc, repo := newTestService(t, service.WithPaging(2, 3))
	v := newTestView(t)
	c, err := NewUserController(svc, v, logx.Nop())
	if err != nil {
		t.Fatalf("NewUserController() error = %v", err)
	}
	handler := http.NewServeMux()
	c.Register(handler)
	base := c.Prefix() + "/users"

	seedUser(t, repo, "11111111-1111-4111-8111-000000000001", "Alice", "alice@example.com", model.UserStatusActive)
	seedUser(t, repo, "11111111-1111-4111-8111-000000000002", "Bob", "bob@example.com", model.UserStatusInactive)
	seedUser(t, repo, "11111111-1111-4111-8111-000000000003", "Carol", "carol@example.com", model.UserStatusActive)
	seedUser(t, repo, "11111111-1111-4111-8111-000000000004", "Dave", "dave@example.com", model.UserStatusDisabled)

	listOf := func(t *testing.T, query string) dto.UserListResponse {
		t.Helper()
		rec := do(t, handler, http.MethodGet, base+query, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s 状态码 = %d, want 200 (body=%s)", query, rec.Code, rec.Body.String())
		}
		var env dto.Envelope
		decode(t, rec, &env)
		raw, err := json.Marshal(env.Data)
		if err != nil {
			t.Fatalf("序列化 data 失败: %v", err)
		}
		var out dto.UserListResponse
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("data 不是 UserListResponse: %v", err)
		}
		return out
	}

	t.Run("默认分页取自配置", func(t *testing.T) {
		got := listOf(t, "")
		if got.Page != 1 || got.Size != 2 || got.Total != 4 || got.Pages != 2 {
			t.Errorf("分页 = %+v, want page=1 size=2 total=4 pages=2", got)
		}
	})

	t.Run("页大小超上限被截断", func(t *testing.T) {
		got := listOf(t, "?page_size=9999")
		if got.Size != 3 {
			t.Errorf("Size = %d, want 3", got.Size)
		}
	})

	t.Run("关键字过滤", func(t *testing.T) {
		got := listOf(t, "?keyword=ali")
		if got.Total != 1 || got.Items[0].Name != "Alice" {
			t.Errorf("关键字过滤 = %+v, want 仅 Alice", got.Items)
		}
	})

	t.Run("状态过滤", func(t *testing.T) {
		got := listOf(t, "?status=ACTIVE&page_size=10")
		if got.Total != 2 {
			t.Errorf("Total = %d, want 2", got.Total)
		}
	})

	t.Run("排序", func(t *testing.T) {
		got := listOf(t, "?sort_by=name&order=asc&page_size=10")
		names := make([]string, 0, len(got.Items))
		for _, item := range got.Items {
			names = append(names, item.Name)
		}
		// 页大小上限为 3，因此首页只包含升序前三项。
		if strings.Join(names, ",") != "Alice,Bob,Carol" {
			t.Errorf("升序结果 = %v, want [Alice Bob Carol]", names)
		}
		if got.Total != 4 || got.Pages != 2 {
			t.Errorf("Total/Pages = (%d, %d), want (4, 2)", got.Total, got.Pages)
		}
	})

	t.Run("非法查询参数返回 400", func(t *testing.T) {
		for _, query := range []string{"?status=ghost", "?sort_by=password", "?order=sideways", "?page=-1", "?page_size=-5"} {
			rec := do(t, handler, http.MethodGet, base+query, "")
			if rec.Code != http.StatusBadRequest {
				t.Errorf("GET %s 状态码 = %d, want 400 (body=%s)", query, rec.Code, rec.Body.String())
				continue
			}
			var env dto.Envelope
			decode(t, rec, &env)
			if env.Code != httpx.CodeBadRequest {
				t.Errorf("GET %s code = %d, want %d", query, env.Code, httpx.CodeBadRequest)
			}
			if len(env.Errors) == 0 {
				t.Errorf("GET %s 应返回字段级错误明细: %s", query, rec.Body.String())
			}
		}
	})
}

func TestUserCreateRejectsInvalidBody(t *testing.T) {
	handler, c := newUsersMux(t)
	target := c.Prefix() + "/users"

	tests := []struct {
		name      string
		body      string
		wantField string
	}{
		{"空请求体", "", ""},
		{"非法 JSON", "{not-json", ""},
		{"多个 JSON 文档", `{"name":"a","email":"a@example.com"}{"name":"b"}`, ""},
		{"未知字段", `{"name":"a","email":"a@example.com","role":"admin"}`, ""},
		{"名称为空", `{"name":"  ","email":"a@example.com"}`, "name"},
		{"邮箱格式错误", `{"name":"李四","email":"not-an-email"}`, "email"},
		{"非法状态", `{"name":"李四","email":"a@example.com","status":"ghost"}`, "status"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(t, handler, http.MethodPost, target, tt.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("状态码 = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
			}
			var env dto.Envelope
			decode(t, rec, &env)
			if env.Code != httpx.CodeBadRequest {
				t.Errorf("code = %d, want %d", env.Code, httpx.CodeBadRequest)
			}
			if env.Data != nil {
				t.Errorf("错误响应不应携带 data: %v", env.Data)
			}
			if tt.wantField == "" {
				return
			}
			found := false
			for _, fe := range env.Errors {
				if fe.Field == tt.wantField {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("errors = %+v, want 含字段 %q", env.Errors, tt.wantField)
			}
		})
	}
}

func TestUserCreateRejectsOversizedBody(t *testing.T) {
	svc, _ := newTestService(t)
	c, err := NewUserController(svc, newTestView(t), logx.Nop(), WithMaxBodyBytes(48))
	if err != nil {
		t.Fatalf("NewUserController() error = %v", err)
	}
	handler := http.NewServeMux()
	c.Register(handler)

	body := jsonBody(t, dto.CreateUserRequest{Name: strings.Repeat("很", 40), Email: "long@example.com"})
	rec := do(t, handler, http.MethodPost, c.Prefix()+"/users", body)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("状态码 = %d, want 413 (body=%s)", rec.Code, rec.Body.String())
	}
	var env dto.Envelope
	decode(t, rec, &env)
	if env.Code != httpx.CodeTooLarge {
		t.Errorf("code = %d, want %d", env.Code, httpx.CodeTooLarge)
	}
}

func TestUserCreateConflict(t *testing.T) {
	handler, c := newUsersMux(t)
	target := c.Prefix() + "/users"
	body := jsonBody(t, dto.CreateUserRequest{Name: "张三", Email: "dup@example.com", Status: "active"})

	if rec := do(t, handler, http.MethodPost, target, body); rec.Code != http.StatusCreated {
		t.Fatalf("首次创建状态码 = %d, want 201 (body=%s)", rec.Code, rec.Body.String())
	}
	rec := do(t, handler, http.MethodPost, target, body)
	if rec.Code != http.StatusConflict {
		t.Fatalf("重复创建状态码 = %d, want 409 (body=%s)", rec.Code, rec.Body.String())
	}
	var env dto.Envelope
	decode(t, rec, &env)
	if env.Code != httpx.CodeConflict {
		t.Errorf("code = %d, want %d", env.Code, httpx.CodeConflict)
	}
	if env.Message != "email already registered" {
		t.Errorf("message = %q", env.Message)
	}
}

func TestUserGetMissingAndInvalidID(t *testing.T) {
	handler, c := newUsersMux(t)
	base := c.Prefix() + "/users"

	rec := do(t, handler, http.MethodGet, base+"/00000000-0000-4000-8000-000000000000", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("不存在资源状态码 = %d, want 404 (body=%s)", rec.Code, rec.Body.String())
	}
	var env dto.Envelope
	decode(t, rec, &env)
	if env.Code != httpx.CodeNotFound {
		t.Errorf("code = %d, want %d", env.Code, httpx.CodeNotFound)
	}

	rec = do(t, handler, http.MethodGet, base+"/not-a-uuid", "")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("非法 ID 状态码 = %d, want 422 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestUserUpdatePartialSemantics(t *testing.T) {
	svc, repo := newTestService(t)
	c, err := NewUserController(svc, newTestView(t), logx.Nop())
	if err != nil {
		t.Fatalf("NewUserController() error = %v", err)
	}
	handler := http.NewServeMux()
	c.Register(handler)
	user := seedUser(t, repo, "22222222-2222-4222-8222-000000000001", "张三", "zhangsan@example.com", model.UserStatusActive)
	target := c.Prefix() + "/users/" + user.ID

	for _, method := range []string{http.MethodPatch, http.MethodPut} {
		t.Run(method, func(t *testing.T) {
			rec := do(t, handler, method, target, jsonBody(t, map[string]string{"name": "张三丰"}))
			if rec.Code != http.StatusOK {
				t.Fatalf("%s 状态码 = %d, want 200 (body=%s)", method, rec.Code, rec.Body.String())
			}
			var env dto.Envelope
			decode(t, rec, &env)
			raw, _ := json.Marshal(env.Data)
			var updated dto.UserResponse
			if err := json.Unmarshal(raw, &updated); err != nil {
				t.Fatalf("data 不是 UserResponse: %v", err)
			}
			if updated.Name != "张三丰" {
				t.Errorf("Name = %q, want 张三丰", updated.Name)
			}
			if updated.Email != "zhangsan@example.com" {
				t.Errorf("Email 被意外修改: %q", updated.Email)
			}
		})
	}

	t.Run("空对象被拒绝", func(t *testing.T) {
		rec := do(t, handler, http.MethodPatch, target, `{}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("状态码 = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
		}
		var env dto.Envelope
		decode(t, rec, &env)
		if len(env.Errors) == 0 || env.Errors[0].Field != "body" {
			t.Errorf("errors = %+v, want body 字段错误", env.Errors)
		}
	})

	t.Run("非法字段值被拒绝", func(t *testing.T) {
		rec := do(t, handler, http.MethodPatch, target, `{"email":"nope"}`)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("状态码 = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
		}
	})
}

func TestUserChangeStatus(t *testing.T) {
	svc, repo := newTestService(t)
	c, err := NewUserController(svc, newTestView(t), logx.Nop())
	if err != nil {
		t.Fatalf("NewUserController() error = %v", err)
	}
	handler := http.NewServeMux()
	c.Register(handler)
	user := seedUser(t, repo, "33333333-3333-4333-8333-000000000001", "张三", "zhangsan@example.com", model.UserStatusActive)
	target := c.Prefix() + "/users/" + user.ID + "/status"

	rec := do(t, handler, http.MethodPatch, target, `{"status":" INACTIVE "}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	var env dto.Envelope
	decode(t, rec, &env)
	raw, _ := json.Marshal(env.Data)
	var updated dto.UserResponse
	if err := json.Unmarshal(raw, &updated); err != nil {
		t.Fatalf("data 不是 UserResponse: %v", err)
	}
	if updated.Status != "inactive" {
		t.Errorf("Status = %q, want inactive", updated.Status)
	}

	t.Run("非法取值返回 400", func(t *testing.T) {
		rec := do(t, handler, http.MethodPatch, target, `{"status":"ghost"}`)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("状态码 = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("终态不可流转返回 409", func(t *testing.T) {
		if rec := do(t, handler, http.MethodPatch, target, `{"status":"disabled"}`); rec.Code != http.StatusOK {
			t.Fatalf("置为 disabled 状态码 = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
		}
		rec := do(t, handler, http.MethodPatch, target, `{"status":"active"}`)
		if rec.Code != http.StatusConflict {
			t.Errorf("状态码 = %d, want 409 (body=%s)", rec.Code, rec.Body.String())
		}
		var env dto.Envelope
		decode(t, rec, &env)
		if env.Message != "illegal user status transition" {
			t.Errorf("message = %q", env.Message)
		}
	})
}

func TestUserDelete(t *testing.T) {
	svc, repo := newTestService(t)
	c, err := NewUserController(svc, newTestView(t), logx.Nop())
	if err != nil {
		t.Fatalf("NewUserController() error = %v", err)
	}
	handler := http.NewServeMux()
	c.Register(handler)
	user := seedUser(t, repo, "44444444-4444-4444-8444-000000000001", "张三", "zhangsan@example.com", model.UserStatusActive)
	target := c.Prefix() + "/users/" + user.ID

	rec := do(t, handler, http.MethodDelete, target, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("状态码 = %d, want 204 (body=%s)", rec.Code, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Errorf("204 不应携带响应体, got %q", rec.Body.String())
	}

	rec = do(t, handler, http.MethodDelete, target, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("重复删除状态码 = %d, want 404", rec.Code)
	}
}

func TestUserRoutesRejectWrongMethod(t *testing.T) {
	handler, c := newUsersMux(t)
	target := c.Prefix() + "/users/55555555-5555-4555-8555-000000000001"

	rec := do(t, handler, http.MethodPost, target, `{}`)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("状态码 = %d, want 405", rec.Code)
	}
}

func TestUserHandlerMapsServiceFailureTo500(t *testing.T) {
	c, err := NewUserController(failingUserService{}, newTestView(t), logx.Nop())
	if err != nil {
		t.Fatalf("NewUserController() error = %v", err)
	}
	handler := http.NewServeMux()
	c.Register(handler)
	base := c.Prefix() + "/users"

	rec := do(t, handler, http.MethodGet, base, "")
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("列表状态码 = %d, want 500 (body=%s)", rec.Code, rec.Body.String())
	}
	var env dto.Envelope
	decode(t, rec, &env)
	if env.Code != httpx.CodeInternal {
		t.Errorf("code = %d, want %d", env.Code, httpx.CodeInternal)
	}
	if strings.Contains(rec.Body.String(), "boom") {
		t.Errorf("响应体泄露内部细节: %s", rec.Body.String())
	}

	rec = do(t, handler, http.MethodPost, base, jsonBody(t, dto.CreateUserRequest{Name: "张三", Email: "a@example.com"}))
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("创建状态码 = %d, want 500 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestUserControllerHonorsCustomPrefix(t *testing.T) {
	c, err := NewUserController(failingUserService{}, newTestView(t), logx.Nop(), WithAPIPrefix("api/v2/"))
	if err != nil {
		t.Fatalf("NewUserController() error = %v", err)
	}
	if c.Prefix() != "/api/v2" {
		t.Fatalf("Prefix = %q, want /api/v2", c.Prefix())
	}
	handler := http.NewServeMux()
	c.Register(handler)

	rec := do(t, handler, http.MethodGet, "/api/v2/users", "")
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("自定义前缀未生效: 状态码 = %d", rec.Code)
	}
	rec = do(t, handler, http.MethodGet, "/api/v1/users", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("旧前缀不应再匹配: 状态码 = %d", rec.Code)
	}
}
