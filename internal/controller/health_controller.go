package controller

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"example.com/server/internal/dto"
	"example.com/server/internal/view"
	"example.com/server/pkg/buildinfo"
)

// 探针路由与健康检查默认超时。
const (
	pathLive    = "/healthz"
	pathReady   = "/readyz"
	pathVersion = "/versionz"

	defaultCheckTimeout = 2 * time.Second
)

// Check 是一项就绪检查，返回 nil 表示依赖可用。
type Check func(ctx context.Context) error

// NamedCheck 是给检查命名后的组合，名称会出现在探针响应中。
type NamedCheck struct {
	Name string
	Fn   Check
}

// HealthController 提供 Kubernetes 风格的存活、就绪与版本探针。
type HealthController struct {
	view      *view.View
	log       *slog.Logger
	checks    []NamedCheck
	info      buildinfo.Info
	startedAt time.Time
	timeout   time.Duration
}

var _ Registrar = (*HealthController)(nil)

// NewHealthController 构造健康检查控制器。startedAt 为零值时使用当前时间。
func NewHealthController(v *view.View, log *slog.Logger, startedAt time.Time, checks ...NamedCheck) *HealthController {
	if v == nil {
		panic("controller: view is required for HealthController")
	}
	if log == nil {
		log = slog.Default()
	}
	if startedAt.IsZero() {
		startedAt = time.Now()
	}
	return &HealthController{
		view:      v,
		log:       log,
		checks:    checks,
		info:      buildinfo.Get(),
		startedAt: startedAt,
		timeout:   defaultCheckTimeout,
	}
}

// Register 注册探针路由。探针不挂在 API 前缀下，方便负载均衡器与编排系统直接访问。
func (c *HealthController) Register(mux *http.ServeMux) {
	if mux == nil {
		return
	}
	mux.HandleFunc(http.MethodGet+" "+pathLive, c.handleLive)
	mux.HandleFunc(http.MethodGet+" "+pathReady, c.handleReady)
	mux.HandleFunc(http.MethodGet+" "+pathVersion, c.handleVersion)
}

// handleLive 是存活探针：只要进程还能处理请求就返回 200，不检查任何依赖。
//
// 这里刻意保持「无依赖」——存活探针失败会导致容器被重启，
// 若把外部依赖纳入判断，依赖抖动就会引发无意义的重启风暴。
func (c *HealthController) handleLive(w http.ResponseWriter, _ *http.Request) {
	c.view.JSON(w, http.StatusOK, c.response(dto.StatusOK, nil))
}

// handleVersion 返回构建信息，便于确认线上运行的是哪个版本。
func (c *HealthController) handleVersion(w http.ResponseWriter, _ *http.Request) {
	c.view.JSON(w, http.StatusOK, c.info)
}

// handleReady 是就绪探针：逐项执行依赖检查，任一失败即返回 503，
// 编排系统会据此把实例从流量池中摘除而不重启它。
func (c *HealthController) handleReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), c.timeout)
	defer cancel()

	items := make([]dto.CheckItem, 0, len(c.checks))
	healthy := true
	for _, check := range c.checks {
		item := dto.CheckItem{Name: check.Name, Status: dto.StatusOK}
		if check.Fn == nil {
			item.Status = dto.StatusFail
			item.Message = "check not implemented"
		} else if err := check.Fn(ctx); err != nil {
			item.Status = dto.StatusFail
			item.Message = err.Error()
			c.log.ErrorContext(r.Context(), "readiness check failed",
				"check", check.Name, "error", err)
		}
		if item.Status != dto.StatusOK {
			healthy = false
		}
		items = append(items, item)
	}

	status := http.StatusOK
	state := dto.StatusOK
	if !healthy {
		status = http.StatusServiceUnavailable
		state = dto.StatusFail
	}
	c.view.JSON(w, status, c.response(state, items))
}

// response 组装探针响应体。
func (c *HealthController) response(state string, checks []dto.CheckItem) dto.HealthResponse {
	return dto.HealthResponse{
		Status:    state,
		Version:   c.info.Version,
		Commit:    c.info.Commit,
		Date:      c.info.Date,
		GoVersion: c.info.GoVersion,
		Platform:  c.info.Platform,
		Uptime:    time.Since(c.startedAt).Truncate(time.Second).String(),
		Checks:    checks,
	}
}
