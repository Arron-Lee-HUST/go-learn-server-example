package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/server/pkg/uuid"
)

// runRequestID 执行一次请求并返回响应头中的 ID 与下游看到的上下文 ID。
func runRequestID(t *testing.T, mw Middleware, header, value string) (string, string) {
	t.Helper()
	var downstream string
	handler := mw(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		downstream = FromRequest(r)
	}))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if value != "" {
		req.Header.Set(header, value)
	}
	handler.ServeHTTP(rec, req)
	return rec.Header().Get(header), downstream
}

func TestRequestIDGeneratesWhenAbsent(t *testing.T) {
	header, downstream := runRequestID(t, RequestID(""), HeaderRequestID, "")
	if !uuid.Validate(header) {
		t.Errorf("响应头 = %q, want 合法 UUID", header)
	}
	if downstream != header {
		t.Errorf("上下文 ID = %q, 响应头 = %q, want 一致", downstream, header)
	}
}

func TestRequestIDReusesValidClientValue(t *testing.T) {
	header, downstream := runRequestID(t, RequestID(""), HeaderRequestID, "  trace-abc-123  ")
	if header != "trace-abc-123" {
		t.Errorf("响应头 = %q, want %q", header, "trace-abc-123")
	}
	if downstream != "trace-abc-123" {
		t.Errorf("上下文 ID = %q, want %q", downstream, "trace-abc-123")
	}
}

func TestRequestIDRejectsUntrustedClientValue(t *testing.T) {
	tests := []struct {
		name  string
		value string
	}{
		{"超长", strings.Repeat("a", maxRequestIDLen+1)},
		{"含换行", "line1" + string(rune(10)) + "line2"},
		{"含控制字符", "bad" + string(rune(1)) + "id"},
		{"含 DEL", "bad" + string(rune(0x7f)) + "id"},
		{"仅空白", "    "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			header, downstream := runRequestID(t, RequestID(""), HeaderRequestID, tt.value)
			if header == tt.value {
				t.Fatalf("非法请求 ID 被原样透传: %q", header)
			}
			if !uuid.Validate(header) {
				t.Errorf("响应头 = %q, want 重新生成的合法 UUID", header)
			}
			if downstream != header {
				t.Errorf("上下文 ID = %q, 响应头 = %q, want 一致", downstream, header)
			}
		})
	}
}

func TestRequestIDSupportsCustomHeader(t *testing.T) {
	const custom = "X-Trace-Id"
	header, downstream := runRequestID(t, RequestID(custom), custom, "custom-trace")
	if header != "custom-trace" {
		t.Errorf("自定义头 = %q, want %q", header, "custom-trace")
	}
	if downstream != "custom-trace" {
		t.Errorf("上下文 ID = %q, want %q", downstream, "custom-trace")
	}

	// 自定义头模式下不应写入默认头。
	var seen string
	handler := RequestID(custom)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		seen = w.Header().Get(HeaderRequestID)
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if seen != "" {
		t.Errorf("默认头被意外写入: %q", seen)
	}
}

func TestRequestIDIsUniquePerRequest(t *testing.T) {
	seen := make(map[string]struct{}, 32)
	handler := RequestID("")(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for i := 0; i < 32; i++ {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		id := rec.Header().Get(HeaderRequestID)
		if _, dup := seen[id]; dup {
			t.Fatalf("请求 ID 重复: %s", id)
		}
		seen[id] = struct{}{}
	}
}

func TestFromRequestHandlesNil(t *testing.T) {
	if got := FromRequest(nil); got != "" {
		t.Errorf("FromRequest(nil) = %q, want 空串", got)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if got := FromRequest(req); got != "" {
		t.Errorf("未经中间件的请求 ID = %q, want 空串", got)
	}
}
