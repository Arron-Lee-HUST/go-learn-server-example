package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// DefaultMaxBodyBytes 是请求体默认上限：1 MiB。
const DefaultMaxBodyBytes int64 = 1 << 20

// DecodeJSON 解析请求体中的 JSON 到 dst。
//
// 安全约束：
//   - 通过 http.MaxBytesReader 限制体积，防止超大请求打爆内存；
//   - 通过 DisallowUnknownFields 拒绝未知字段，避免拼写错误的参数被静默忽略；
//   - 校验尾部是否还有多余内容，拒绝「一个请求体塞多个 JSON 文档」的情况。
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	if r == nil || r.Body == nil {
		return BadRequest("request body is required")
	}
	if dst == nil {
		return errors.New("httpx: DecodeJSON destination must not be nil")
	}
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBodyBytes
	}

	body := http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		switch {
		case errors.As(err, &maxErr):
			return PayloadTooLarge("request body must not exceed %d bytes", maxErr.Limit)
		case errors.Is(err, io.EOF):
			return BadRequest("request body is required")
		default:
			return BadRequest("invalid JSON payload: %s", sanitizeDecodeError(err))
		}
	}

	// 尾部若仍有内容，说明请求体不是单个 JSON 文档。
	if err := dec.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
		return BadRequest("request body must contain exactly one JSON value")
	}
	return nil
}

// sanitizeDecodeError 截断 JSON 解析错误，避免把完整请求体回显给客户端。
func sanitizeDecodeError(err error) string {
	const maxLen = 160
	msg := err.Error()
	if len(msg) > maxLen {
		return msg[:maxLen] + "...(truncated)"
	}
	return fmt.Sprintf("%s", msg)
}
