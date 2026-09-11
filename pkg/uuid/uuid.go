// Package uuid 提供 RFC 4122 v4 版本 UUID 的最小实现。
//
// 标准库未内置 UUID，社区通用做法是引入 github.com/google/uuid。本包在保持
// 相同调用语义（New / NewString / Parse）的前提下仅使用 crypto/rand 实现，
// 使项目零第三方依赖即可构建；若后续切换到 google/uuid，只需替换本包实现。
package uuid

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
)

// Size 是 UUID 的字节长度。
const Size = 16

// 规范字符串形式的长度与分隔符位置。
const (
	stringSize   = 36
	dash1        = 8
	dash2        = 13
	dash3        = 18
	dash4        = 23
	versionShift = 4
	variantShift = 6
)

// ErrInvalidFormat 表示字符串不是合法的 UUID 表示形式。
var ErrInvalidFormat = errors.New("uuid: invalid format")

// UUID 是 128 位通用唯一标识符。
type UUID [Size]byte

// New 基于加密安全随机源生成一个 v4 UUID。
func New() (UUID, error) {
	var u UUID
	if _, err := rand.Read(u[:]); err != nil {
		return UUID{}, fmt.Errorf("uuid: read random bytes: %w", err)
	}
	u[6] = (u[6] & 0x0f) | 0x40 // version 4
	u[8] = (u[8] & 0x3f) | 0x80 // variant RFC 4122
	return u, nil
}

// MustNew 与 New 相同，但在随机源不可用时 panic。crypto/rand 失败属于不可恢复错误。
func MustNew() UUID {
	u, err := New()
	if err != nil {
		panic(err)
	}
	return u
}

// NewString 生成 UUID 并返回其规范字符串形式。
func NewString() string {
	return MustNew().String()
}

// String 返回形如 550e8400-e29b-41d4-a716-446655440000 的规范表示。
func (u UUID) String() string {
	var buf [stringSize]byte
	hex.Encode(buf[0:8], u[0:4])
	buf[dash1] = '-'
	hex.Encode(buf[9:13], u[4:6])
	buf[dash2] = '-'
	hex.Encode(buf[14:18], u[6:8])
	buf[dash3] = '-'
	hex.Encode(buf[19:23], u[8:10])
	buf[dash4] = '-'
	hex.Encode(buf[24:36], u[10:16])
	return string(buf[:])
}

// Version 返回 UUID 版本号，v4 随机 UUID 恒为 4。
func (u UUID) Version() int {
	return int(u[6] >> versionShift)
}

// IsZero 报告 UUID 是否为全零值。
func (u UUID) IsZero() bool {
	return u == UUID{}
}

// Parse 解析 36 位带连字符或 32 位纯十六进制的 UUID 字符串。
func Parse(s string) (UUID, error) {
	var u UUID
	switch len(s) {
	case stringSize:
		if s[dash1] != '-' || s[dash2] != '-' || s[dash3] != '-' || s[dash4] != '-' {
			return UUID{}, ErrInvalidFormat
		}
		s = s[0:8] + s[9:13] + s[14:18] + s[19:23] + s[24:36]
	case 32:
	default:
		return UUID{}, ErrInvalidFormat
	}
	if _, err := hex.Decode(u[:], []byte(s)); err != nil {
		return UUID{}, fmt.Errorf("uuid: parse %q: %w", s, err)
	}
	return u, nil
}

// Validate 报告 s 是否为合法 UUID 字符串。
func Validate(s string) bool {
	_, err := Parse(s)
	return err == nil
}
