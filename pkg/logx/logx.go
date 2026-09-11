// Package logx 基于标准库 log/slog 封装日志器的构建，统一级别解析、输出格式与字段命名。
package logx

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"
)

// Format 枚举，避免散落的字符串字面量。
const (
	FormatText = "text"
	FormatJSON = "json"
)

// Options 描述日志器的构建参数。
type Options struct {
	// Level 支持 debug/info/warn/error 及 slog 的数值级别（如 INFO+2）。空值等价于 info。
	Level string
	// Format 支持 text 与 json。空值等价于 text。
	Format string
	// AddSource 为 true 时在日志中输出调用位置，仅建议在开发环境开启。
	AddSource bool
	// Output 为 nil 时写入 os.Stderr。
	Output io.Writer
}

// New 根据 Options 构建 *slog.Logger。
func New(opts Options) (*slog.Logger, error) {
	level, err := ParseLevel(opts.Level)
	if err != nil {
		return nil, err
	}
	format, err := normalizeFormat(opts.Format)
	if err != nil {
		return nil, err
	}

	out := opts.Output
	if out == nil {
		out = os.Stderr
	}
	handlerOpts := &slog.HandlerOptions{
		Level:       level,
		AddSource:   opts.AddSource,
		ReplaceAttr: replaceAttr,
	}
	if format == FormatJSON {
		return slog.New(slog.NewJSONHandler(out, handlerOpts)), nil
	}
	return slog.New(slog.NewTextHandler(out, handlerOpts)), nil
}

// MustNew 与 New 相同，但在配置非法时 panic，便于程序启动期快速失败。
func MustNew(opts Options) *slog.Logger {
	l, err := New(opts)
	if err != nil {
		panic(err)
	}
	return l
}

// ParseLevel 解析日志级别字符串。
func ParseLevel(s string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "info":
		return slog.LevelInfo, nil
	case "debug":
		return slog.LevelDebug, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		var lvl slog.Level
		if err := lvl.UnmarshalText([]byte(strings.TrimSpace(s))); err != nil {
			return slog.LevelInfo, fmt.Errorf("logx: unsupported log level %q (want debug|info|warn|error)", s)
		}
		return lvl, nil
	}
}

// Nop 返回丢弃全部输出的日志器，常用于测试。
func Nop() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// normalizeFormat 归一化日志格式，空值默认 text。
func normalizeFormat(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", FormatText:
		return FormatText, nil
	case FormatJSON:
		return FormatJSON, nil
	default:
		return "", fmt.Errorf("logx: unsupported log format %q (want text or json)", s)
	}
}

// replaceAttr 统一时间字段名并输出 UTC RFC3339Nano，便于日志采集系统排序。
func replaceAttr(_ []string, a slog.Attr) slog.Attr {
	if a.Key == slog.TimeKey && a.Value.Kind() == slog.KindTime {
		return slog.String("ts", a.Value.Time().UTC().Format(time.RFC3339Nano))
	}
	return a
}
