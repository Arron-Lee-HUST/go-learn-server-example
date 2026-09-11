package logx

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestParseLevel(t *testing.T) {
	tests := []struct {
		in      string
		want    slog.Level
		wantErr bool
	}{
		{"", slog.LevelInfo, false},
		{"info", slog.LevelInfo, false},
		{"INFO", slog.LevelInfo, false},
		{"  debug  ", slog.LevelDebug, false},
		{"warn", slog.LevelWarn, false},
		{"warning", slog.LevelWarn, false},
		{"error", slog.LevelError, false},
		{"INFO+2", slog.Level(2), false}, // slog 级别为数值：Debug=-4 Info=0 Warn=4 Error=8
		{"ERROR-4", slog.LevelWarn, false},
		{"nonsense", slog.LevelInfo, true},
	}
	for _, tt := range tests {
		t.Run("in="+tt.in, func(t *testing.T) {
			got, err := ParseLevel(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseLevel(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("ParseLevel(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestNewFormats(t *testing.T) {
	t.Run("json", func(t *testing.T) {
		var buf bytes.Buffer
		logger, err := New(Options{Level: "debug", Format: FormatJSON, Output: &buf})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		logger.Info("hello", "user_id", "u-1")

		out := buf.String()
		for _, want := range []string{"\"msg\":\"hello\"", "\"user_id\":\"u-1\"", "\"ts\""} {
			if !strings.Contains(out, want) {
				t.Errorf("JSON 输出缺少 %s，实际: %s", want, out)
			}
		}
	})

	t.Run("text", func(t *testing.T) {
		var buf bytes.Buffer
		logger, err := New(Options{Format: FormatText, Output: &buf})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		logger.Info("hello", "k", "v")
		if !strings.Contains(buf.String(), "msg=hello") || !strings.Contains(buf.String(), "k=v") {
			t.Errorf("text 输出不符合预期: %s", buf.String())
		}
	})

	t.Run("unsupported format", func(t *testing.T) {
		if _, err := New(Options{Format: "yaml"}); err == nil {
			t.Error("New(Format=yaml) 应返回错误")
		}
	})

	t.Run("unsupported level", func(t *testing.T) {
		if _, err := New(Options{Level: "verbose"}); err == nil {
			t.Error("New(Level=verbose) 应返回错误")
		}
	})
}

func TestLevelFiltering(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(Options{Level: "warn", Format: FormatText, Output: &buf})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	logger.Info("should be dropped")
	logger.Warn("should be kept")

	if strings.Contains(buf.String(), "should be dropped") {
		t.Error("低于配置级别的日志不应输出")
	}
	if !strings.Contains(buf.String(), "should be kept") {
		t.Error("达到配置级别的日志应输出")
	}
}

func TestMustNewPanicsOnInvalidOptions(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("MustNew 在配置非法时应 panic")
		}
	}()
	MustNew(Options{Format: "yaml"})
}

func TestNopDiscardsEverything(t *testing.T) {
	// Nop 不应 panic，且不应产生任何可观察输出。
	Nop().Error("this goes nowhere", "k", "v")
}
