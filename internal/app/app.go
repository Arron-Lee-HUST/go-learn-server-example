// Package app 负责依赖装配（composition root）与 HTTP 服务的生命周期管理。
//
// 全部依赖在此处以显式构造函数注入，不使用全局变量与包级 init，
// 因此可以在测试中用任意替身重新装配出一个完整的 App。
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"example.com/server/internal/config"
	"example.com/server/internal/controller"
	"example.com/server/internal/repository"
	"example.com/server/internal/router"
	"example.com/server/internal/service"
	"example.com/server/internal/view"
	"example.com/server/pkg/buildinfo"
)

// 服务端硬性防护参数。
const (
	// readHeaderTimeout 是读取请求头的独立上限，用于缓解 Slowloris 类慢速攻击。
	readHeaderTimeout = 5 * time.Second
	// maxHeaderBytes 限制请求头总大小。
	maxHeaderBytes = 1 << 20
)

// App 是装配完成、可对外提供服务的应用实例。
type App struct {
	cfg       *config.Config
	log       *slog.Logger
	handler   http.Handler
	users     service.UserService
	repo      repository.UserRepository
	renderer  *view.View
	startedAt time.Time
}

// New 按「配置 -> 视图 -> 仓储 -> 服务 -> 路由」的顺序装配应用。
//
// 任何一步失败都会立即返回错误，由 main 决定退出码；启动期快速失败
// 优于运行期在第一个请求上崩溃。
func New(cfg *config.Config, log *slog.Logger) (*App, error) {
	if cfg == nil {
		cfg = config.Default()
	}
	if log == nil {
		log = slog.Default()
	}
	// 启动期立即校验配置：非法配置直接失败，而不是等到第一个请求才暴露问题。
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("app: invalid config: %w", err)
	}

	renderer, err := view.New(log)
	if err != nil {
		return nil, fmt.Errorf("app: init view: %w", err)
	}

	repo, err := newRepository(cfg)
	if err != nil {
		return nil, err
	}

	users, err := service.NewUserService(repo,
		service.WithLogger(log),
		service.WithPaging(cfg.API.DefaultPageSize, cfg.API.MaxPageSize),
	)
	if err != nil {
		return nil, fmt.Errorf("app: init user service: %w", err)
	}

	a := &App{
		cfg:       cfg,
		log:       log,
		users:     users,
		repo:      repo,
		renderer:  renderer,
		startedAt: time.Now(),
	}

	if cfg.Seed.DemoData {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := seedDemoData(ctx, repo, log, a.startedAt); err != nil {
			return nil, fmt.Errorf("app: seed demo data: %w", err)
		}
	}

	handler, err := router.New(router.Deps{
		Config:    cfg,
		Log:       log,
		View:      renderer,
		Users:     users,
		Readiness: a.readinessChecks(),
		StartedAt: a.startedAt,
	})
	if err != nil {
		return nil, fmt.Errorf("app: build router: %w", err)
	}
	a.handler = handler

	a.warnRiskySettings()
	return a, nil
}

// newRepository 按配置选择数据源实现。新增驱动时只需在此处补一个 case。
func newRepository(cfg *config.Config) (repository.UserRepository, error) {
	switch cfg.Database.Driver {
	case config.DriverMemory:
		return repository.NewMemoryUserRepository(), nil
	default:
		return nil, fmt.Errorf("app: unsupported database driver %q (supported: %s)",
			cfg.Database.Driver, config.DriverMemory)
	}
}

// Handler 返回装配完成的 HTTP 处理器，可直接交给 httptest 使用。
func (a *App) Handler() http.Handler { return a.handler }

// Config 返回当前生效的配置。
func (a *App) Config() *config.Config { return a.cfg }

// Users 返回用户服务，便于在测试或扩展中直接调用业务用例。
func (a *App) Users() service.UserService { return a.users }

// NewServer 构造带完整超时防护的 http.Server。
//
// 所有超时都必须显式设置：net/http 的默认值是 0（永不超时），
// 在生产环境中会让慢连接或恶意客户端无限占用 goroutine 与文件描述符。
func (a *App) NewServer() *http.Server {
	return &http.Server{
		Addr:              a.cfg.Server.Addr(),
		Handler:           a.handler,
		ReadTimeout:       a.cfg.Server.ReadTimeout,
		ReadHeaderTimeout: min(readHeaderTimeout, a.cfg.Server.ReadTimeout),
		WriteTimeout:      a.cfg.Server.WriteTimeout,
		IdleTimeout:       a.cfg.Server.IdleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		// 把 net/http 自身的错误（如监听失败、连接异常）也接入结构化日志。
		ErrorLog: slog.NewLogLogger(a.log.Handler(), slog.LevelError),
	}
}

// Run 启动 HTTP 服务并阻塞，直到 ctx 被取消或监听失败。
//
// ctx 取消时执行优雅关闭：停止接受新连接，等待在途请求处理完毕，
// 超过 SERVER_SHUTDOWN_TIMEOUT 后才强制关闭，从而避免请求被拦腰截断。
func (a *App) Run(ctx context.Context) error {
	srv := a.NewServer()

	serveErr := make(chan error, 1)
	go func() {
		a.log.Info("http server listening",
			"addr", srv.Addr,
			"env", a.cfg.App.Env,
			"api_prefix", a.cfg.API.Prefix,
			"build", buildinfo.Get(),
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- fmt.Errorf("app: listen: %w", err)
			return
		}
		serveErr <- nil
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}

	a.log.Info("shutdown signal received, draining connections",
		"timeout", a.cfg.Server.ShutdownTimeout.String())

	// ctx 此时已被取消，不能直接用它派生关闭超时，因此先剥离取消信号。
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), a.cfg.Server.ShutdownTimeout)
	defer cancel()

	if err := a.Shutdown(shutdownCtx, srv); err != nil {
		return err
	}
	<-serveErr // 等待监听 goroutine 退出，确保日志全部落盘
	a.log.Info("server stopped gracefully")
	return nil
}

// Shutdown 优雅关闭服务；超时后强制关闭并返回错误。
func (a *App) Shutdown(ctx context.Context, srv *http.Server) error {
	if srv == nil {
		return errors.New("app: server is required")
	}
	if err := srv.Shutdown(ctx); err != nil {
		a.log.Warn("graceful shutdown failed, closing forcefully", "error", err)
		if closeErr := srv.Close(); closeErr != nil {
			a.log.Error("force close failed", "error", closeErr)
		}
		return fmt.Errorf("app: shutdown: %w", err)
	}
	return nil
}

// readinessChecks 返回就绪探针要执行的依赖检查。
func (a *App) readinessChecks() []controller.NamedCheck {
	return []controller.NamedCheck{
		{
			Name: "repository",
			Fn: func(ctx context.Context) error {
				if _, err := a.repo.Count(ctx); err != nil {
					return fmt.Errorf("count users: %w", err)
				}
				return nil
			},
		},
		{
			Name: "config",
			Fn: func(context.Context) error {
				return a.cfg.Validate()
			},
		},
	}
}

// warnRiskySettings 在生产环境下对高风险配置发出告警。
//
// 这些组合不会阻止启动（可能是有意为之），但必须在日志中留下明确记录。
func (a *App) warnRiskySettings() {
	if !a.cfg.IsProduction() {
		return
	}
	if a.cfg.App.Debug {
		a.log.Warn("APP_DEBUG is enabled in production; disable it to avoid leaking internals")
	}
	if a.cfg.Log.Level == "debug" {
		a.log.Warn("LOG_LEVEL=debug in production may leak sensitive data and inflate log volume")
	}
	for _, origin := range a.cfg.CORS.AllowedOrigins {
		if origin == "*" {
			a.log.Warn("CORS_ALLOWED_ORIGINS contains *; restrict it to known origins in production")
			break
		}
	}
	if a.cfg.Seed.DemoData {
		a.log.Warn("SEED_DEMO_DATA is enabled in production; disable it to avoid shipping demo records")
	}
}
