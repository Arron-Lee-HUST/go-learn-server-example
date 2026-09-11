// Command server 启动 go-mvc-server。
//
// 配置优先级：命令行 flag > 环境变量 > 内置默认值。
// 全部可调项与其默认值见 internal/config 包与 configs/app.env.example。
//
// 用法示例：
//
//	server                                  # 使用默认配置监听 :8080
//	server -addr 127.0.0.1:9090 -log-level debug
//	server -env production -log-format json -no-seed
//	server -version                           # 打印构建信息后退出
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"example.com/server/internal/app"
	"example.com/server/internal/config"
	"example.com/server/pkg/buildinfo"
	"example.com/server/pkg/logx"
)

// exitError 是异常退出码。正常结束直接返回，退出码为 0。
const exitError = 1

// programName 用于用法提示。
const programName = "server"

func main() {
	// 监听中断信号：SIGINT 对应 Ctrl+C，SIGTERM 对应容器停止与 systemd stop。
	// 收到信号后 ctx 被取消，app.Run 会执行优雅关闭。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", programName, err)
		os.Exit(exitError)
	}
}

// run 是 main 的可测试版本：所有输入输出都通过参数注入，不直接触碰全局状态。
func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet(programName, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { usage(stderr, fs) }

	var (
		addr      = fs.String("addr", "", "覆盖监听地址，形如 127.0.0.1:8080")
		port      = fs.Int("port", 0, "覆盖 SERVER_PORT")
		env       = fs.String("env", "", "覆盖 APP_ENV：development|test|production")
		logLevel  = fs.String("log-level", "", "覆盖 LOG_LEVEL：debug|info|warn|error")
		logFormat = fs.String("log-format", "", "覆盖 LOG_FORMAT：text|json")
		noSeed    = fs.Bool("no-seed", false, "启动时不写入演示数据")
		showVer   = fs.Bool("version", false, "打印构建信息后退出")
	)

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		fs.Usage()
		return fmt.Errorf("unexpected positional arguments: %s", strings.Join(fs.Args(), " "))
	}
	if *showVer {
		fmt.Fprintf(stdout, "%s %s\n", programName, buildinfo.Get())
		return nil
	}

	overrides, err := flagOverrides(*addr, *env, *logLevel, *logFormat, *port, *noSeed)
	if err != nil {
		return err
	}

	cfg, err := config.Load(overrideLookup(os.LookupEnv, overrides))
	if err != nil {
		return err
	}

	logger, err := logx.New(logx.Options{
		Level:     cfg.Log.Level,
		Format:    cfg.Log.Format,
		AddSource: cfg.Log.AddSource,
		Output:    stderr,
	})
	if err != nil {
		return err
	}
	// 设为全局默认，使未显式注入日志器的第三方代码也走同一套配置。
	slog.SetDefault(logger)

	application, err := app.New(cfg, logger)
	if err != nil {
		return err
	}

	logger.Info("configuration loaded", "config", cfg, "build", buildinfo.Get().String())
	if !cfg.IsProduction() {
		printBanner(stdout, cfg)
	}
	return application.Run(ctx)
}

// flagOverrides 把命令行 flag 翻译成环境变量键值，从而复用 config.Load 的同一套解析与校验逻辑。
func flagOverrides(addr, env, logLevel, logFormat string, port int, noSeed bool) (map[string]string, error) {
	overrides := make(map[string]string, 6)

	if strings.TrimSpace(addr) != "" {
		host, portText, err := net.SplitHostPort(strings.TrimSpace(addr))
		if err != nil {
			return nil, fmt.Errorf("invalid -addr %q, expected host:port: %w", addr, err)
		}
		if host != "" {
			overrides["SERVER_HOST"] = host
		}
		overrides["SERVER_PORT"] = portText
	}
	if port > 0 {
		overrides["SERVER_PORT"] = strconv.Itoa(port)
	}
	if strings.TrimSpace(env) != "" {
		overrides["APP_ENV"] = strings.TrimSpace(env)
	}
	if strings.TrimSpace(logLevel) != "" {
		overrides["LOG_LEVEL"] = strings.TrimSpace(logLevel)
	}
	if strings.TrimSpace(logFormat) != "" {
		overrides["LOG_FORMAT"] = strings.TrimSpace(logFormat)
	}
	if noSeed {
		overrides["SEED_DEMO_DATA"] = "false"
	}
	return overrides, nil
}

// overrideLookup 以 overrides 优先、base 兜底的顺序查找配置项，实现 flag > env > 默认值。
func overrideLookup(base config.LookupFunc, overrides map[string]string) config.LookupFunc {
	if base == nil {
		base = os.LookupEnv
	}
	return func(key string) (string, bool) {
		if value, ok := overrides[key]; ok && strings.TrimSpace(value) != "" {
			return value, true
		}
		return base(key)
	}
}

// usage 输出自定义用法说明。
func usage(out io.Writer, fs *flag.FlagSet) {
	fmt.Fprintf(out, "用法: %s [flags]\n\n", programName)
	fmt.Fprintf(out, "一个使用 Go 标准库实现的 MVC 分层 Web 服务。\n")
	fmt.Fprintf(out, "配置优先级：命令行 flag > 环境变量 > 内置默认值。\n\nFlags:\n")
	fs.PrintDefaults()
	fmt.Fprintf(out, "\n示例:\n")
	fmt.Fprintf(out, "  %s -addr 127.0.0.1:8080 -log-level debug\n", programName)
	fmt.Fprintf(out, "  %s -env production -log-format json -no-seed\n", programName)
	fmt.Fprintf(out, "  %s -version\n", programName)
}

// printBanner 在非生产环境输出可点击的入口地址，提升本地开发体验。
func printBanner(out io.Writer, cfg *config.Config) {
	host := displayHost(cfg.Server.Host)
	base := "http://" + net.JoinHostPort(host, strconv.Itoa(cfg.Server.Port))
	prefix := strings.TrimRight(cfg.API.Prefix, "/")

	fmt.Fprintf(out, "\n  %s %s (%s)\n\n", cfg.App.Name, buildinfo.Version, cfg.App.Env)
	fmt.Fprintf(out, "  首页       %s/\n", base)
	fmt.Fprintf(out, "  用户管理   %s/users\n", base)
	fmt.Fprintf(out, "  JSON API   %s%s/users\n", base, prefix)
	fmt.Fprintf(out, "  健康检查   %s/healthz   %s/readyz\n", base, base)
	fmt.Fprintf(out, "\n  按 Ctrl+C 优雅关闭\n\n")
}

// displayHost 把通配监听地址替换为可在浏览器中直接访问的 localhost。
func displayHost(host string) string {
	trimmed := strings.TrimSpace(host)
	switch trimmed {
	case "", "0.0.0.0", "::", "[::]", "*":
		return "localhost"
	default:
		return trimmed
	}
}
