package httpx

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func TestConstructorsSetStatusAndCode(t *testing.T) {
	tests := []struct {
		name       string
		err        *Error
		wantStatus int
		wantCode   int
	}{
		{"BadRequest", BadRequest("bad %s", "input"), http.StatusBadRequest, CodeBadRequest},
		{"Unauthorized", Unauthorized("no token"), http.StatusUnauthorized, CodeUnauthorized},
		{"Forbidden", Forbidden("denied"), http.StatusForbidden, CodeForbidden},
		{"NotFound", NotFound("user %d", 1), http.StatusNotFound, CodeNotFound},
		{"Conflict", Conflict("duplicated"), http.StatusConflict, CodeConflict},
		{"Unprocessable", Unprocessable("semantics"), http.StatusUnprocessableEntity, CodeUnprocessable},
		{"PayloadTooLarge", PayloadTooLarge("too big"), http.StatusRequestEntityTooLarge, CodeTooLarge},
		{"Internal", Internal(), http.StatusInternalServerError, CodeInternal},
		{"Unavailable", Unavailable("draining"), http.StatusServiceUnavailable, CodeUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.err.Status != tt.wantStatus {
				t.Errorf("Status = %d, want %d", tt.err.Status, tt.wantStatus)
			}
			if tt.err.Code != tt.wantCode {
				t.Errorf("Code = %d, want %d", tt.err.Code, tt.wantCode)
			}
			if tt.err.Message == "" {
				t.Error("Message 不应为空")
			}
		})
	}
}

func TestInternalDoesNotLeakDetails(t *testing.T) {
	err := Internal()
	if err.Message != "internal server error" {
		t.Errorf("Internal() 的消息应固定，实际 %q", err.Message)
	}
}

func TestErrorUnwrapPreservesCause(t *testing.T) {
	sentinel := errors.New("db connection refused")
	err := Wrap(sentinel, http.StatusBadGateway, CodeInternal, "upstream failure")

	if !errors.Is(err, sentinel) {
		t.Error("errors.Is 应能穿透 *Error 找到内部原因")
	}
	if got := err.Unwrap(); got != sentinel {
		t.Errorf("Unwrap() = %v, want %v", got, sentinel)
	}
	if err.Error() == "" {
		t.Error("Error() 不应为空")
	}
}

func TestFromError(t *testing.T) {
	t.Run("nil", func(t *testing.T) {
		if got := FromError(nil); got != nil {
			t.Errorf("FromError(nil) = %v, want nil", got)
		}
	})

	t.Run("keeps existing httpx error", func(t *testing.T) {
		original := NotFound("user not found")
		if got := FromError(original); got != original {
			t.Errorf("FromError 应原样返回 *Error，实际 %v", got)
		}
	})

	t.Run("wraps unknown error as 500", func(t *testing.T) {
		cause := errors.New("something unexpected")
		got := FromError(cause)
		if got.Status != http.StatusInternalServerError || got.Code != CodeInternal {
			t.Errorf("got status=%d code=%d, want 500/%d", got.Status, got.Code, CodeInternal)
		}
		if got.Message != "internal server error" {
			t.Errorf("未知错误不应泄露内部信息，实际 message=%q", got.Message)
		}
		if !errors.Is(got, cause) {
			t.Error("应保留原始错误以便日志排查")
		}
	})
}

func TestNilErrorMessage(t *testing.T) {
	var err *Error
	if got := err.Error(); got != "<nil>" {
		t.Errorf("(*Error)(nil).Error() = %q, want <nil>", got)
	}
	if got := err.Unwrap(); got != nil {
		t.Errorf("(*Error)(nil).Unwrap() = %v, want nil", got)
	}
}

func TestRequestIDContext(t *testing.T) {
	ctx := context.Background()
	if got := RequestIDFromContext(ctx); got != "" {
		t.Errorf("空上下文的请求 ID = %q, want 空", got)
	}

	const id = "req-123"
	ctx = WithRequestID(ctx, id)
	if got := RequestIDFromContext(ctx); got != id {
		t.Errorf("RequestIDFromContext() = %q, want %q", got, id)
	}

	// nil 上下文不应 panic。
	//nolint:staticcheck // 有意传入 nil 以验证防御性分支
	if got := RequestIDFromContext(nil); got != "" {
		t.Errorf("nil 上下文的请求 ID = %q, want 空", got)
	}
	//nolint:staticcheck // 有意传入 nil 以验证防御性分支
	if got := WithRequestID(nil, id); got == nil {
		t.Error("WithRequestID(nil, id) 不应返回 nil")
	}
}

func TestErrorCodeConvention(t *testing.T) {
	// 约定：业务码 = HTTP 状态码 * 100 + 序号，成功为 0。
	if CodeOK != 0 {
		t.Errorf("CodeOK = %d, want 0", CodeOK)
	}
	for code, status := range map[int]int{
		CodeBadRequest: http.StatusBadRequest,
		CodeNotFound:   http.StatusNotFound,
		CodeConflict:   http.StatusConflict,
		CodeInternal:   http.StatusInternalServerError,
	} {
		if code/100 != status {
			t.Errorf("业务码 %d 与状态码 %d 不满足约定", code, status)
		}
	}
}
