package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type createUserPayload struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

func newRequest(t *testing.T, body string) (*http.Request, *httptest.ResponseRecorder) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return r, httptest.NewRecorder()
}

func TestDecodeJSONSuccess(t *testing.T) {
	r, w := newRequest(t, `{"name":"张三","email":"zhangsan@example.com"}`)
	var got createUserPayload
	if err := DecodeJSON(w, r, &got, 0); err != nil {
		t.Fatalf("DecodeJSON() error = %v", err)
	}
	if got.Name != "张三" || got.Email != "zhangsan@example.com" {
		t.Errorf("解析结果 = %+v", got)
	}
}

func TestDecodeJSONRejectsUnknownFields(t *testing.T) {
	r, w := newRequest(t, `{"name":"张三","nickname":"zz"}`)
	var got createUserPayload
	err := DecodeJSON(w, r, &got, DefaultMaxBodyBytes)
	if err == nil {
		t.Fatal("含未知字段的请求体应被拒绝")
	}
	httpErr, ok := err.(*Error)
	if !ok {
		t.Fatalf("error 类型 = %T, want *httpx.Error", err)
	}
	if httpErr.Status != http.StatusBadRequest {
		t.Errorf("Status = %d, want 400", httpErr.Status)
	}
}

func TestDecodeJSONRejectsEmptyBody(t *testing.T) {
	r, w := newRequest(t, "")
	r.Body = http.NoBody
	var got createUserPayload
	err := DecodeJSON(w, r, &got, DefaultMaxBodyBytes)
	assertHTTPStatus(t, err, http.StatusBadRequest)
}

func TestDecodeJSONRejectsNilBody(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/users", nil)
	r.Body = nil
	var got createUserPayload
	assertHTTPStatus(t, DecodeJSON(httptest.NewRecorder(), r, &got, 0), http.StatusBadRequest)
}

func TestDecodeJSONRejectsMalformedPayload(t *testing.T) {
	r, w := newRequest(t, `{"name":`)
	var got createUserPayload
	assertHTTPStatus(t, DecodeJSON(w, r, &got, DefaultMaxBodyBytes), http.StatusBadRequest)
}

func TestDecodeJSONEnforcesSizeLimit(t *testing.T) {
	payload := `{"name":"` + strings.Repeat("a", 64) + `","email":"a@b.co"}`
	r, w := newRequest(t, payload)
	var got createUserPayload

	err := DecodeJSON(w, r, &got, 16)
	httpErr, ok := err.(*Error)
	if !ok {
		t.Fatalf("error 类型 = %T, want *httpx.Error", err)
	}
	if httpErr.Status != http.StatusRequestEntityTooLarge {
		t.Errorf("Status = %d, want 413", httpErr.Status)
	}
	if httpErr.Code != CodeTooLarge {
		t.Errorf("Code = %d, want %d", httpErr.Code, CodeTooLarge)
	}
}

func TestDecodeJSONRejectsTrailingContent(t *testing.T) {
	r, w := newRequest(t, `{"name":"a","email":"a@b.co"}{"name":"b","email":"b@c.co"}`)
	var got createUserPayload
	assertHTTPStatus(t, DecodeJSON(w, r, &got, DefaultMaxBodyBytes), http.StatusBadRequest)
}

func TestDecodeJSONRejectsNilDestination(t *testing.T) {
	r, w := newRequest(t, `{}`)
	if err := DecodeJSON(w, r, nil, 0); err == nil {
		t.Error("dst 为 nil 时应返回错误")
	}
}

func TestDecodeJSONTruncatesParserErrorMessage(t *testing.T) {
	// 构造一个会让 encoding/json 报出超长错误信息的请求体。
	r, w := newRequest(t, "{"+strings.Repeat(`"key": value,`, 200))
	var got createUserPayload
	err := DecodeJSON(w, r, &got, DefaultMaxBodyBytes)
	if err == nil {
		t.Fatal("应返回错误")
	}
	if len(err.Error()) > 300 {
		t.Errorf("错误消息过长（%d 字节），可能回显了完整请求体", len(err.Error()))
	}
}

func TestWriteJSON(t *testing.T) {
	w := httptest.NewRecorder()
	if err := WriteJSON(w, http.StatusCreated, map[string]string{"id": "u-1"}); err != nil {
		t.Fatalf("WriteJSON() error = %v", err)
	}
	if w.Code != http.StatusCreated {
		t.Errorf("状态码 = %d, want 201", w.Code)
	}
	if got := w.Header().Get("Content-Type"); got != ContentTypeJSON {
		t.Errorf("Content-Type = %q, want %q", got, ContentTypeJSON)
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if !strings.Contains(w.Body.String(), `"id":"u-1"`) {
		t.Errorf("响应体 = %s", w.Body.String())
	}
}

func TestWriteJSONFailsBeforeWritingHeader(t *testing.T) {
	w := httptest.NewRecorder()
	// channel 无法被 json.Marshal 序列化。
	err := WriteJSON(w, http.StatusOK, make(chan int))
	if err == nil {
		t.Fatal("不可序列化的响应体应返回错误")
	}
	if w.Body.Len() != 0 {
		t.Errorf("序列化失败时不应写出响应体，实际 %q", w.Body.String())
	}
	if got := w.Header().Get("Content-Type"); got != "" {
		t.Errorf("序列化失败时不应设置 Content-Type，实际 %q", got)
	}
}

func TestWriteJSONNilWriter(t *testing.T) {
	if err := WriteJSON(nil, http.StatusOK, nil); err == nil {
		t.Error("nil ResponseWriter 应返回错误")
	}
}

func TestWriteNoContent(t *testing.T) {
	w := httptest.NewRecorder()
	WriteNoContent(w)
	if w.Code != http.StatusNoContent {
		t.Errorf("状态码 = %d, want 204", w.Code)
	}
	if w.Body.Len() != 0 {
		t.Errorf("204 不应有响应体，实际 %q", w.Body.String())
	}
}

// assertHTTPStatus 断言错误为 *Error 且状态码符合预期。
func assertHTTPStatus(t *testing.T, err error, want int) {
	t.Helper()
	if err == nil {
		t.Fatalf("期望返回错误，实际为 nil")
	}
	httpErr, ok := err.(*Error)
	if !ok {
		t.Fatalf("error 类型 = %T, want *httpx.Error", err)
	}
	if httpErr.Status != want {
		t.Errorf("Status = %d, want %d", httpErr.Status, want)
	}
}
