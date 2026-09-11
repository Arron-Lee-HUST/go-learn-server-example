package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/server/pkg/httpx"
	"example.com/server/pkg/logx"
)

// newLogBuffer 返回写入内存缓冲区的日志器，便于断言日志内容。
func newLogBuffer(level slog.Level) (*slog.Logger, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	return slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: level})), buf
}

// panicHandler 返回一个必然 panic 的处理器。
func panicHandler(value any) http.Handler {
	return http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(value) })
}

func TestRecoveryReturnsUnifiedInternalServerError(t *testing.T) {
	log, buf := newLogBuffer(slog.LevelDebug)
	var captured *httpx.Error

	handler := Recovery(log, func(w http.ResponseWriter, r *http.Request, err *httpx.Error) {
		captured = err
		defaultErrorHandler(w, r, err)
	})(panicHandler("boom"))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/users/1", nil)
	req = req.WithContext(httpx.WithRequestID(req.Context(), "req-panic-1"))
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("状态码 = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应体不是合法 JSON: %v (body=%s)", err, rec.Body.String())
	}
	if code, _ := body["code"].(float64); int(code) != httpx.CodeInternal {
		t.Errorf("code = %v, want %d", body["code"], httpx.CodeInternal)
	}
	if rid, _ := body["request_id"].(string); rid != "req-panic-1" {
		t.Errorf("request_id = %v, want req-panic-1", body["request_id"])
	}

	if captured == nil {
		t.Fatal("注入的 ErrorHandler 未被调用")
	}
	if captured.Status != http.StatusInternalServerError || captured.Code != httpx.CodeInternal {
		t.Errorf("错误 = %+v, want status=500 code=%d", captured, httpx.CodeInternal)
	}
	if strings.Contains(captured.Message, "boom") {
		t.Errorf("对外消息泄露了内部细节: %q", captured.Message)
	}
	if captured.Err == nil || !strings.Contains(captured.Err.Error(), "boom") {
		t.Errorf("内部原因 = %v, want 含 panic 值 boom", captured.Err)
	}

	out := buf.String()
	for _, want := range []string{"level=ERROR", "panic recovered", "boom", "req-panic-1", "/users/1", "stack="} {
		if !strings.Contains(out, want) {
			t.Errorf("日志缺少 %q, 实际输出: %s", want, out)
		}
	}
}

func TestRecoveryKeepsAlreadyWrittenResponse(t *testing.T) {
	log, buf := newLogBuffer(slog.LevelDebug)
	handler := Recovery(log, nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("partial"))
		panic("too-late")
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusAccepted {
		t.Errorf("状态码被改写为 %d, want %d", rec.Code, http.StatusAccepted)
	}
	if rec.Body.String() != "partial" {
		t.Errorf("响应体 = %q, want %q", rec.Body.String(), "partial")
	}
	if !strings.Contains(buf.String(), "too-late") {
		t.Errorf("已写出响应时仍应记录 panic, 实际输出: %s", buf.String())
	}
}

func TestRecoveryWithoutPanicIsTransparent(t *testing.T) {
	log, buf := newLogBuffer(slog.LevelDebug)
	handler := Recovery(log, nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusNoContent {
		t.Errorf("状态码 = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if buf.Len() != 0 {
		t.Errorf("未 panic 时不应写日志, 实际输出: %s", buf.String())
	}
}

func TestRecoveryNilOptionsFallBackToDefaults(t *testing.T) {
	prev := slog.Default()
	slog.SetDefault(logx.Nop())
	defer slog.SetDefault(prev)

	handler := Recovery(nil, nil)(panicHandler("wrapped boom"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("状态码 = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if !strings.Contains(rec.Body.String(), "internal server error") {
		t.Errorf("响应体 = %q, want 含兜底消息", rec.Body.String())
	}
}

func TestRecoveryCapturesNonErrorPanicValue(t *testing.T) {
	log, buf := newLogBuffer(slog.LevelDebug)
	var captured *httpx.Error
	handler := Recovery(log, func(_ http.ResponseWriter, _ *http.Request, err *httpx.Error) {
		captured = err
	})(panicHandler(42))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if captured == nil || captured.Err == nil || !strings.Contains(captured.Err.Error(), "42") {
		t.Fatalf("非 error 类型的 panic 值未被记录: %+v", captured)
	}
	if !strings.Contains(buf.String(), "42") {
		t.Errorf("日志缺少 panic 值, 实际输出: %s", buf.String())
	}
}

func TestDefaultErrorHandler(t *testing.T) {
	tests := []struct {
		name     string
		err      *httpx.Error
		wantCode int
		wantBody int
	}{
		{"nil 错误回退到 500", nil, http.StatusInternalServerError, httpx.CodeInternal},
		{"状态码为零回退到 500", &httpx.Error{Code: httpx.CodeBadRequest, Message: "bad"}, http.StatusInternalServerError, httpx.CodeBadRequest},
		{"保留原始状态与业务码", httpx.NotFound("user not found"), http.StatusNotFound, httpx.CodeNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req = req.WithContext(httpx.WithRequestID(req.Context(), "req-deh"))
			defaultErrorHandler(rec, req, tt.err)

			if rec.Code != tt.wantCode {
				t.Errorf("状态码 = %d, want %d", rec.Code, tt.wantCode)
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("响应体不是合法 JSON: %v", err)
			}
			if code, _ := body["code"].(float64); int(code) != tt.wantBody {
				t.Errorf("code = %v, want %d", body["code"], tt.wantBody)
			}
			if rid, _ := body["request_id"].(string); rid != "req-deh" {
				t.Errorf("request_id = %v, want req-deh", body["request_id"])
			}
		})
	}
}
