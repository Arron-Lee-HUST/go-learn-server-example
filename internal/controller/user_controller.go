package controller

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"example.com/server/internal/dto"
	"example.com/server/internal/middleware"
	"example.com/server/internal/model"
	"example.com/server/internal/service"
	"example.com/server/internal/view"
	"example.com/server/pkg/httpx"
)

// 用户资源的相对路径，与 prefix 拼接后构成完整路由。
const (
	pathUsers      = "/users"
	pathUserByID   = "/users/{id}"
	pathUserStatus = "/users/{id}/status"

	// pathID 是路由中用户 ID 的路径参数名。
	pathID = "id"

	defaultAPIPrefix = "/api/v1"
)

// UserController 处理用户资源的 HTTP 请求。
type UserController struct {
	users        service.UserService
	view         *view.View
	log          *slog.Logger
	prefix       string
	maxBodyBytes int64
}

// 编译期断言：确保控制器实现了统一的路由注册契约。
var _ Registrar = (*UserController)(nil)

// UserOption 是 NewUserController 的可选配置。
type UserOption func(*UserController)

// WithAPIPrefix 设置 JSON 接口的路由前缀，例如 /api/v1。
func WithAPIPrefix(prefix string) UserOption {
	return func(c *UserController) {
		if strings.TrimSpace(prefix) != "" {
			c.prefix = prefix
		}
	}
}

// WithMaxBodyBytes 设置请求体大小上限。
func WithMaxBodyBytes(n int64) UserOption {
	return func(c *UserController) {
		if n > 0 {
			c.maxBodyBytes = n
		}
	}
}

// NewUserController 构造用户控制器。users 与 v 为必填依赖，缺失时返回错误。
func NewUserController(users service.UserService, v *view.View, log *slog.Logger, opts ...UserOption) (*UserController, error) {
	if users == nil {
		return nil, errors.New("controller: user service is required")
	}
	if v == nil {
		return nil, errors.New("controller: view is required")
	}
	c := &UserController{
		users:        users,
		view:         v,
		log:          log,
		prefix:       defaultAPIPrefix,
		maxBodyBytes: httpx.DefaultMaxBodyBytes,
	}
	if c.log == nil {
		c.log = slog.Default()
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	c.prefix = normalizePrefix(c.prefix)
	return c, nil
}

// Register 把用户资源的全部路由注册到 mux。
//
// 这里使用 Go 1.22 引入的增强路由模式（"METHOD /path/{param}"），
// 因此无需任何第三方路由库即可支持方法匹配、路径参数与 405 自动应答。
func (c *UserController) Register(mux *http.ServeMux) {
	if mux == nil {
		return
	}
	base := c.prefix + pathUsers
	routes := []struct {
		pattern string
		handler http.HandlerFunc
	}{
		{http.MethodGet + " " + base, c.handleList},
		{http.MethodPost + " " + base, c.handleCreate},
		{http.MethodGet + " " + base + "/{id}", c.handleGet},
		{http.MethodPut + " " + base + "/{id}", c.handleUpdate},
		{http.MethodPatch + " " + base + "/{id}", c.handleUpdate},
		{http.MethodPatch + " " + base + "/{id}/status", c.handleChangeStatus},
		{http.MethodDelete + " " + base + "/{id}", c.handleDelete},
	}
	for _, route := range routes {
		mux.HandleFunc(route.pattern, route.handler)
	}
}

// Prefix 返回当前生效的 API 前缀，供页面控制器与文档复用。
func (c *UserController) Prefix() string { return c.prefix }

// handleList 处理 GET {prefix}/users。
func (c *UserController) handleList(w http.ResponseWriter, r *http.Request) {
	var query dto.ListUsersQuery
	if err := httpx.DecodeQuery(r, &query); err != nil {
		c.fail(w, r, err)
		return
	}
	query.Normalize()
	if err := query.Validate(); err != nil {
		c.fail(w, r, err)
		return
	}

	page, err := c.users.List(r.Context(), service.ListUsersQuery{
		Keyword: query.Keyword,
		Status:  model.UserStatus(query.Status),
		Page:    query.Page,
		Size:    query.Size,
		SortBy:  query.SortBy,
		Order:   model.SortOrder(query.Order),
	})
	if err != nil {
		c.fail(w, r, err)
		return
	}
	c.view.Success(w, r, dto.NewUserListResponse(page))
}

// handleCreate 处理 POST {prefix}/users。
func (c *UserController) handleCreate(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateUserRequest
	if err := httpx.DecodeJSON(w, r, &req, c.maxBodyBytes); err != nil {
		c.fail(w, r, err)
		return
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		c.fail(w, r, err)
		return
	}

	user, err := c.users.Create(r.Context(), service.CreateUserCommand{
		Name:   req.Name,
		Email:  req.Email,
		Status: model.UserStatus(req.Status),
	})
	if err != nil {
		c.fail(w, r, err)
		return
	}

	w.Header().Set("Location", c.prefix+pathUsers+"/"+user.ID)
	c.view.Created(w, r, dto.NewUserResponse(*user))
}

// handleGet 处理 GET {prefix}/users/{id}。
func (c *UserController) handleGet(w http.ResponseWriter, r *http.Request) {
	user, err := c.users.Get(r.Context(), r.PathValue(pathID))
	if err != nil {
		c.fail(w, r, err)
		return
	}
	c.view.Success(w, r, dto.NewUserResponse(*user))
}

// handleUpdate 处理 PUT / PATCH {prefix}/users/{id}，两者均为部分更新语义。
func (c *UserController) handleUpdate(w http.ResponseWriter, r *http.Request) {
	var req dto.UpdateUserRequest
	if err := httpx.DecodeJSON(w, r, &req, c.maxBodyBytes); err != nil {
		c.fail(w, r, err)
		return
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		c.fail(w, r, err)
		return
	}

	cmd := service.UpdateUserCommand{Name: req.Name, Email: req.Email}
	if req.Status != nil {
		status := model.UserStatus(*req.Status)
		cmd.Status = &status
	}

	user, err := c.users.Update(r.Context(), r.PathValue(pathID), cmd)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	c.view.Success(w, r, dto.NewUserResponse(*user))
}

// handleChangeStatus 处理 PATCH {prefix}/users/{id}/status。
func (c *UserController) handleChangeStatus(w http.ResponseWriter, r *http.Request) {
	var req dto.ChangeStatusRequest
	if err := httpx.DecodeJSON(w, r, &req, c.maxBodyBytes); err != nil {
		c.fail(w, r, err)
		return
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		c.fail(w, r, err)
		return
	}

	user, err := c.users.ChangeStatus(r.Context(), r.PathValue(pathID), model.UserStatus(req.Status))
	if err != nil {
		c.fail(w, r, err)
		return
	}
	c.view.Success(w, r, dto.NewUserResponse(*user))
}

// handleDelete 处理 DELETE {prefix}/users/{id}，成功时返回 204。
func (c *UserController) handleDelete(w http.ResponseWriter, r *http.Request) {
	if err := c.users.Delete(r.Context(), r.PathValue(pathID)); err != nil {
		c.fail(w, r, err)
		return
	}
	c.view.NoContent(w)
}

// fail 统一处理错误：先按级别记录日志，再交给 view 渲染。
//
// 4xx 记 Warn、5xx 记 Error，避免客户端参数错误污染错误日志与告警。
func (c *UserController) fail(w http.ResponseWriter, r *http.Request, err error) {
	he := toHTTPError(err)
	attrs := []any{
		"request_id", middleware.FromRequest(r),
		"method", r.Method,
		"path", r.URL.Path,
		"status", he.Status,
		"code", he.Code,
		"error", err,
	}
	if he.Status >= http.StatusInternalServerError {
		c.log.ErrorContext(r.Context(), "user request failed", attrs...)
	} else {
		c.log.WarnContext(r.Context(), "user request rejected", attrs...)
	}
	c.view.Failure(w, r, he)
}

// normalizePrefix 归一化路由前缀：补齐前导斜杠、去掉尾部斜杠。
func normalizePrefix(prefix string) string {
	trimmed := strings.TrimSpace(prefix)
	if trimmed == "" {
		return defaultAPIPrefix
	}
	if !strings.HasPrefix(trimmed, "/") {
		trimmed = "/" + trimmed
	}
	trimmed = strings.TrimRight(trimmed, "/")
	if trimmed == "" {
		return defaultAPIPrefix
	}
	return trimmed
}
