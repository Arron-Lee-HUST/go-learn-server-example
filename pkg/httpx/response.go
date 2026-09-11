package httpx

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// ContentTypeJSON 是本项目统一使用的 JSON 媒体类型。
const ContentTypeJSON = "application/json; charset=utf-8"

// WriteJSON 将 body 序列化为 JSON 并按 status 写出。
//
// 先完成序列化再写响应头：一旦 Marshal 失败就不会产生「已发送 200 但响应体为空」的半成品响应。
func WriteJSON(w http.ResponseWriter, status int, body any) error {
	if w == nil {
		return fmt.Errorf("httpx: nil ResponseWriter")
	}
	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("httpx: marshal response: %w", err)
	}
	h := w.Header()
	h.Set("Content-Type", ContentTypeJSON)
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("httpx: write response: %w", err)
	}
	return nil
}

// WriteNoContent 写出 204，并确保响应体为空。
func WriteNoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}
