package middleware

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"example.com/server/pkg/httpx"
	"example.com/server/pkg/logx"
)

// statusHandler 返回只写出指定状态码的处理器。
func statusHandler(code int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
	})
}

func TestLoggingRecordsRequestFields(t *testing.T) {
	log, buf := newLogBuffer(slog.LevelDebug)
	handler := Logging(log)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("hello"))
	}))

	req := httptest.NewRequest(http.MethodPost, "/users?page=2", nil)
	req.Header.Set("User-Agent", "go-test/1.0")
	req = req.WithContext(httpx.WithRequestID(req.Context(), "req-log-1"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || rec.Body.String() != "hello" {
		t.Errorf("中间件改变了响应: code=%d body=%q", rec.Code, rec.Body.String())
	}

	out := buf.String()
	for _, want := range []string{
		"level=INFO", "http request", "request_id=req-log-1", "method=POST",
		"path=/users", "page=2", "status=200", "bytes=5", "latency=",
		"latency_ms=", "remote_ip=", "user_agent=go-test/1.0", "proto=HTTP/1.1",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("日志缺少 %q, 实际输出: %s", want, out)
		}
	}
}

func TestLoggingLevelFollowsStatusCode(t *testing.T) {
	tests := []struct {
		status int
		level  string
	}{
		{http.StatusOK, "level=INFO"},
		{http.StatusNoContent, "level=INFO"},
		{http.StatusBadRequest, "level=WARN"},
		{http.StatusNotFound, "level=WARN"},
		{http.StatusConflict, "level=WARN"},
		{http.StatusInternalServerError, "level=ERROR"},
		{http.StatusServiceUnavailable, "level=ERROR"},
	}
	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.status), func(t *testing.T) {
			log, buf := newLogBuffer(slog.LevelDebug)
			handler := Logging(log)(statusHandler(tt.status))
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

			out := buf.String()
			if !strings.Contains(out, tt.level) {
				t.Errorf("日志级别不是 %s, 实际输出: %s", tt.level, out)
			}
			if !strings.Contains(out, "status="+strconv.Itoa(tt.status)) {
				t.Errorf("日志缺少状态码字段, 实际输出: %s", out)
			}
		})
	}
}

func TestLoggingSkipsConfiguredPaths(t *testing.T) {
	log, buf := newLogBuffer(slog.LevelDebug)
	handler := Logging(log, "/healthz", "   ", "/readyz")(statusHandler(http.StatusOK))

	for _, path := range []string{"/healthz", "/readyz"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s 状态码 = %d, want 200", path, rec.Code)
		}
	}
	if buf.Len() != 0 {
		t.Errorf("探针路径不应记录日志, 实际输出: %s", buf.String())
	}

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/users", nil))
	if !strings.Contains(buf.String(), "path=/users") {
		t.Errorf("业务路径应记录日志, 实际输出: %s", buf.String())
	}
}

func TestLoggingWithNilLoggerUsesDefault(t *testing.T) {
	prev := slog.Default()
	slog.SetDefault(logx.Nop())
	defer slog.SetDefault(prev)

	handler := Logging(nil)(statusHandler(http.StatusOK))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("状态码 = %d, want 200", rec.Code)
	}
}
