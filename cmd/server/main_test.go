package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/server/internal/config"
	"example.com/server/pkg/buildinfo"
)

// freePort 申请一个空闲端口后立刻释放，供集成测试使用。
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

func TestRunVersionFlagPrintsBuildInfo(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), []string{"-version"}, &stdout, &stderr); err != nil {
		t.Fatalf("run(-version) error = %v", err)
	}
	out := stdout.String()
	if !strings.HasPrefix(out, programName+" ") {
		t.Errorf("输出 = %q, want 以程序名开头", out)
	}
	if !strings.Contains(out, "version="+buildinfo.Version) {
		t.Errorf("输出未包含版本信息: %q", out)
	}
}

func TestRunHelpFlagIsNotAnError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), []string{"-h"}, &stdout, &stderr); err != nil {
		t.Fatalf("run(-h) error = %v", err)
	}
	out := stderr.String()
	for _, want := range []string{"用法: " + programName, "配置优先级", "-addr", "-log-format", "-no-seed", "示例:"} {
		if !strings.Contains(out, want) {
			t.Errorf("用法说明缺少 %q, 实际输出: %s", want, out)
		}
	}
}

func TestRunRejectsUnknownFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), []string{"-no-such-flag"}, &stdout, &stderr); err == nil {
		t.Error("未知 flag 应返回错误")
	}
}

func TestRunRejectsPositionalArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := run(t.Context(), []string{"extra", "args"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("位置参数应返回错误")
	}
	if !strings.Contains(err.Error(), "unexpected positional arguments") {
		t.Errorf("错误信息 = %q", err.Error())
	}
	if !strings.Contains(stderr.String(), "用法: ") {
		t.Errorf("应同时打印用法说明, 实际: %s", stderr.String())
	}
}

func TestRunRejectsInvalidEnvironment(t *testing.T) {
	t.Setenv("SERVER_PORT", "not-a-number")
	var stdout, stderr bytes.Buffer
	err := run(t.Context(), nil, &stdout, &stderr)
	if err == nil {
		t.Fatal("非法环境变量应导致启动失败")
	}
	if !strings.Contains(err.Error(), "SERVER_PORT") {
		t.Errorf("错误信息 = %q, want 指向 SERVER_PORT", err.Error())
	}
}

func TestFlagOverrides(t *testing.T) {
	tests := []struct {
		name    string
		addr    string
		env     string
		level   string
		format  string
		port    int
		noSeed  bool
		want    map[string]string
		wantErr bool
	}{
		{
			name: "无 flag 时不产生覆盖项",
			want: map[string]string{},
		},
		{
			name: "addr 拆分为 host 与 port",
			addr: "127.0.0.1:9090",
			want: map[string]string{"SERVER_HOST": "127.0.0.1", "SERVER_PORT": "9090"},
		},
		{
			name: "addr 只含端口时不覆盖 host",
			addr: ":9091",
			want: map[string]string{"SERVER_PORT": "9091"},
		},
		{
			name:    "addr 非法",
			addr:    "bogus",
			wantErr: true,
		},
		{
			name: "port flag 覆盖端口",
			port: 8081,
			want: map[string]string{"SERVER_PORT": "8081"},
		},
		{
			name: "非正端口被忽略",
			port: 0,
			want: map[string]string{},
		},
		{
			name:   "环境、日志与种子开关",
			env:    " production ",
			level:  " DEBUG ",
			format: " json ",
			noSeed: true,
			want: map[string]string{
				"APP_ENV":        "production",
				"LOG_LEVEL":      "DEBUG",
				"LOG_FORMAT":     "json",
				"SEED_DEMO_DATA": "false",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := flagOverrides(tt.addr, tt.env, tt.level, tt.format, tt.port, tt.noSeed)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("flagOverrides() = %v, want 错误", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("flagOverrides() error = %v", err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("覆盖项 = %v, want %v", got, tt.want)
			}
			for key, want := range tt.want {
				if got[key] != want {
					t.Errorf("%s = %q, want %q", key, got[key], want)
				}
			}
		})
	}
}

func TestOverrideLookupPriority(t *testing.T) {
	base := func(key string) (string, bool) {
		switch key {
		case "APP_ENV":
			return "development", true
		case "SERVER_PORT":
			return "8080", true
		default:
			return "", false
		}
	}
	lookup := overrideLookup(base, map[string]string{"APP_ENV": "production", "LOG_LEVEL": "  "})

	if value, ok := lookup("APP_ENV"); !ok || value != "production" {
		t.Errorf("APP_ENV = (%q, %v), want 覆盖值 production", value, ok)
	}
	if value, ok := lookup("SERVER_PORT"); !ok || value != "8080" {
		t.Errorf("SERVER_PORT = (%q, %v), want 兜底值 8080", value, ok)
	}
	// 空白覆盖项应被忽略，回退到 base。
	if _, ok := lookup("LOG_LEVEL"); ok {
		t.Error("空白覆盖项不应生效")
	}
	if _, ok := lookup("UNKNOWN_KEY"); ok {
		t.Error("未配置的键应返回 false")
	}
}

func TestOverrideLookupFallsBackToOSEnv(t *testing.T) {
	t.Setenv("APP_NAME", "from-env")
	lookup := overrideLookup(nil, map[string]string{"APP_ENV": "test"})
	if value, ok := lookup("APP_NAME"); !ok || value != "from-env" {
		t.Errorf("APP_NAME = (%q, %v), want from-env", value, ok)
	}
	if value, ok := lookup("APP_ENV"); !ok || value != "test" {
		t.Errorf("APP_ENV = (%q, %v), want test", value, ok)
	}
}

func TestDisplayHost(t *testing.T) {
	tests := map[string]string{
		"":                "localhost",
		"0.0.0.0":         "localhost",
		"::":              "localhost",
		"[::]":            "localhost",
		"*":               "localhost",
		"127.0.0.1":       "127.0.0.1",
		" example.local ": "example.local",
	}
	for in, want := range tests {
		if got := displayHost(in); got != want {
			t.Errorf("displayHost(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPrintBanner(t *testing.T) {
	cfg := config.Default()
	cfg.App.Name = "demo-app"
	cfg.App.Env = config.EnvDevelopment
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.Port = 8080
	cfg.API.Prefix = "/api/v1"

	var out bytes.Buffer
	printBanner(&out, cfg)
	text := out.String()
	for _, want := range []string{
		"demo-app", config.EnvDevelopment,
		"http://localhost:8080/",
		"http://localhost:8080/users",
		"http://localhost:8080/api/v1/users",
		"http://localhost:8080/healthz",
		"Ctrl+C",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("启动横幅缺少 %q, 实际输出: %s", want, text)
		}
	}
	if strings.Contains(text, "0.0.0.0") {
		t.Errorf("横幅不应展示通配监听地址: %s", text)
	}
}

func TestRunStartsServerAndStopsOnContextCancel(t *testing.T) {
	port := freePort(t)
	addr := "127.0.0.1:" + strconv.Itoa(port)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var stdout, stderr bytes.Buffer
	runErr := make(chan error, 1)
	go func() {
		runErr <- run(ctx, []string{"-addr", addr, "-log-level", "warn", "-log-format", "text"}, &stdout, &stderr)
	}()

	base := "http://" + addr
	client := &http.Client{Timeout: 3 * time.Second}
	waitForHealthz(t, client, base+"/healthz")

	resp, err := client.Get(base + "/api/v1/users")
	if err != nil {
		t.Fatalf("请求用户列表失败: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("状态码 = %d, want 200", resp.StatusCode)
	}
	if !strings.Contains(stdout.String(), "JSON API") {
		t.Errorf("非生产环境应打印启动横幅, 实际: %s", stdout.String())
	}

	cancel()
	select {
	case err := <-runErr:
		if err != nil {
			t.Fatalf("run() error = %v (stderr=%s)", err, stderr.String())
		}
	case <-time.After(15 * time.Second):
		t.Fatal("run 未在超时内优雅退出")
	}
}

func TestRunPropagatesListenFailure(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := run(t.Context(), []string{"-addr", "256.256.256.256:1"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("监听失败应返回错误")
	}
	if !strings.Contains(err.Error(), "listen") {
		t.Errorf("错误信息 = %q, want 含 listen", err.Error())
	}
}

// waitForHealthz 轮询直到存活探针可响应。
func waitForHealthz(t *testing.T, client *http.Client, url string) {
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
