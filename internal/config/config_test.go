package config

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// envOf 构造一个基于 map 的 LookupFunc，用于在测试中注入伪造环境。
func envOf(m map[string]string) LookupFunc {
	return func(key string) (string, bool) {
		v, ok := m[key]
		return v, ok
	}
}

func TestDefaultIsValid(t *testing.T) {
	cfg := Default()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Default() 应当是合法配置，实际错误: %v", err)
	}
	if got := cfg.Server.Addr(); got != "0.0.0.0:8080" {
		t.Errorf("Addr() = %q, want 0.0.0.0:8080", got)
	}
	if !cfg.IsDevelopment() || cfg.IsProduction() {
		t.Error("默认环境应为 development")
	}
	if cfg.API.Prefix != "/api/v1" {
		t.Errorf("默认 API 前缀 = %q", cfg.API.Prefix)
	}
	if cfg.Server.ReadTimeout <= 0 || cfg.Server.ShutdownTimeout <= 0 {
		t.Error("所有超时必须显式设置为正值，net/http 默认 0 表示永不超时")
	}
}

func TestLoadAppliesEnvOverrides(t *testing.T) {
	cfg, err := Load(envOf(map[string]string{
		"APP_NAME":               "svc",
		"APP_ENV":                "Production",
		"APP_DEBUG":              "false",
		"SERVER_HOST":            "127.0.0.1",
		"SERVER_PORT":            "9090",
		"SERVER_READ_TIMEOUT":    "3s",
		"SERVER_WRITE_TIMEOUT":   "30", // 纯数字按秒解释
		"LOG_LEVEL":              "DEBUG",
		"LOG_FORMAT":             "JSON",
		"LOG_ADD_SOURCE":         "true",
		"CORS_ALLOWED_ORIGINS":   "https://a.example.com, https://b.example.com ,https://a.example.com",
		"CORS_ALLOWED_METHODS":   "get,post,get",
		"CORS_ALLOWED_HEADERS":   "content-type,authorization",
		"CORS_ALLOW_CREDENTIALS": "true",
		"CORS_MAX_AGE":           "1h",
		"API_PREFIX":             "api/v2/",
		"API_MAX_BODY_BYTES":     "2048",
		"API_DEFAULT_PAGE_SIZE":  "10",
		"API_MAX_PAGE_SIZE":      "50",
		"DB_DRIVER":              "MEMORY",
		"DB_DSN":                 "  ",
		"SEED_DEMO_DATA":         "false",
	}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.App.Name != "svc" || cfg.App.Env != EnvProduction || cfg.App.Debug {
		t.Errorf("App = %+v", cfg.App)
	}
	if !cfg.IsProduction() {
		t.Error("IsProduction() 应为 true")
	}
	if cfg.Server.Port != 9090 || cfg.Server.Host != "127.0.0.1" {
		t.Errorf("Server = %+v", cfg.Server)
	}
	if cfg.Server.ReadTimeout != 3*time.Second {
		t.Errorf("ReadTimeout = %v, want 3s", cfg.Server.ReadTimeout)
	}
	if cfg.Server.WriteTimeout != 30*time.Second {
		t.Errorf("WriteTimeout = %v, want 30s（纯数字应按秒解释）", cfg.Server.WriteTimeout)
	}
	if cfg.Log.Level != "debug" || cfg.Log.Format != "json" || !cfg.Log.AddSource {
		t.Errorf("Log = %+v", cfg.Log)
	}
	// 归一化：去空白 + 去重，且保留首次出现顺序。
	want := []string{"https://a.example.com", "https://b.example.com"}
	if strings.Join(cfg.CORS.AllowedOrigins, "|") != strings.Join(want, "|") {
		t.Errorf("AllowedOrigins = %v, want %v", cfg.CORS.AllowedOrigins, want)
	}
	if strings.Join(cfg.CORS.AllowedMethods, ",") != "GET,POST" {
		t.Errorf("AllowedMethods = %v, want [GET POST]（应大写并去重）", cfg.CORS.AllowedMethods)
	}
	// 头名称应被规范化为 MIME 规范形式。
	if strings.Join(cfg.CORS.AllowedHeaders, ",") != "Content-Type,Authorization" {
		t.Errorf("AllowedHeaders = %v", cfg.CORS.AllowedHeaders)
	}
	if cfg.API.Prefix != "/api/v2" {
		t.Errorf("Prefix = %q, want /api/v2（应补前导斜杠、去尾部斜杠）", cfg.API.Prefix)
	}
	if cfg.API.MaxBodyBytes != 2048 || cfg.API.DefaultPageSize != 10 || cfg.API.MaxPageSize != 50 {
		t.Errorf("API = %+v", cfg.API)
	}
	if cfg.Database.DSN != "" {
		t.Errorf("空白 DSN 应回退为空字符串，实际 %q", cfg.Database.DSN)
	}
	if cfg.Seed.DemoData {
		t.Error("SEED_DEMO_DATA=false 应生效")
	}
}

func TestLoadIgnoresUnsetAndBlankVariables(t *testing.T) {
	def := Default()
	cfg, err := Load(envOf(map[string]string{
		"APP_NAME":     "   ",
		"SERVER_PORT":  "",
		"LOG_LEVEL":    "",
		"CORS_MAX_AGE": " ",
	}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.App.Name != def.App.Name {
		t.Errorf("空白值应回退到默认值，App.Name = %q", cfg.App.Name)
	}
	if cfg.Server.Port != def.Server.Port {
		t.Errorf("Server.Port = %d, want %d", cfg.Server.Port, def.Server.Port)
	}
}

func TestLoadAggregatesAllEnvErrors(t *testing.T) {
	_, err := Load(envOf(map[string]string{
		"SERVER_PORT":           "not-a-number",
		"APP_DEBUG":             "maybe",
		"SERVER_READ_TIMEOUT":   "soon",
		"API_DEFAULT_PAGE_SIZE": "1.5",
	}))
	if err == nil {
		t.Fatal("非法环境变量应返回错误")
	}
	for _, want := range []string{"SERVER_PORT", "APP_DEBUG", "SERVER_READ_TIMEOUT", "API_DEFAULT_PAGE_SIZE"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("错误信息应一次性列出全部问题，缺少 %s，实际: %v", want, err)
		}
	}
}

func TestValidateRejectsBadValues(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Config)
		wantSub string
	}{
		{"环境非法", func(c *Config) { c.App.Env = "staging" }, "APP_ENV"},
		{"应用名为空", func(c *Config) { c.App.Name = "  " }, "APP_NAME"},
		{"应用名过长", func(c *Config) { c.App.Name = strings.Repeat("a", 65) }, "APP_NAME"},
		{"端口越界", func(c *Config) { c.Server.Port = 70000 }, "SERVER_PORT"},
		{"端口为 0", func(c *Config) { c.Server.Port = 0 }, "SERVER_PORT"},
		{"主机名含空格", func(c *Config) { c.Server.Host = "my host" }, "SERVER_HOST"},
		{"读超时为 0", func(c *Config) { c.Server.ReadTimeout = 0 }, "SERVER_READ_TIMEOUT"},
		{"写超时过长", func(c *Config) { c.Server.WriteTimeout = 48 * time.Hour }, "SERVER_WRITE_TIMEOUT"},
		{"日志级别非法", func(c *Config) { c.Log.Level = "verbose" }, "LOG_LEVEL"},
		{"日志格式非法", func(c *Config) { c.Log.Format = "yaml" }, "LOG_FORMAT"},
		{"前缀缺少斜杠", func(c *Config) { c.API.Prefix = "api/v1" }, "API_PREFIX"},
		{"前缀为空", func(c *Config) { c.API.Prefix = "" }, "API_PREFIX"},
		{"前缀为根", func(c *Config) { c.API.Prefix = "/" }, "API_PREFIX"},
		{"请求体上限为 0", func(c *Config) { c.API.MaxBodyBytes = 0 }, "API_MAX_BODY_BYTES"},
		{"请求体上限过大", func(c *Config) { c.API.MaxBodyBytes = maxBodyBytesLimit + 1 }, "API_MAX_BODY_BYTES"},
		{"默认页大于上限", func(c *Config) { c.API.DefaultPageSize = 200 }, "API_DEFAULT_PAGE_SIZE"},
		{"驱动非法", func(c *Config) { c.Database.Driver = "mysql" }, "DB_DRIVER"},
		{"凭据与通配符冲突", func(c *Config) {
			c.CORS.AllowCredentials = true
			c.CORS.AllowedOrigins = []string{"*"}
		}, "CORS_ALLOW_CREDENTIALS"},
		{"预检缓存为负", func(c *Config) { c.CORS.MaxAge = -time.Hour }, "CORS_MAX_AGE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Default()
			tt.mutate(cfg)
			err := cfg.Validate()
			if err == nil {
				t.Fatalf("Validate() = nil, 期望报告 %s", tt.wantSub)
			}
			if !strings.Contains(err.Error(), tt.wantSub) {
				t.Errorf("错误信息应包含 %s，实际: %v", tt.wantSub, err)
			}
		})
	}
}

func TestValidateAllowsNonMemoryDriverWithDSN(t *testing.T) {
	cfg := Default()
	cfg.Database.Driver = DriverMemory
	if err := cfg.Validate(); err != nil {
		t.Fatalf("memory 驱动无需 DSN，实际错误: %v", err)
	}
}

func TestNormalizePrefix(t *testing.T) {
	tests := []struct{ in, want string }{
		{"", defaultAPIPrefix},
		{"   ", defaultAPIPrefix},
		{"/api/v1", "/api/v1"},
		{"api/v1", "/api/v1"},
		{"/api/v1/", "/api/v1"},
		{"//api//v1//", "//api//v1"},
		{"/", ""},
	}
	for _, tt := range tests {
		if got := normalizePrefix(tt.in); got != tt.want {
			t.Errorf("normalizePrefix(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestDedupe(t *testing.T) {
	got := dedupe([]string{" b ", "a", "", "b", "A"}, strings.TrimSpace)
	if strings.Join(got, ",") != "b,a,A" {
		t.Errorf("dedupe() = %v, want [b a A]（保持首次出现顺序，去空白与空项）", got)
	}
	if got := dedupe(nil, nil); len(got) != 0 {
		t.Errorf("dedupe(nil) = %v, want 空", got)
	}
}

func TestGetDurationFallbacks(t *testing.T) {
	lookup := envOf(map[string]string{"A": "1500ms", "B": "90", "C": "bogus"})
	def := 5 * time.Second

	if got, err := lookup.getDuration("A", def); err != nil || got != 1500*time.Millisecond {
		t.Errorf("getDuration(A) = (%v, %v), want 1.5s", got, err)
	}
	if got, err := lookup.getDuration("B", def); err != nil || got != 90*time.Second {
		t.Errorf("getDuration(B) = (%v, %v), want 90s", got, err)
	}
	if got, err := lookup.getDuration("C", def); err == nil {
		t.Errorf("getDuration(C) 应返回错误，实际 (%v, nil)", got)
	} else if got != def {
		t.Errorf("解析失败时应返回默认值，实际 %v", got)
	}
	if got, err := lookup.getDuration("MISSING", def); err != nil || got != def {
		t.Errorf("getDuration(MISSING) = (%v, %v), want (%v, nil)", got, err, def)
	}
}

func TestGetIntAndBoolFallbacks(t *testing.T) {
	lookup := envOf(map[string]string{"N": "42", "BAD": "x", "T": "1", "F": "false"})

	if got, err := lookup.getInt("N", 0); err != nil || got != 42 {
		t.Errorf("getInt(N) = (%d, %v)", got, err)
	}
	if got, err := lookup.getInt("BAD", 7); err == nil || got != 7 {
		t.Errorf("getInt(BAD) = (%d, %v), want (7, error)", got, err)
	}
	if got, err := lookup.getInt64("N", 0); err != nil || got != 42 {
		t.Errorf("getInt64(N) = (%d, %v)", got, err)
	}
	if got, err := lookup.getBool("T", false); err != nil || !got {
		t.Errorf("getBool(T) = (%v, %v), want (true, nil)", got, err)
	}
	if got, err := lookup.getBool("F", true); err != nil || got {
		t.Errorf("getBool(F) = (%v, %v), want (false, nil)", got, err)
	}
}

func TestGetStringsFallsBackWhenEmpty(t *testing.T) {
	def := []string{"*"}
	if got := envOf(map[string]string{"A": " , "}).getStrings("A", def); strings.Join(got, ",") != "*" {
		t.Errorf("全空白列表应回退到默认值，实际 %v", got)
	}
	if got := envOf(nil).getStrings("A", def); strings.Join(got, ",") != "*" {
		t.Errorf("缺失变量应回退到默认值，实际 %v", got)
	}
}

func TestLogValueRedactsDSN(t *testing.T) {
	cfg := Default()
	cfg.Database.DSN = "appuser:s3cr3t-password@tcp(db.internal:3306)/appdb"

	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("configuration loaded", "config", cfg)
	out := buf.String()

	if strings.Contains(out, "s3cr3t-password") {
		t.Errorf("日志泄露了 DSN 密码: %s", out)
	}
	if !strings.Contains(out, "***") {
		t.Errorf("DSN 应被脱敏为 ***，实际日志: %s", out)
	}
	for _, want := range []string{"go-mvc-server", "/api/v1", "8080"} {
		if !strings.Contains(out, want) {
			t.Errorf("日志应包含 %s，实际: %s", want, out)
		}
	}
}

func TestNilConfigGuards(t *testing.T) {
	var cfg *Config
	if err := cfg.Validate(); err == nil {
		t.Error("nil 配置的 Validate() 应返回错误")
	}
	cfg.Normalize() // 不应 panic
	if cfg.IsProduction() || cfg.IsDevelopment() {
		t.Error("nil 配置的环境判定应为 false")
	}
	if got := cfg.LogValue(); got.String() != "<nil>" {
		t.Errorf("nil 配置的 LogValue() = %v", got)
	}
}

func TestLoadFromEnvUsesProcessEnvironment(t *testing.T) {
	t.Setenv("APP_NAME", "from-process-env")
	t.Setenv("SERVER_PORT", "18081")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv() error = %v", err)
	}
	if cfg.App.Name != "from-process-env" || cfg.Server.Port != 18081 {
		t.Errorf("LoadFromEnv() 未读取进程环境变量: %+v", cfg.App)
	}
}
