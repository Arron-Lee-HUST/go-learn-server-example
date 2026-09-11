package controller

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/server/internal/dto"
	"example.com/server/pkg/buildinfo"
	"example.com/server/pkg/logx"
)

// newHealthMux 注册健康检查控制器并返回可调用的处理器。
func newHealthMux(t *testing.T, startedAt time.Time, checks ...NamedCheck) http.Handler {
	t.Helper()
	c := NewHealthController(newTestView(t), logx.Nop(), startedAt, checks...)
	mux := http.NewServeMux()
	c.Register(mux)
	return mux
}

func TestLiveProbeDoesNotCheckDependencies(t *testing.T) {
	// 存活探针即使依赖全部失败也必须返回 200，否则会触发无意义的容器重启。
	failing := NamedCheck{Name: "db", Fn: func(context.Context) error { return errBoom }}
	handler := newHealthMux(t, time.Now().Add(-2*time.Minute-30*time.Second), failing)

	rec := do(t, handler, http.MethodGet, "/healthz", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}

	var body dto.HealthResponse
	decode(t, rec, &body)
	if body.Status != dto.StatusOK {
		t.Errorf("status = %q, want ok", body.Status)
	}
	if body.Uptime != "2m30s" {
		t.Errorf("uptime = %q, want 2m30s", body.Uptime)
	}
	if body.Version != buildinfo.Version {
		t.Errorf("version = %q, want %q", body.Version, buildinfo.Version)
	}
	if body.GoVersion == "" || body.Platform == "" {
		t.Errorf("构建信息不完整: %+v", body)
	}
	if len(body.Checks) != 0 {
		t.Errorf("存活探针不应执行依赖检查: %+v", body.Checks)
	}
}

func TestReadyProbeAggregatesChecks(t *testing.T) {
	var seenDeadline bool
	checks := []NamedCheck{
		{Name: "repository", Fn: func(ctx context.Context) error {
			_, seenDeadline = ctx.Deadline()
			return nil
		}},
		{Name: "broken", Fn: func(context.Context) error { return errors.New("dial refused") }},
		{Name: "unimplemented"},
	}
	handler := newHealthMux(t, time.Now(), checks...)

	rec := do(t, handler, http.MethodGet, "/readyz", "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("状态码 = %d, want 503 (body=%s)", rec.Code, rec.Body.String())
	}
	if !seenDeadline {
		t.Error("就绪检查应带上超时上下文")
	}

	var body dto.HealthResponse
	decode(t, rec, &body)
	if body.Status != dto.StatusFail {
		t.Errorf("status = %q, want fail", body.Status)
	}
	if len(body.Checks) != 3 {
		t.Fatalf("checks 长度 = %d, want 3", len(body.Checks))
	}
	if body.Checks[0].Status != dto.StatusOK {
		t.Errorf("checks[0] = %+v, want ok", body.Checks[0])
	}
	if body.Checks[1].Status != dto.StatusFail || !strings.Contains(body.Checks[1].Message, "dial refused") {
		t.Errorf("checks[1] = %+v, want fail 且携带原因", body.Checks[1])
	}
	if body.Checks[2].Message != "check not implemented" {
		t.Errorf("checks[2] = %+v, want 未实现提示", body.Checks[2])
	}
}

func TestReadyProbePassesWhenAllChecksSucceed(t *testing.T) {
	checks := []NamedCheck{
		{Name: "repository", Fn: func(context.Context) error { return nil }},
		{Name: "config", Fn: func(context.Context) error { return nil }},
	}
	rec := do(t, newHealthMux(t, time.Now(), checks...), http.MethodGet, "/readyz", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	var body dto.HealthResponse
	decode(t, rec, &body)
	if body.Status != dto.StatusOK || len(body.Checks) != 2 {
		t.Errorf("响应 = %+v, want status=ok 且 2 项检查", body)
	}
}

func TestReadyProbeWithoutChecksIsHealthy(t *testing.T) {
	rec := do(t, newHealthMux(t, time.Now()), http.MethodGet, "/readyz", "")
	if rec.Code != http.StatusOK {
		t.Errorf("状态码 = %d, want 200", rec.Code)
	}
	var body dto.HealthResponse
	decode(t, rec, &body)
	if body.Status != dto.StatusOK {
		t.Errorf("status = %q, want ok", body.Status)
	}
}

func TestVersionProbeReturnsBuildInfo(t *testing.T) {
	rec := do(t, newHealthMux(t, time.Now()), http.MethodGet, "/versionz", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 = %d, want 200", rec.Code)
	}
	var info buildinfo.Info
	decode(t, rec, &info)
	if info.Version != buildinfo.Version || info.Commit != buildinfo.Commit {
		t.Errorf("构建信息 = %+v", info)
	}
	if !strings.HasPrefix(info.GoVersion, "go") {
		t.Errorf("go_version = %q, want 以 go 开头", info.GoVersion)
	}
	if !strings.Contains(info.Platform, "/") {
		t.Errorf("platform = %q, want 形如 os/arch", info.Platform)
	}
}

func TestProbeRoutesRejectWrongMethod(t *testing.T) {
	handler := newHealthMux(t, time.Now())
	for _, path := range []string{"/healthz", "/readyz", "/versionz"} {
		rec := do(t, handler, http.MethodPost, path, "")
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s 状态码 = %d, want 405", path, rec.Code)
		}
	}
}

func TestNewHealthControllerRequiresView(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered == nil {
			t.Error("缺少 view 时应 panic 以在启动期暴露装配错误")
		}
	}()
	NewHealthController(nil, logx.Nop(), time.Now())
}

func TestNewHealthControllerAppliesDefaults(t *testing.T) {
	c := NewHealthController(newTestView(t), nil, time.Time{})
	if c.log == nil {
		t.Error("nil 日志器应回退到 slog.Default()")
	}
	if c.startedAt.IsZero() {
		t.Error("零值 startedAt 应回退到当前时间")
	}
	if c.timeout != defaultCheckTimeout {
		t.Errorf("检查超时 = %v, want %v", c.timeout, defaultCheckTimeout)
	}
}
