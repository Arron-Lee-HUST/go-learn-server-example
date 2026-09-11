// Package controller 是 MVC 中的 C（Controller）层：
// 负责解析 HTTP 请求、校验入参、调用 Service 完成业务用例，最后交给 View 渲染响应。
//
// 本层的纪律：
//   - 不写业务规则（唯一性、状态机等一律下沉到 service / model）；
//   - 不直接访问 repository；
//   - 不手工拼装 JSON 或 HTML，全部通过 view 输出；
//   - 每个 handler 都遵循「解码 -> 校验 -> 调用 -> 渲染」四段式，保持轻薄可读。
package controller

import (
	"context"
	"errors"
	"net/http"

	"example.com/server/internal/model"
	"example.com/server/pkg/httpx"
	"example.com/server/pkg/valid"
)

// Registrar 是所有控制器统一实现的路由注册契约，
// 使 router 包可以用同一种方式装配任意数量的控制器。
type Registrar interface {
	Register(mux *http.ServeMux)
}

// toHTTPError 把领域层与服务层的错误映射为可安全返回给客户端的 HTTP 错误。
//
// 映射规则集中在此处，因此 service 与 model 完全不需要知道 HTTP 状态码；
// 新增领域错误时只需在这里补一个 case。
//
// 判定顺序有意为之：先判更具体的错误（如 ErrUserEmailExists），
// 再判更宽泛的错误（如 ErrConflict），因为前者包装了后者。
func toHTTPError(err error) *httpx.Error {
	if err == nil {
		return nil
	}

	// 已经是 HTTP 错误（例如请求体解析失败）时原样返回，保留其中的字段明细。
	var httpErr *httpx.Error
	if errors.As(err, &httpErr) {
		return httpErr
	}

	switch {
	case errors.Is(err, valid.ErrInvalidInput):
		return httpx.Wrap(err, http.StatusBadRequest, httpx.CodeBadRequest, "request validation failed")
	case errors.Is(err, model.ErrUserEmailExists):
		return httpx.Wrap(err, http.StatusConflict, httpx.CodeConflict, "email already registered")
	case errors.Is(err, model.ErrUserStatusIllegal):
		return httpx.Wrap(err, http.StatusConflict, httpx.CodeConflict, "illegal user status transition")
	case errors.Is(err, model.ErrUserNotFound):
		return httpx.Wrap(err, http.StatusNotFound, httpx.CodeNotFound, "user not found")
	case errors.Is(err, model.ErrNotFound):
		return httpx.Wrap(err, http.StatusNotFound, httpx.CodeNotFound, "resource not found")
	case errors.Is(err, model.ErrConflict):
		return httpx.Wrap(err, http.StatusConflict, httpx.CodeConflict, "resource conflict")
	case errors.Is(err, model.ErrInvalid):
		return httpx.Wrap(err, http.StatusUnprocessableEntity, httpx.CodeUnprocessable, "invalid request payload")
	case errors.Is(err, context.DeadlineExceeded):
		return httpx.Wrap(err, http.StatusGatewayTimeout, httpx.CodeTimeout, "upstream timeout")
	case errors.Is(err, context.Canceled):
		return httpx.Wrap(err, http.StatusServiceUnavailable, httpx.CodeUnavailable, "request canceled")
	default:
		// 未识别的错误一律按 500 处理，内部原因只进日志、不外泄。
		return httpx.Wrap(err, http.StatusInternalServerError, httpx.CodeInternal, "internal server error")
	}
}
