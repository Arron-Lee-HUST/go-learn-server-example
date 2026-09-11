// Package config 负责装配应用的运行时配置，流程为：内置默认值 -> 环境变量覆盖 -> 归一化 -> 合法性校验。
//
// 遵循 12-Factor App 约定，所有可调项均来自环境变量，便于容器化部署与多环境切换；
// 样例见 configs/app.env.example。任何一项缺失都会回退到 Default 中的安全默认值，
// 因此本项目开箱即用，无需任何配置文件。
package config

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"example.com/server/pkg/httpx"
	"example.com/server/pkg/logx"
	"example.com/server/pkg/valid"
)

// 运行环境枚举。
const (
	EnvDevelopment = "development"
	EnvTest        = "test"
	EnvProduction  = "production"
)

// 数据源驱动枚举。当前仅实现内存驱动，仓储接口已为 SQL/GORM 预留。
const (
	DriverMemory = "memory"
)

// 默认 API 前缀，当 API_PREFIX 归一化后为空时回退使用。
const defaultAPIPrefix = "/api/v1"

// hostForbiddenChars 是 SERVER_HOST 中不允许出现的字符：主机名不能包含空白与路径分隔符。
const hostForbiddenChars = " /" + string(rune(0x5c))

// 硬性上限，避免配置错误导致资源被耗尽。
const (
	maxBodyBytesLimit = 64 << 20 // 64 MiB
	maxTimeout        = 24 * time.Hour
	maxPageSizeLimit  = 1000
	maxNameRunes      = 64
)

// LookupFunc 抽象环境变量读取，便于在测试中注入伪造环境。
type LookupFunc func(key string) (string, bool)

// Config 是应用的完整配置树。
type Config struct {
	App      App      `json:"app"`
	Server   Server   `json:"server"`
	Log      Log      `json:"log"`
	CORS     CORS     `json:"cors"`
	API      API      `json:"api"`
	Database Database `json:"database"`
	Seed     Seed     `json:"seed"`
}

// App 是应用级元信息。
type App struct {
	Name  string `json:"name"`
	Env   string `json:"env"`
	Debug bool   `json:"debug"`
}

// Server 是 HTTP 服务参数。所有超时项都必须显式设置，避免慢连接耗尽资源。
type Server struct {
	Host            string        `json:"host"`
	Port            int           `json:"port"`
	ReadTimeout     time.Duration `json:"read_timeout"`
	WriteTimeout    time.Duration `json:"write_timeout"`
	IdleTimeout     time.Duration `json:"idle_timeout"`
	ShutdownTimeout time.Duration `json:"shutdown_timeout"`
}

// Addr 返回 net/http 需要的监听地址。
func (s Server) Addr() string {
	return net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
}

// Log 是日志参数。
type Log struct {
	Level     string `json:"level"`
	Format    string `json:"format"`
	AddSource bool   `json:"add_source"`
}

// CORS 是跨域资源共享参数。
type CORS struct {
	AllowedOrigins   []string      `json:"allowed_origins"`
	AllowedMethods   []string      `json:"allowed_methods"`
	AllowedHeaders   []string      `json:"allowed_headers"`
	AllowCredentials bool          `json:"allow_credentials"`
	MaxAge           time.Duration `json:"max_age"`
}

// API 是接口层参数。
type API struct {
	Prefix          string `json:"prefix"`
	MaxBodyBytes    int64  `json:"max_body_bytes"`
	DefaultPageSize int    `json:"default_page_size"`
	MaxPageSize     int    `json:"max_page_size"`
}

// Database 是数据源参数。
type Database struct {
	Driver string `json:"driver"`
	DSN    string `json:"dsn"`
}

// Seed 控制演示数据的初始化。
type Seed struct {
	DemoData bool `json:"demo_data"`
}

// Default 返回带安全默认值的配置，可直接用于开发与测试。
func Default() *Config {
	return &Config{
		App: App{
			Name:  "go-mvc-server",
			Env:   EnvDevelopment,
			Debug: false,
		},
		Server: Server{
			Host:            "0.0.0.0",
			Port:            8080,
			ReadTimeout:     15 * time.Second,
			WriteTimeout:    15 * time.Second,
			IdleTimeout:     60 * time.Second,
			ShutdownTimeout: 10 * time.Second,
		},
		Log: Log{
			Level:     "info",
			Format:    logx.FormatText,
			AddSource: false,
		},
		CORS: CORS{
			AllowedOrigins:   []string{"*"},
			AllowedMethods:   []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
			AllowedHeaders:   []string{"Content-Type", "Authorization", "X-Request-ID"},
			AllowCredentials: false,
			MaxAge:           12 * time.Hour,
		},
		API: API{
			Prefix:          defaultAPIPrefix,
			MaxBodyBytes:    httpx.DefaultMaxBodyBytes,
			DefaultPageSize: 20,
			MaxPageSize:     100,
		},
		Database: Database{
			Driver: DriverMemory,
		},
		Seed: Seed{
			DemoData: true,
		},
	}
}

// LoadFromEnv 使用进程环境变量加载配置。
func LoadFromEnv() (*Config, error) {
	return Load(nil)
}

// Load 加载配置：默认值 -> lookup 覆盖 -> 归一化 -> 校验。lookup 为 nil 时使用 os.LookupEnv。
//
// 环境变量解析失败不会被静默忽略：所有问题会被聚合后一次性返回，
// 避免运维人员反复重启才能发现下一个拼写错误。
func Load(lookup LookupFunc) (*Config, error) {
	if lookup == nil {
		lookup = os.LookupEnv
	}

	cfg := Default()
	var problems []string
	set := func(err error) {
		if err != nil {
			problems = append(problems, err.Error())
		}
	}

	var err error

	// ---- 应用 ----
	cfg.App.Name = lookup.getString("APP_NAME", cfg.App.Name)
	cfg.App.Env = lookup.getString("APP_ENV", cfg.App.Env)
	cfg.App.Debug, err = lookup.getBool("APP_DEBUG", cfg.App.Debug)
	set(err)

	// ---- HTTP 服务 ----
	cfg.Server.Host = lookup.getString("SERVER_HOST", cfg.Server.Host)
	cfg.Server.Port, err = lookup.getInt("SERVER_PORT", cfg.Server.Port)
	set(err)
	cfg.Server.ReadTimeout, err = lookup.getDuration("SERVER_READ_TIMEOUT", cfg.Server.ReadTimeout)
	set(err)
	cfg.Server.WriteTimeout, err = lookup.getDuration("SERVER_WRITE_TIMEOUT", cfg.Server.WriteTimeout)
	set(err)
	cfg.Server.IdleTimeout, err = lookup.getDuration("SERVER_IDLE_TIMEOUT", cfg.Server.IdleTimeout)
	set(err)
	cfg.Server.ShutdownTimeout, err = lookup.getDuration("SERVER_SHUTDOWN_TIMEOUT", cfg.Server.ShutdownTimeout)
	set(err)

	// ---- 日志 ----
	cfg.Log.Level = lookup.getString("LOG_LEVEL", cfg.Log.Level)
	cfg.Log.Format = lookup.getString("LOG_FORMAT", cfg.Log.Format)
	cfg.Log.AddSource, err = lookup.getBool("LOG_ADD_SOURCE", cfg.Log.AddSource)
	set(err)

	// ---- 跨域 ----
	cfg.CORS.AllowedOrigins = lookup.getStrings("CORS_ALLOWED_ORIGINS", cfg.CORS.AllowedOrigins)
	cfg.CORS.AllowedMethods = lookup.getStrings("CORS_ALLOWED_METHODS", cfg.CORS.AllowedMethods)
	cfg.CORS.AllowedHeaders = lookup.getStrings("CORS_ALLOWED_HEADERS", cfg.CORS.AllowedHeaders)
	cfg.CORS.AllowCredentials, err = lookup.getBool("CORS_ALLOW_CREDENTIALS", cfg.CORS.AllowCredentials)
	set(err)
	cfg.CORS.MaxAge, err = lookup.getDuration("CORS_MAX_AGE", cfg.CORS.MaxAge)
	set(err)

	// ---- 接口 ----
	cfg.API.Prefix = lookup.getString("API_PREFIX", cfg.API.Prefix)
	cfg.API.MaxBodyBytes, err = lookup.getInt64("API_MAX_BODY_BYTES", cfg.API.MaxBodyBytes)
	set(err)
	cfg.API.DefaultPageSize, err = lookup.getInt("API_DEFAULT_PAGE_SIZE", cfg.API.DefaultPageSize)
	set(err)
	cfg.API.MaxPageSize, err = lookup.getInt("API_MAX_PAGE_SIZE", cfg.API.MaxPageSize)
	set(err)

	// ---- 数据源与种子数据 ----
	cfg.Database.Driver = lookup.getString("DB_DRIVER", cfg.Database.Driver)
	cfg.Database.DSN = lookup.getString("DB_DSN", cfg.Database.DSN)
	cfg.Seed.DemoData, err = lookup.getBool("SEED_DEMO_DATA", cfg.Seed.DemoData)
	set(err)

	if len(problems) > 0 {
		return nil, fmt.Errorf("config: %d 项环境变量非法: %s", len(problems), strings.Join(problems, "; "))
	}

	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Normalize 归一化配置：统一大小写、去除空白与重复项、修正前缀格式。
func (c *Config) Normalize() {
	if c == nil {
		return
	}
	c.App.Name = strings.TrimSpace(c.App.Name)
	c.App.Env = strings.ToLower(strings.TrimSpace(c.App.Env))
	c.Server.Host = strings.TrimSpace(c.Server.Host)
	c.Log.Level = strings.ToLower(strings.TrimSpace(c.Log.Level))
	c.Log.Format = strings.ToLower(strings.TrimSpace(c.Log.Format))
	c.Database.Driver = strings.ToLower(strings.TrimSpace(c.Database.Driver))

	c.API.Prefix = normalizePrefix(c.API.Prefix)
	c.CORS.AllowedOrigins = dedupe(c.CORS.AllowedOrigins, strings.TrimSpace)
	c.CORS.AllowedMethods = dedupe(c.CORS.AllowedMethods, func(s string) string {
		return strings.ToUpper(strings.TrimSpace(s))
	})
	c.CORS.AllowedHeaders = dedupe(c.CORS.AllowedHeaders, http.CanonicalHeaderKey)
}

// Validate 校验配置合法性，返回聚合后的全部问题。
func (c *Config) Validate() error {
	if c == nil {
		return fmt.Errorf("config: %w", valid.ErrInvalidInput)
	}

	v := valid.New("config")

	v.Required("APP_NAME", c.App.Name)
	v.RuneLength("APP_NAME", c.App.Name, 1, maxNameRunes)
	v.NoControlChars("APP_NAME", c.App.Name)
	v.OneOf("APP_ENV", c.App.Env, EnvDevelopment, EnvTest, EnvProduction)

	if c.Server.Host != "" && strings.ContainsAny(c.Server.Host, hostForbiddenChars) {
		v.Add("SERVER_HOST", "%q 不是合法的主机名或 IP 地址", c.Server.Host)
	}
	v.InRange("SERVER_PORT", c.Server.Port, 1, 65535)
	checkDuration(v, "SERVER_READ_TIMEOUT", c.Server.ReadTimeout)
	checkDuration(v, "SERVER_WRITE_TIMEOUT", c.Server.WriteTimeout)
	checkDuration(v, "SERVER_IDLE_TIMEOUT", c.Server.IdleTimeout)
	checkDuration(v, "SERVER_SHUTDOWN_TIMEOUT", c.Server.ShutdownTimeout)

	if _, err := logx.ParseLevel(c.Log.Level); err != nil {
		v.Add("LOG_LEVEL", "%s", err.Error())
	}
	v.OneOf("LOG_FORMAT", c.Log.Format, logx.FormatText, logx.FormatJSON)

	prefix := c.API.Prefix
	switch {
	case !strings.HasPrefix(prefix, "/"):
		v.Add("API_PREFIX", "必须以 / 开头，当前 %q", prefix)
	case strings.HasSuffix(prefix, "/"):
		v.Add("API_PREFIX", "不能以 / 结尾，当前 %q", prefix)
	case strings.Trim(prefix, "/") == "":
		v.Add("API_PREFIX", "至少需要一级路径，例如 %s", defaultAPIPrefix)
	}
	if c.API.MaxBodyBytes < 1 || c.API.MaxBodyBytes > maxBodyBytesLimit {
		v.Add("API_MAX_BODY_BYTES", "需在 1-%d 字节之间，当前 %d", maxBodyBytesLimit, c.API.MaxBodyBytes)
	}
	v.InRange("API_DEFAULT_PAGE_SIZE", c.API.DefaultPageSize, 1, maxPageSizeLimit)
	v.InRange("API_MAX_PAGE_SIZE", c.API.MaxPageSize, 1, maxPageSizeLimit)
	if c.API.DefaultPageSize > c.API.MaxPageSize {
		v.Add("API_DEFAULT_PAGE_SIZE", "不能大于 API_MAX_PAGE_SIZE(%d)", c.API.MaxPageSize)
	}

	v.OneOf("DB_DRIVER", c.Database.Driver, DriverMemory)
	if c.Database.Driver != DriverMemory && strings.TrimSpace(c.Database.DSN) == "" {
		v.Add("DB_DSN", "驱动为 %s 时必须提供连接串", c.Database.Driver)
	}

	if c.CORS.AllowCredentials && containsWildcard(c.CORS.AllowedOrigins) {
		v.Add("CORS_ALLOW_CREDENTIALS", "开启凭据时 CORS_ALLOWED_ORIGINS 不能使用 *")
	}
	if c.CORS.MaxAge < 0 || c.CORS.MaxAge > maxTimeout {
		v.Add("CORS_MAX_AGE", "需在 [0, %s] 之间，当前 %s", maxTimeout, c.CORS.MaxAge)
	}

	if err := v.Err(); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	return nil
}

// IsProduction 报告是否运行在生产环境。
func (c *Config) IsProduction() bool {
	return c != nil && c.App.Env == EnvProduction
}

// IsDevelopment 报告是否运行在开发环境。
func (c *Config) IsDevelopment() bool {
	return c != nil && c.App.Env == EnvDevelopment
}

// LogValue 实现 slog.LogValuer，使配置可直接写入结构化日志，且 DSN 自动脱敏。
func (c *Config) LogValue() slog.Value {
	if c == nil {
		return slog.StringValue("<nil>")
	}
	return slog.GroupValue(
		slog.Group("app",
			slog.String("name", c.App.Name),
			slog.String("env", c.App.Env),
			slog.Bool("debug", c.App.Debug),
		),
		slog.Group("server",
			slog.String("addr", c.Server.Addr()),
			slog.Duration("read_timeout", c.Server.ReadTimeout),
			slog.Duration("write_timeout", c.Server.WriteTimeout),
			slog.Duration("idle_timeout", c.Server.IdleTimeout),
			slog.Duration("shutdown_timeout", c.Server.ShutdownTimeout),
		),
		slog.Group("log",
			slog.String("level", c.Log.Level),
			slog.String("format", c.Log.Format),
			slog.Bool("add_source", c.Log.AddSource),
		),
		slog.Group("api",
			slog.String("prefix", c.API.Prefix),
			slog.Int64("max_body_bytes", c.API.MaxBodyBytes),
			slog.Int("default_page_size", c.API.DefaultPageSize),
			slog.Int("max_page_size", c.API.MaxPageSize),
		),
		slog.Group("cors",
			slog.Any("allowed_origins", c.CORS.AllowedOrigins),
			slog.Bool("allow_credentials", c.CORS.AllowCredentials),
		),
		slog.Group("database",
			slog.String("driver", c.Database.Driver),
			slog.String("dsn", redactDSN(c.Database.DSN)),
		),
		slog.Bool("seed_demo_data", c.Seed.DemoData),
	)
}

// getString 读取字符串；缺失或为空白时返回默认值。
func (l LookupFunc) getString(key, def string) string {
	v, ok := l(key)
	if !ok {
		return def
	}
	if trimmed := strings.TrimSpace(v); trimmed != "" {
		return trimmed
	}
	return def
}

// getStrings 读取逗号分隔的字符串列表；缺失或解析后为空时返回默认值。
func (l LookupFunc) getStrings(key string, def []string) []string {
	v, ok := l(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return def
	}
	return out
}

// getBool 读取布尔值，解析失败时返回默认值与错误。
func (l LookupFunc) getBool(key string, def bool) (bool, error) {
	v, ok := l(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(strings.TrimSpace(v))
	if err != nil {
		return def, fmt.Errorf("%s=%q 需要 true|false", key, v)
	}
	return b, nil
}

// getInt 读取整数，解析失败时返回默认值与错误。
func (l LookupFunc) getInt(key string, def int) (int, error) {
	v, ok := l(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return def, fmt.Errorf("%s=%q 需要整数", key, v)
	}
	return n, nil
}

// getInt64 读取 int64，解析失败时返回默认值与错误。
func (l LookupFunc) getInt64(key string, def int64) (int64, error) {
	v, ok := l(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def, nil
	}
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return def, fmt.Errorf("%s=%q 需要整数", key, v)
	}
	return n, nil
}

// getDuration 读取时长，同时接受 "15s" 这类字符串与纯数字（按秒解释）。
func (l LookupFunc) getDuration(key string, def time.Duration) (time.Duration, error) {
	v, ok := l(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def, nil
	}
	text := strings.TrimSpace(v)
	if d, err := time.ParseDuration(text); err == nil {
		return d, nil
	}
	if seconds, err := strconv.ParseFloat(text, 64); err == nil {
		return time.Duration(seconds * float64(time.Second)), nil
	}
	return def, fmt.Errorf("%s=%q 需要形如 15s / 500ms 的时长", key, v)
}

// normalizePrefix 修正 API 前缀：补齐前导斜杠、去掉尾部斜杠与首尾空白。
func normalizePrefix(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return defaultAPIPrefix
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return strings.TrimRight(p, "/")
}

// dedupe 按 norm 归一化后去重，并丢弃空项。
func dedupe(items []string, norm func(string) string) []string {
	if norm == nil {
		norm = strings.TrimSpace
	}
	out := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		v := strings.TrimSpace(norm(item))
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// checkDuration 校验超时配置落在合理区间。
func checkDuration(v *valid.Validator, field string, d time.Duration) {
	if d <= 0 || d > maxTimeout {
		v.Add(field, "需在 (0, %s] 之间，当前 %s", maxTimeout, d)
	}
}

// containsWildcard 报告列表中是否存在通配符 *。
func containsWildcard(items []string) bool {
	for _, item := range items {
		if item == "*" {
			return true
		}
	}
	return false
}

// redactDSN 对数据库连接串脱敏，隐藏用户名与密码。
func redactDSN(dsn string) string {
	dsn = strings.TrimSpace(dsn)
	if dsn == "" {
		return ""
	}
	if at := strings.LastIndex(dsn, "@"); at >= 0 {
		return "***" + dsn[at:]
	}
	return "***"
}
