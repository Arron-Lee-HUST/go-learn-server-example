package controller

import (
	"errors"
	"log/slog"
	"net/http"
	"runtime"
	"strings"
	"time"

	"example.com/server/internal/dto"
	"example.com/server/internal/middleware"
	"example.com/server/internal/model"
	"example.com/server/internal/service"
	"example.com/server/internal/view"
	"example.com/server/pkg/buildinfo"
	"example.com/server/pkg/httpx"
	"example.com/server/pkg/valid"
)

// 页面路由与表单约束。
const (
	pathHome    = "/{$}" // Go 1.22 语法：仅精确匹配根路径，不吞掉其它请求
	pathUsersUI = "/users"
	pathFavicon = "/favicon.ico"

	// maxFormBytes 限制 HTML 表单体积。ParseForm 本身不设上限，必须自行约束。
	maxFormBytes int64 = 64 << 10
)

// PageOptions 描述页面渲染所需的应用元信息，通常来自 config.Config。
type PageOptions struct {
	AppName   string
	Env       string
	APIPrefix string
	Driver    string
	Runtime   string
}

// PageController 渲染面向浏览器的 HTML 页面。
//
// 这是 MVC 中 View 的经典用法：Controller 组装视图模型（dto.*PageData），
// View 负责模板渲染与自动转义，两者都不关心对方的实现细节。
type PageController struct {
	users     service.UserService
	view      *view.View
	log       *slog.Logger
	opts      PageOptions
	startedAt time.Time

	layers    []dto.LayerDoc
	endpoints []dto.EndpointDoc
	curlHints []string
}

var _ Registrar = (*PageController)(nil)

// NewPageController 构造页面控制器。
func NewPageController(users service.UserService, v *view.View, log *slog.Logger, opts PageOptions, startedAt time.Time) (*PageController, error) {
	if users == nil {
		return nil, errors.New("controller: user service is required")
	}
	if v == nil {
		return nil, errors.New("controller: view is required")
	}
	if log == nil {
		log = slog.Default()
	}
	if startedAt.IsZero() {
		startedAt = time.Now()
	}

	normalized := PageOptions{
		AppName:   orDefaultString(opts.AppName, "go-mvc-server"),
		Env:       orDefaultString(opts.Env, "development"),
		APIPrefix: normalizePrefix(opts.APIPrefix),
		Driver:    orDefaultString(opts.Driver, "memory"),
		Runtime:   orDefaultString(opts.Runtime, runtime.Version()),
	}

	return &PageController{
		users:     users,
		view:      v,
		log:       log,
		opts:      normalized,
		startedAt: startedAt,
		layers:    layerDocs(),
		endpoints: endpointDocs(normalized.APIPrefix),
		curlHints: curlHints(normalized.APIPrefix),
	}, nil
}

// Register 注册页面路由。
func (c *PageController) Register(mux *http.ServeMux) {
	if mux == nil {
		return
	}
	mux.HandleFunc(http.MethodGet+" "+pathHome, c.handleHome)
	mux.HandleFunc(http.MethodGet+" "+pathUsersUI, c.handleUsers)
	mux.HandleFunc(http.MethodPost+" "+pathUsersUI, c.handleUserForm)
	mux.HandleFunc(http.MethodGet+" "+pathFavicon, c.handleFavicon)
}

// handleHome 渲染首页：架构说明、接口一览与实时统计。
func (c *PageController) handleHome(w http.ResponseWriter, r *http.Request) {
	stats, err := c.users.Statistics(r.Context())
	if err != nil {
		c.failPage(w, r, err, "无法读取用户统计信息")
		return
	}

	c.view.HTML(w, r, http.StatusOK, view.TemplateHome, dto.HomePageData{
		PageData:   c.baseData(r, "首页"),
		Statistics: stats,
		Endpoints:  c.endpoints,
		Layers:     c.layers,
		CurlHints:  c.curlHints,
		GoVersion:  c.opts.Runtime,
		Driver:     c.opts.Driver,
	})
}

// handleUsers 渲染用户列表页，支持筛选、排序与分页。
func (c *PageController) handleUsers(w http.ResponseWriter, r *http.Request) {
	var query dto.ListUsersQuery
	if err := httpx.DecodeQuery(r, &query); err != nil {
		c.failPage(w, r, err, "查询参数不合法")
		return
	}
	query.Normalize()
	if err := query.Validate(); err != nil {
		c.failPage(w, r, err, "查询参数不合法")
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
		c.failPage(w, r, err, "无法加载用户列表")
		return
	}
	stats, err := c.users.Statistics(r.Context())
	if err != nil {
		c.failPage(w, r, err, "无法读取用户统计信息")
		return
	}

	data := dto.UsersPageData{
		PageData:   c.baseData(r, "用户管理"),
		Users:      make([]dto.UserResponse, 0, len(page.Items)),
		Statistics: stats,
		Statuses:   model.UserStatusNames(),
		SortFields: model.SortableUserFields,
		Keyword:    query.Keyword,
		Status:     query.Status,
		SortBy:     orDefaultString(query.SortBy, model.DefaultSortField),
		Order:      orDefaultString(query.Order, string(model.SortDesc)),
		Total:      page.Total,
		Page:       page.Page,
		Size:       page.Size,
		Pages:      page.Pages,
		HasPrev:    page.HasPrev(),
		HasNext:    page.HasNext(),
		Notice:     noticeFromQuery(r),
	}
	for _, user := range page.Items {
		data.Users = append(data.Users, dto.NewUserResponse(user))
	}

	c.view.HTML(w, r, http.StatusOK, view.TemplateUsers, data)
}

// handleUserForm 处理 HTML 表单创建用户，成功后以 303 跳转回列表页。
//
// 采用 POST-Redirect-GET 模式，避免用户刷新页面时重复提交表单。
func (c *PageController) handleUserForm(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		c.failPage(w, r, formParseError(err), "表单解析失败，请确认提交类型为 application/x-www-form-urlencoded")
		return
	}

	req := dto.CreateUserRequest{
		Name:   r.PostForm.Get("name"),
		Email:  r.PostForm.Get("email"),
		Status: r.PostForm.Get("status"),
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		c.failPage(w, r, err, "表单字段校验未通过")
		return
	}

	user, err := c.users.Create(r.Context(), service.CreateUserCommand{
		Name:   req.Name,
		Email:  req.Email,
		Status: model.UserStatus(req.Status),
	})
	if err != nil {
		c.failPage(w, r, err, "创建用户失败，邮箱可能已被占用")
		return
	}

	c.log.InfoContext(r.Context(), "user created via html form",
		"user_id", user.ID, "request_id", middleware.FromRequest(r))
	http.Redirect(w, r, pathUsersUI+"?created=1", http.StatusSeeOther)
}

// formParseError 把表单解析失败归类为客户端错误。
//
// 不这样处理的话，解析失败会落到 toHTTPError 的兜底分支被判成 500：
// 既会污染错误日志与告警，也会让客户端误以为是服务端故障。
func formParseError(err error) error {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		return httpx.Wrap(err, http.StatusRequestEntityTooLarge, httpx.CodeTooLarge,
			"form body must not exceed %d bytes", maxBytesErr.Limit)
	}
	return httpx.Wrap(err, http.StatusBadRequest, httpx.CodeBadRequest, "malformed form body")
}

// handleFavicon 直接返回 204，避免浏览器默认请求产生无意义的 404 日志。
func (c *PageController) handleFavicon(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

// NotFound 渲染 404 响应：API 路径返回 JSON 包体，其余路径返回 HTML 页面。
//
// 由 router 在 mux 未匹配到任何路由时调用，替代 net/http 的纯文本默认响应。
func (c *PageController) NotFound(w http.ResponseWriter, r *http.Request) {
	he := httpx.NotFound("route %s %s not found", r.Method, r.URL.Path)
	if c.isAPIPath(r.URL.Path) {
		c.view.Failure(w, r, he)
		return
	}
	c.view.ErrorPage(w, r, dto.ErrorPageData{
		PageData: c.baseData(r, "页面不存在"),
		Status:   he.Status,
		Code:     he.Code,
		Message:  "页面不存在",
		Hint:     "请求的路径 " + r.URL.Path + " 没有对应的处理器，请检查拼写或从首页开始浏览。",
	})
}

// isAPIPath 报告路径是否属于 JSON API。
func (c *PageController) isAPIPath(requestPath string) bool {
	return requestPath == c.opts.APIPrefix || strings.HasPrefix(requestPath, c.opts.APIPrefix+"/")
}

// baseData 组装所有页面共享的基础数据。
func (c *PageController) baseData(r *http.Request, title string) dto.PageData {
	now := time.Now()
	return dto.PageData{
		Title:     title,
		AppName:   c.opts.AppName,
		Env:       c.opts.Env,
		APIPrefix: c.opts.APIPrefix,
		Version:   buildinfo.Version,
		RequestID: middleware.FromRequest(r),
		Path:      r.URL.Path,
		Year:      now.Year(),
		Now:       now,
	}
}

// failPage 把错误渲染为 HTML 错误页，并按级别记录日志。
func (c *PageController) failPage(w http.ResponseWriter, r *http.Request, err error, hint string) {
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
		c.log.ErrorContext(r.Context(), "page request failed", attrs...)
	} else {
		c.log.WarnContext(r.Context(), "page request rejected", attrs...)
	}

	message := he.Message
	if fields := valid.FieldsOrNil(err); len(fields) > 0 {
		message = fields.Error()
	}
	c.view.ErrorPage(w, r, dto.ErrorPageData{
		PageData: c.baseData(r, "请求出错"),
		Status:   he.Status,
		Code:     he.Code,
		Message:  message,
		Hint:     hint,
	})
}

// noticeFromQuery 把创建成功后的跳转参数转换为页面提示文案。
func noticeFromQuery(r *http.Request) string {
	if r.URL.Query().Get("created") == "1" {
		return "用户创建成功。"
	}
	return ""
}

// orDefaultString 在值为空白时返回兜底值。
func orDefaultString(value, fallback string) string {
	if trimmed := strings.TrimSpace(value); trimmed != "" {
		return trimmed
	}
	return fallback
}

// layerDocs 返回首页展示的分层说明。
func layerDocs() []dto.LayerDoc {
	return []dto.LayerDoc{
		{Name: "Controller (C)", Package: "internal/controller", Duty: "解析请求、校验入参、调用 Service、选择 View 渲染，不含业务规则"},
		{Name: "View (V)", Package: "internal/view", Duty: "统一 JSON 响应包体与 html/template 页面渲染，集中处理转义与错误兜底"},
		{Name: "Model (M)", Package: "internal/model", Duty: "领域实体、值对象、状态机、领域错误与不变量校验"},
		{Name: "Service", Package: "internal/service", Duty: "业务用例编排：唯一性、状态流转、分页收敛、审计日志"},
		{Name: "Repository", Package: "internal/repository", Duty: "数据访问抽象与实现，当前为并发安全的内存实现"},
		{Name: "DTO", Package: "internal/dto", Duty: "HTTP 边界的数据契约：请求体、查询参数、响应体与视图模型"},
		{Name: "Middleware", Package: "internal/middleware", Duty: "请求 ID、访问日志、panic 恢复、CORS、安全响应头"},
		{Name: "Router", Package: "internal/router", Duty: "路由表装配、404 兜底与中间件编排"},
		{Name: "Config", Package: "internal/config", Duty: "环境变量驱动的强类型配置，启动期校验，非法即快速失败"},
		{Name: "App / cmd", Package: "internal/app · cmd/server", Duty: "依赖装配、HTTP Server 生命周期与优雅关闭"},
		{Name: "Pkg", Package: "pkg/*", Duty: "可跨项目复用的通用能力：httpx、valid、logx、uuid、buildinfo"},
	}
}

// endpointDocs 返回首页展示的接口清单。
func endpointDocs(prefix string) []dto.EndpointDoc {
	base := prefix + pathUsers
	return []dto.EndpointDoc{
		{Method: http.MethodGet, Path: "/healthz", Summary: "存活探针：进程可响应即 200，不检查外部依赖"},
		{Method: http.MethodGet, Path: "/readyz", Summary: "就绪探针：逐项执行依赖检查，任一失败返回 503"},
		{Method: http.MethodGet, Path: "/versionz", Summary: "返回构建版本、commit、Go 版本与平台信息"},
		{Method: http.MethodGet, Path: "/", Summary: "HTML 首页：架构说明、接口一览与实时统计"},
		{Method: http.MethodGet, Path: "/users", Summary: "HTML 用户列表页：支持筛选、排序与分页"},
		{Method: http.MethodPost, Path: "/users", Summary: "HTML 表单创建用户，成功后 303 跳转回列表页"},
		{Method: http.MethodGet, Path: base, Summary: "分页查询用户，支持 keyword / status / sort_by / order"},
		{Method: http.MethodPost, Path: base, Summary: "创建用户，成功返回 201 与 Location 头"},
		{Method: http.MethodGet, Path: base + "/{id}", Summary: "按 ID 查询用户，不存在返回 404"},
		{Method: http.MethodPut, Path: base + "/{id}", Summary: "部分更新用户字段（与 PATCH 等价）"},
		{Method: http.MethodPatch, Path: base + "/{id}", Summary: "部分更新用户字段，仅对显式提供的字段生效"},
		{Method: http.MethodPatch, Path: base + "/{id}/status", Summary: "变更用户状态，遵循状态机；disabled 为终态"},
		{Method: http.MethodDelete, Path: base + "/{id}", Summary: "删除用户，成功返回 204"},
	}
}

// curlHints 生成首页展示的 curl 速查命令，__PREFIX__ 会被替换为实际 API 前缀。
func curlHints(prefix string) []string {
	const raw = `# 0. 约定服务地址（按实际端口调整）
BASE=http://127.0.0.1:8080

# 1. 存活 / 就绪 / 版本探针
curl -s $BASE/healthz
curl -s $BASE/readyz
curl -s $BASE/versionz

# 2. 分页 + 过滤 + 排序
curl -s "$BASE__PREFIX__/users?page=1&page_size=5&keyword=a&status=active&sort_by=created_at&order=desc"

# 3. 创建用户（成功返回 201，响应头带 Location）
curl -s -i -X POST $BASE__PREFIX__/users -H 'Content-Type: application/json' -d '{"name":"李四","email":"lisi@example.com","status":"active"}'

# 4. 查询单个用户（把 <user-id> 换成上一步返回的 id）
curl -s $BASE__PREFIX__/users/<user-id>

# 5. 部分更新：仅提交需要修改的字段
curl -s -X PATCH $BASE__PREFIX__/users/<user-id> -H 'Content-Type: application/json' -d '{"name":"李四（已改名）"}'

# 6. 变更状态（disabled 为终态，再次流转会得到 409）
curl -s -X PATCH $BASE__PREFIX__/users/<user-id>/status -H 'Content-Type: application/json' -d '{"status":"inactive"}'

# 7. 删除用户（成功返回 204）
curl -s -i -X DELETE $BASE__PREFIX__/users/<user-id>

# 8. 复现 409 冲突：邮箱已存在
curl -s -X POST $BASE__PREFIX__/users -H 'Content-Type: application/json' -d '{"name":"重复邮箱","email":"alice@example.com"}'

# 9. 复现 400 校验失败：查看 errors 字段明细
curl -s -X POST $BASE__PREFIX__/users -H 'Content-Type: application/json' -d '{"name":"","email":"not-an-email"}'

# 10. 复现 404：不存在的资源
curl -s $BASE__PREFIX__/users/00000000-0000-4000-8000-000000000000`

	return strings.Split(strings.ReplaceAll(raw, "__PREFIX__", prefix), "\n")
}
