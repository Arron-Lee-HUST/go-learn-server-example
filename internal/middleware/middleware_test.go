package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChainAppliesMiddlewareInDeclarationOrder(t *testing.T) {
	var order []string
	tracer := func(name string) Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, "before:"+name)
				next.ServeHTTP(w, r)
				order = append(order, "after:"+name)
			})
		}
	}

	handler := Chain(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		order = append(order, "handler")
		w.WriteHeader(http.StatusTeapot)
	}), tracer("first"), tracer("second"))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if got, want := strings.Join(order, ","), "before:first,before:second,handler,after:second,after:first"; got != want {
		t.Errorf("调用顺序 = %s, want %s", got, want)
	}
	if rec.Code != http.StatusTeapot {
		t.Errorf("状态码 = %d, want %d", rec.Code, http.StatusTeapot)
	}
}

func TestChainToleratesNilHandlerAndNilMiddleware(t *testing.T) {
	handler := Chain(nil, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/whatever", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("nil handler 应回退到 404, got %d", rec.Code)
	}
}

func TestResponseRecorder(t *testing.T) {
	rec := httptest.NewRecorder()
	rr := newResponseRecorder(rec)
	if rr.status != http.StatusOK {
		t.Errorf("初始状态码 = %d, want %d", rr.status, http.StatusOK)
	}

	n, err := rr.Write([]byte("hello"))
	if err != nil || n != 5 {
		t.Fatalf("Write() = (%d, %v), want (5, nil)", n, err)
	}
	if rr.status != http.StatusOK || rr.bytes != 5 {
		t.Errorf("隐式写头后 status=%d bytes=%d, want 200/5", rr.status, rr.bytes)
	}

	// 状态码已下发，后续 WriteHeader 不应改写。
	rr.WriteHeader(http.StatusCreated)
	if rr.status != http.StatusOK {
		t.Errorf("重复 WriteHeader 改写了状态码: %d", rr.status)
	}
	if rr.Unwrap() != http.ResponseWriter(rec) {
		t.Error("Unwrap() 应返回底层 ResponseWriter")
	}

	// 通过 http.ResponseController 仍能访问底层能力。
	controller := http.NewResponseController(rr)
	if err := controller.Flush(); err != nil {
		t.Errorf("Flush() error = %v", err)
	}
}

func TestClientIP(t *testing.T) {
	tests := []struct {
		name       string
		headers    map[string]string
		remoteAddr string
		want       string
	}{
		{"X-Forwarded-For 取最左侧", map[string]string{"X-Forwarded-For": "1.2.3.4, 5.6.7.8"}, "9.9.9.9:1234", "1.2.3.4"},
		{"回退到 X-Real-IP", map[string]string{"X-Real-IP": "10.0.0.1"}, "9.9.9.9:1234", "10.0.0.1"},
		{"X-Forwarded-For 优先于 X-Real-IP", map[string]string{"X-Forwarded-For": "1.2.3.4", "X-Real-IP": "10.0.0.1"}, "9.9.9.9:1234", "1.2.3.4"},
		{"使用 RemoteAddr 主机部分", nil, "9.9.9.9:1234", "9.9.9.9"},
		{"RemoteAddr 不含端口时原样返回", nil, "unix-socket", "unix-socket"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = tt.remoteAddr
			for k, v := range tt.headers {
				r.Header.Set(k, v)
			}
			if got := ClientIP(r); got != tt.want {
				t.Errorf("ClientIP() = %q, want %q", got, tt.want)
			}
		})
	}
	if got := ClientIP(nil); got != "" {
		t.Errorf("ClientIP(nil) = %q, want 空串", got)
	}
}
