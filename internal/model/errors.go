// Package model 定义领域模型、领域约束与领域错误，是 MVC 架构中 M（Model）层的核心。
//
// 本包处于依赖链最底层：不引入 net/http、不感知 JSON 结构、不依赖任何上层包，
// 因此可以被 repository / service / controller / view 任意一层安全引用。
package model

import (
	"errors"
	"fmt"
)

// 领域层通用错误。上层使用 errors.Is 判定语义后再映射为 HTTP 状态码，
// 领域层自身不感知传输协议细节。
var (
	ErrNotFound          = errors.New("model: not found")
	ErrConflict          = errors.New("model: conflict")
	ErrInvalid           = errors.New("model: invalid")
	ErrIllegalTransition = errors.New("model: illegal state transition")
)

// 用户聚合的具体错误。它们都包装了对应的通用错误，
// 因此 errors.Is(err, model.ErrNotFound) 之类的判定依然成立。
var (
	ErrUserNotFound      = fmt.Errorf("user: %w", ErrNotFound)
	ErrUserEmailExists   = fmt.Errorf("user: email already registered: %w", ErrConflict)
	ErrUserInvalid       = fmt.Errorf("user: %w", ErrInvalid)
	ErrUserStatusIllegal = fmt.Errorf("user status: %w", ErrIllegalTransition)
)

// NewInvalidError 构造包装 ErrInvalid 的错误，便于上层统一映射为 4xx 响应。
func NewInvalidError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}
