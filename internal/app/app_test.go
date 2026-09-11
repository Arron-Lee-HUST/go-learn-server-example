package app

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/server/internal/config"
	"example.com/server/internal/dto"
	"example.com/server/internal/model"
	"example.com/server/internal/repository"
	"example.com/server/internal/service"
	"example.com/server/pkg/logx"
)

// newTestConfig 返回一份面向测试的配置。
func newTestConfig() *config.Config {
	cfg := config.Default()
	cfg.App.Env = config.EnvTest
	cfg.Server.Host = "127.0.0.1"
	return cfg
}

// freePort 向内核申请一个空闲端口后立刻释放，供 Run 的集成测试使用。
func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("当前环境无法监听本地端口，跳过集成测试: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatalf("释放端口失败: %v", err)
	}
	return port
}

// call 通过 httptest 直接调用装配好的处理器，无需真实监听。
func call(handler http.Handler, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestNewUsesDefaultsWhenArgumentsAreNil(t *testing.T) {
	// nil 日志器应回退到 slog.Default()；这里临时替换默认日志器以保持测试输出干净。
	prev := slog.Default()
	slog.SetDefault(logx.Nop())
	defer slog.SetDefault(prev)

	a, err := New(nil, nil)
	if err != nil {
		t.Fatalf("New(nil, nil) error = %v", err)
	}
	if a.Handler() == nil {
		t.Error("Handler() 不应为 nil")
	}
	if a.Config() == nil || a.Config().App.Env != config.EnvDevelopment {
		t.Errorf("Config() = %+v, want 默认配置", a.Config())
	}
	if a.Users() == nil {
		t.Error("Users() 不应为 nil")
	}
	if a.startedAt.IsZero() {
		t.Error("startedAt 应被初始化")
	}
}

func TestNewSeedsDemoDataByDefault(t *testing.T) {
	a, err := New(newTestConfig(), logx.Nop())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	page, err := a.Users().List(t.Context(), service.ListUsersQuery{Size: 100})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if page.Total != len(demoEntries) {
		t.Errorf("种子数据条数 = %d, want %d", page.Total, len(demoEntries))
	}
}

func TestNewRespectsSeedSwitch(t *testing.T) {
	cfg := newTestConfig()
	cfg.Seed.DemoData = false
	a, err := New(cfg, logx.Nop())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	page, err := a.Users().List(t.Context(), service.ListUsersQuery{Size: 10})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if page.Total != 0 {
		t.Errorf("关闭种子数据后仍有 %d 条记录", page.Total)
	}
}

func TestNewRejectsUnsupportedDriver(t *testing.T) {
	cfg := newTestConfig()
	cfg.Database.Driver = "postgres"
	cfg.Database.DSN = "postgres://localhost/db"

	// 配置校验在装配之前执行，因此非法驱动会被 Validate 拦下。
	_, err := New(cfg, logx.Nop())
	if err == nil {
		t.Fatal("不支持的驱动应返回错误")
	}
	if !strings.Contains(err.Error(), "DB_DRIVER") {
		t.Errorf("错误信息 = %q, want 指向 DB_DRIVER", err.Error())
	}
}

func TestNewRepositorySelectsDriver(t *testing.T) {
	repo, err := newRepository(newTestConfig())
	if err != nil || repo == nil {
		t.Fatalf("newRepository(memory) = (%v, %v), want 非 nil", repo, err)
	}
	if _, ok := repo.(*repository.MemoryUserRepository); !ok {
		t.Errorf("驱动 memory 应返回内存仓储, got %T", repo)
	}

	// 绕过配置校验直接调用时，未知驱动必须显式失败，而不是回退到内存实现。
	cfg := newTestConfig()
	cfg.Database.Driver = "postgres"
	if _, err := newRepository(cfg); err == nil {
		t.Fatal("未知驱动应返回错误")
	} else if !strings.Contains(err.Error(), "unsupported database driver") {
		t.Errorf("错误信息 = %q, want 含 unsupported database driver", err.Error())
	}
}

func TestNewRejectsInvalidConfig(t *testing.T) {
	cfg := newTestConfig()
	cfg.API.Prefix = "api/v1" // 缺少前导斜杠
	if _, err := New(cfg, logx.Nop()); err == nil {
		t.Fatal("非法配置应在启动期失败")
	} else if !strings.Contains(err.Error(), "invalid config") {
		t.Errorf("错误信息 = %q", err.Error())
	}
}

func TestHandlerServesSeededData(t *testing.T) {
	a, err := New(newTestConfig(), logx.Nop())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	handler := a.Handler()

	rec := call(handler, http.MethodGet, "/api/v1/users")
	if rec.Code != http.StatusOK {
		t.Fatalf("接口状态码 = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	var envelope dto.Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("响应体不是统一包体: %v", err)
	}
	raw, err := json.Marshal(envelope.Data)
	if err != nil {
		t.Fatalf("序列化 data 失败: %v", err)
	}
	var list dto.UserListResponse
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatalf("data 不是用户列表: %v", err)
	}
	if list.Total != len(demoEntries) {
		t.Errorf("Total = %d, want %d", list.Total, len(demoEntries))
	}

	if rec := call(handler, http.MethodGet, "/"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<!DOCTYPE html>") {
		t.Errorf("首页响应异常: code=%d", rec.Code)
	}
	if rec := call(handler, http.MethodGet, "/readyz"); rec.Code != http.StatusOK {
		t.Errorf("就绪探针状态码 = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestSeedDemoDataIsIdempotent(t *testing.T) {
	repo := repository.NewMemoryUserRepository()
	ctx := t.Context()
	now := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)

	inserted, err := seedDemoData(ctx, repo, logx.Nop(), now)
	if err != nil {
		t.Fatalf("首次 seed error = %v", err)
	}
	if inserted != len(demoEntries) {
		t.Errorf("首次插入 = %d, want %d", inserted, len(demoEntries))
	}

	inserted, err = seedDemoData(ctx, repo, logx.Nop(), now)
	if err != nil {
		t.Fatalf("重复 seed error = %v", err)
	}
	if inserted != 0 {
		t.Errorf("重复插入 = %d, want 0（邮箱冲突应被跳过）", inserted)
	}

	count, err := repo.Count(ctx)
	if err != nil || count != len(demoEntries) {
		t.Errorf("Count() = (%d, %v), want (%d, nil)", count, err, len(demoEntries))
	}
}

func TestSeedDemoDataRequiresRepository(t *testing.T) {
	if _, err := seedDemoData(t.Context(), nil, logx.Nop(), time.Now()); err == nil {
		t.Error("缺少仓储时应返回错误")
	}
}

func TestSeedDemoDataUsesNilLoggerSafely(t *testing.T) {
	repo := repository.NewMemoryUserRepository()
	inserted, err := seedDemoData(t.Context(), repo, nil, time.Now())
	if err != nil {
		t.Fatalf("seedDemoData() error = %v", err)
	}
	if inserted != len(demoEntries) {
		t.Errorf("插入 = %d, want %d", inserted, len(demoEntries))
	}
}

func TestSeedDemoDataProducesValidUsers(t *testing.T) {
	repo := repository.NewMemoryUserRepository()
	now := time.Now().UTC()
	if _, err := seedDemoData(t.Context(), repo, logx.Nop(), now); err != nil {
		t.Fatalf("seedDemoData() error = %v", err)
	}
	page, err := repo.List(t.Context(), repository.UserListFilter{Page: 1, Size: 100})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	for _, user := range page.Items {
		if err := user.Validate(); err != nil {
			t.Errorf("种子用户 %+v 不合法: %v", user, err)
		}
		if user.CreatedAt.After(now) {
			t.Errorf("创建时间 %v 晚于基准时间 %v", user.CreatedAt, now)
		}
	}
	// 演示数据应覆盖多种状态，便于直接观察筛选与状态机效果。
	seen := make(map[model.UserStatus]bool, len(page.Items))
	for _, user := range page.Items {
		seen[user.Status] = true
	}
	if !seen[model.UserStatusActive] || !seen[model.UserStatusInactive] || !seen[model.UserStatusDisabled] {
		t.Errorf("演示数据未覆盖全部状态: %v", seen)
	}
}

func TestNewServerAppliesConfiguredTimeouts(t *testing.T) {
	cfg := newTestConfig()
	cfg.Server.Port = 9090
	cfg.Server.ReadTimeout = 20 * time.Second
	cfg.Server.WriteTimeout = 30 * time.Second
	cfg.Server.IdleTimeout = 90 * time.Second

	a, err := New(cfg, logx.Nop())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	srv := a.NewServer()

	if srv.Addr != "127.0.0.1:9090" {
		t.Errorf("Addr = %q, want 127.0.0.1:9090", srv.Addr)
	}
	if srv.ReadTimeout != 20*time.Second || srv.WriteTimeout != 30*time.Second || srv.IdleTimeout != 90*time.Second {
		t.Errorf("超时 = (%v, %v, %v), want 配置值", srv.ReadTimeout, srv.WriteTimeout, srv.IdleTimeout)
	}
	// ReadHeaderTimeout 必须显式设置以缓解 Slowloris，且不超过 ReadTimeout。
	if srv.ReadHeaderTimeout != 5*time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want 5s", srv.ReadHeaderTimeout)
	}
	if srv.MaxHeaderBytes != 1<<20 {
		t.Errorf("MaxHeaderBytes = %d, want %d", srv.MaxHeaderBytes, 1<<20)
	}
	if srv.Handler == nil || srv.ErrorLog == nil {
		t.Error("Handler 与 ErrorLog 都不应为 nil")
	}
}

func TestNewServerClampsReadHeaderTimeout(t *testing.T) {
	cfg := newTestConfig()
	cfg.Server.ReadTimeout = time.Second
	a, err := New(cfg, logx.Nop())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if got := a.NewServer().ReadHeaderTimeout; got != time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want 被收敛到 ReadTimeout(1s)", got)
	}
}

func TestShutdownRejectsNilServer(t *testing.T) {
	a, err := New(newTestConfig(), logx.Nop())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := a.Shutdown(t.Context(), nil); err == nil {
		t.Error("Shutdown(nil) 应返回错误")
	}
}

func TestShutdownOnIdleServerSucceeds(t *testing.T) {
	a, err := New(newTestConfig(), logx.Nop())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	srv := a.NewServer()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := a.Shutdown(ctx, srv); err != nil {
		t.Errorf("未开始监听的服务器关闭应成功: %v", err)
	}
}

func TestWarnRiskySettingsInProduction(t *testing.T) {
	buf := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	cfg := config.Default()
	cfg.App.Env = config.EnvProduction
	cfg.App.Debug = true
	cfg.Log.Level = "debug"
	cfg.Seed.DemoData = true
	cfg.CORS.AllowedOrigins = []string{"*"}
	cfg.CORS.AllowCredentials = false

	if _, err := New(cfg, log); err != nil {
		t.Fatalf("New() error = %v", err)
	}
	out := buf.String()
	for _, want := range []string{"APP_DEBUG", "LOG_LEVEL=debug", "CORS_ALLOWED_ORIGINS", "SEED_DEMO_DATA"} {
		if !strings.Contains(out, want) {
			t.Errorf("生产环境告警缺少 %q, 实际日志: %s", want, out)
		}
	}
}

func TestWarnRiskySettingsSilentOutsideProduction(t *testing.T) {
	buf := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	cfg := newTestConfig()
	cfg.App.Debug = true
	cfg.Log.Level = "debug"
	cfg.Seed.DemoData = true

	if _, err := New(cfg, log); err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if strings.Contains(buf.String(), "level=WARN") {
		t.Errorf("非生产环境不应告警, 实际日志: %s", buf.String())
	}
}

func TestReadinessChecksCoverRepositoryAndConfig(t *testing.T) {
	a, err := New(newTestConfig(), logx.Nop())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	checks := a.readinessChecks()
	if len(checks) != 2 {
		t.Fatalf("就绪检查数量 = %d, want 2", len(checks))
	}
	names := make([]string, 0, len(checks))
	for _, check := range checks {
		names = append(names, check.Name)
		if err := check.Fn(t.Context()); err != nil {
			t.Errorf("检查 %s 失败: %v", check.Name, err)
		}
	}
	if strings.Join(names, ",") != "repository,config" {
		t.Errorf("检查项 = %v, want [repository config]", names)
	}
}

func TestRunServesTrafficAndShutsDownGracefully(t *testing.T) {
	port := freePort(t)
	cfg := newTestConfig()
	cfg.Server.Port = port
	cfg.Server.ShutdownTimeout = 5 * time.Second

	a, err := New(cfg, logx.Nop())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runErr := make(chan error, 1)
	go func() { runErr <- a.Run(ctx) }()

	base := "http://127.0.0.1:" + strconv.Itoa(port)
	client := &http.Client{Timeout: 3 * time.Second}
	waitForServer(t, client, base+"/healthz")

	resp, err := client.Get(base + "/api/v1/users")
	if err != nil {
		t.Fatalf("请求用户列表失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("状态码 = %d, want 200", resp.StatusCode)
	}
	if got := resp.Header.Get("X-Request-ID"); got == "" {
		t.Error("响应缺少 X-Request-ID")
	}
	var envelope dto.Envelope
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		t.Fatalf("响应体不是统一包体: %v", err)
	}
	if envelope.Code != 0 {
		t.Errorf("code = %d, want 0", envelope.Code)
	}

	cancel()
	select {
	case err := <-runErr:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("Run 未在超时内优雅退出")
	}

	// 关闭后端口不应再接受连接。
	if _, err := client.Get(base + "/healthz"); err == nil {
		t.Error("服务关闭后仍可访问")
	}
}

func TestRunReturnsListenError(t *testing.T) {
	cfg := newTestConfig()
	cfg.Server.Host = "256.256.256.256" // 非法地址，监听必然失败
	cfg.Server.Port = 1

	a, err := New(cfg, logx.Nop())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err = a.Run(ctx)
	if err == nil {
		t.Fatal("监听失败时 Run 应返回错误")
	}
	if !strings.Contains(err.Error(), "listen") {
		t.Errorf("错误信息 = %q, want 含 listen", err.Error())
	}
}

// waitForServer 轮询直到服务可响应，最长等待 5 秒。
func waitForServer(t *testing.T, client *http.Client, url string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Get(url)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("服务未在 5 秒内就绪: %s", url)
}
