// Package router 负责装配路由表与中间件链，是 HTTP 层的组装点。
//
// 这里只做「连线」，不含任何业务逻辑：控制器各自通过 Registrar 注册自己的路由，
// router 决定它们的注册顺序与中间件的包裹顺序。
package router

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"example.com/server/internal/config"
	"example.com/server/internal/controller"
	"example.com/server/internal/middleware"
	"example.com/server/internal/service"
	"example.com/server/internal/view"
)

// skipLogPaths 是不记录访问日志的路径，避免高频探针淹没真实流量。
var skipLogPaths = []string{"/healthz", "/readyz", "/favicon.ico"}

// Deps 是构建路由所需的全部依赖，由 app 层一次性装配后注入。
type Deps struct {
	Config    *config.Config
	Log       *slog.Logger
	View      *view.View
	Users     service.UserService
	Readiness []controller.NamedCheck
	StartedAt time.Time
}

// New 构建完整的 HTTP 处理器：注册控制器路由 -> 包装 404 兜底 -> 应用中间件链。
func New(deps Deps) (http.Handler, error) {
	if deps.Config == nil {
		return nil, errors.New("router: config is required")
	}
	if deps.View == nil {
		return nil, errors.New("router: view is required")
	}
	if deps.Users == nil {
		return nil, errors.New("router: user service is required")
	}
	log := deps.Log
	if log == nil {
		log = slog.Default()
	}

	mux := http.NewServeMux()

	health := controller.NewHealthController(deps.View, log, deps.StartedAt, deps.Readiness...)

	// 分页默认值与上限由 service 统一持有（见 app.New 中的 service.WithPaging），
	// controller 只做协议转换，不重复保存一份业务策略。
	userController, err := controller.NewUserController(deps.Users, deps.View, log,
		controller.WithAPIPrefix(deps.Config.API.Prefix),
		controller.WithMaxBodyBytes(deps.Config.API.MaxBodyBytes),
	)
	if err != nil {
		return nil, fmt.Errorf("router: build user controller: %w", err)
	}

	pageController, err := controller.NewPageController(deps.Users, deps.View, log,
		controller.PageOptions{
			AppName:   deps.Config.App.Name,
			Env:       deps.Config.App.Env,
			APIPrefix: deps.Config.API.Prefix,
			Driver:    deps.Config.Database.Driver,
		},
		deps.StartedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("router: build page controller: %w", err)
	}

	// 注册顺序：更具体的路由（页面）先注册，接口路由随后；
	// Go 1.22 的 ServeMux 按模式特异性而非注册顺序匹配，因此顺序不影响正确性。
	for _, registrar := range []controller.Registrar{health, pageController, userController} {
		registrar.Register(mux)
	}

	handler := middleware.Chain(
		withNotFoundFallback(mux, pageController.NotFound),
		middleware.RequestID(middleware.HeaderRequestID),
		middleware.Recovery(log, deps.View.Failure),
		middleware.Logging(log, skipLogPaths...),
		middleware.CORS(corsOptions(deps.Config.CORS)),
		middleware.SecurityHeaders(middleware.DefaultSecurityOptions()),
	)
	return handler, nil
}

// corsOptions 把配置层的 CORS 参数翻译为中间件选项，避免 middleware 反向依赖 config。
func corsOptions(cfg config.CORS) middleware.CORSOptions {
	return middleware.CORSOptions{
		AllowedOrigins:   cfg.AllowedOrigins,
		AllowedMethods:   cfg.AllowedMethods,
		AllowedHeaders:   cfg.AllowedHeaders,
		AllowCredentials: cfg.AllowCredentials,
		MaxAge:           cfg.MaxAge,
	}
}

// withNotFoundFallback 在 mux 未匹配到任何路由时，用与请求类型一致的响应替代
// net/http 的纯文本 404：API 路径返回统一 JSON 包体，页面路径返回 HTML 错误页。
//
// 通过 ServeMux.Handler 预判是否命中路由，从而在写出任何字节之前接管响应，
// 避免了「先写默认 404 再想改写状态码」的不可能任务。
//
// 注意 pattern 为空有两种含义：路径完全未注册（应渲染自定义 404），
// 以及路径已注册但方法不匹配（应保留 ServeMux 的 405 与 Allow 头）。
// 二者无法只靠 pattern 区分，因此用丢弃式探针问一次 ServeMux 的真实意图。
func withNotFoundFallback(mux *http.ServeMux, notFound http.HandlerFunc) http.Handler {
	if notFound == nil {
		return mux
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler, pattern := mux.Handler(r)
		switch {
		case pattern != "":
			mux.ServeHTTP(w, r)
		case probeStatus(handler, r) == http.StatusMethodNotAllowed:
			mux.ServeHTTP(w, r)
		default:
			notFound(w, r)
		}
	})
}

// probeStatus 在丢弃全部输出的前提下执行 handler，仅用于探明它打算写出的状态码。
func probeStatus(handler http.Handler, r *http.Request) int {
	if handler == nil {
		return 0
	}
	probe := &discardResponseWriter{header: make(http.Header, 4)}
	handler.ServeHTTP(probe, r)
	return probe.status
}

// discardResponseWriter 是一个只记录状态码、丢弃响应体的 ResponseWriter。
type discardResponseWriter struct {
	header http.Header
	status int
}

func (d *discardResponseWriter) Header() http.Header { return d.header }

func (d *discardResponseWriter) Write(b []byte) (int, error) { return len(b), nil }

func (d *discardResponseWriter) WriteHeader(status int) {
	if d.status == 0 {
		d.status = status
	}
}
