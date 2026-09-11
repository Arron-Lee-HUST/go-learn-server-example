// Package dto 定义 HTTP 边界上的数据传输对象：请求体、查询参数与响应体。
//
// 为什么要与领域模型分离：
//   - 领域模型可以自由演进而不破坏对外契约；
//   - 出参可按需裁剪字段，避免内部状态意外泄露；
//   - 请求校验集中在 DTO，Controller 因此保持轻薄。
//
// 依赖方向：dto -> model / pkg，绝不反向依赖 service 或 controller。
package dto

import (
	"example.com/server/pkg/valid"
)

// FieldError 复用 valid.FieldError，避免定义两个语义完全相同的类型。
type FieldError = valid.FieldError

// Envelope 是所有 JSON 接口统一的响应包体。
//
// 约定：
//   - code 为 0 表示成功，非 0 时与 HTTP 状态码语义对应（见 pkg/httpx 的错误码常量）；
//   - data 在出错时省略，errors 仅在字段级校验失败时出现；
//   - request_id 用于串联客户端与服务端日志，排障时优先提供该值。
type Envelope struct {
	Code      int          `json:"code"`
	Message   string       `json:"message"`
	Data      any          `json:"data,omitempty"`
	Errors    []FieldError `json:"errors,omitempty"`
	RequestID string       `json:"request_id,omitempty"`
	Timestamp int64        `json:"timestamp"`
}

// HealthResponse 是存活探针的响应体。
type HealthResponse struct {
	Status    string      `json:"status"`
	Version   string      `json:"version"`
	Commit    string      `json:"commit"`
	Date      string      `json:"date"`
	GoVersion string      `json:"go_version"`
	Platform  string      `json:"platform"`
	Uptime    string      `json:"uptime"`
	Checks    []CheckItem `json:"checks,omitempty"`
}

// CheckItem 是就绪探针中单个依赖的检查结果。
type CheckItem struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}

// 探针状态取值。
const (
	StatusOK   = "ok"
	StatusFail = "fail"
)
