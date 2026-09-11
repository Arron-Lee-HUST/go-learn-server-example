// Package valid 提供轻量、无反射的入参校验能力。
//
// 设计取舍：go-playground/validator 通过结构体标签 + 反射完成校验，功能全面但
// 依赖较重且错误信息需要额外的翻译层。本包改为「显式调用 + 累积错误」模式：
// 校验逻辑写在 DTO 的 Validate 方法中，可读性高、便于单测、零依赖，且天然
// 支持一次返回全部字段错误，方便前端表单一次性提示。
package valid

import (
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"
)

// ErrInvalidInput 是所有校验失败的哨兵错误，上层可用 errors.Is 判定。
var ErrInvalidInput = errors.New("valid: invalid input")

// FieldError 描述单个字段的校验失败原因。
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Error 实现 error 接口。
func (e FieldError) Error() string {
	return e.Field + ": " + e.Message
}

// Errors 是字段级错误集合，整体作为一个 error 使用。
type Errors []FieldError

// Error 以分号连接全部字段错误。
func (e Errors) Error() string {
	msgs := make([]string, 0, len(e))
	for _, fe := range e {
		msgs = append(msgs, fe.Error())
	}
	return strings.Join(msgs, "; ")
}

// Unwrap 让 errors.Is(err, ErrInvalidInput) 成立。
func (e Errors) Unwrap() error {
	return ErrInvalidInput
}

// Validator 以「累积」方式收集一次请求的全部字段问题。
//
// 所有校验方法都返回自身，支持链式调用。Validator 不是并发安全的，
// 应在单次请求处理内创建并使用。
type Validator struct {
	target string
	errs   Errors
}

// New 创建针对 target（通常是 DTO 名称或字段所属对象）的校验器。
func New(target string) *Validator {
	return &Validator{target: target}
}

// Target 返回被校验对象的名称。
func (v *Validator) Target() string {
	return v.target
}

// Err 在存在字段错误时返回 Errors，否则返回 nil。
//
// 注意：必须先判空再返回，避免把类型非 nil 但内容为空的 Errors 装进 error 接口。
func (v *Validator) Err() error {
	if len(v.errs) == 0 {
		return nil
	}
	return v.errs
}

// Len 返回已收集的错误数量。
func (v *Validator) Len() int {
	return len(v.errs)
}

func (v *Validator) add(field, format string, args ...any) *Validator {
	v.errs = append(v.errs, FieldError{Field: field, Message: fmt.Sprintf(format, args...)})
	return v
}

// Add 追加一条自定义字段错误，用于框架层（如查询参数绑定）报告问题。
func (v *Validator) Add(field, format string, args ...any) *Validator {
	return v.add(field, format, args...)
}

// Required 校验字符串去除首尾空白后非空。
func (v *Validator) Required(field, value string) *Validator {
	if strings.TrimSpace(value) == "" {
		return v.add(field, "不能为空")
	}
	return v
}

// RuneLength 校验字符串的字符（而非字节）长度位于 [min, max] 闭区间内。
// 空值直接跳过，是否必填由 Required 决定，二者组合使用。
func (v *Validator) RuneLength(field, value string, min, max int) *Validator {
	if value == "" {
		return v
	}
	if min > max {
		return v.add(field, "校验规则错误：最小长度不能大于最大长度")
	}
	n := utf8.RuneCountInString(value)
	if n < min || n > max {
		return v.add(field, "长度需为 %d-%d 个字符，当前 %d", min, max, n)
	}
	return v
}

// Email 校验邮箱格式，空值跳过。
//
// 先交给 net/mail 做 RFC 5322 语法解析，再补充工程上必要的约束：
// 域名必须含 TLD、各标签只能是 ASCII 字母数字与连字符、长度受 RFC 限制。
// 仅靠 net/mail 会放过 "a@b" 这类显然不可投递的地址。
func (v *Validator) Email(field, value string) *Validator {
	if value == "" {
		return v
	}
	if !IsEmail(value) {
		return v.add(field, "邮箱格式不正确")
	}
	return v
}

// 邮箱各部分的长度上限，取值来自 RFC 5321 / RFC 5322。
const (
	emailMaxLen      = 254
	emailLocalMaxLen = 64
	emailLabelMaxLen = 63
)

// IsEmail 报告 s 是否为可接受的邮箱地址。
//
// 有意不支持国际化邮箱（IDN / SMTPUTF8）：绝大多数业务系统要求 ASCII 地址，
// 放开反而会让 "张三@例え.com" 这类无法投递的输入通过校验。
func IsEmail(s string) bool {
	if s == "" || len(s) > emailMaxLen {
		return false
	}
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s {
		return false
	}
	local, domain, found := strings.Cut(s, "@")
	if !found || local == "" || domain == "" {
		return false
	}
	if len(local) > emailLocalMaxLen || strings.ContainsAny(local, " \t") {
		return false
	}
	if !strings.Contains(domain, ".") {
		return false // 缺少顶级域，例如 user@localhost
	}
	for _, label := range strings.Split(domain, ".") {
		if !isDomainLabel(label) {
			return false
		}
	}
	return true
}

// isDomainLabel 校验单个域名标签：非空、不超长、仅含 ASCII 字母数字与连字符，且不以连字符开头或结尾。
func isDomainLabel(label string) bool {
	if label == "" || len(label) > emailLabelMaxLen {
		return false
	}
	if label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	for i := 0; i < len(label); i++ {
		c := label[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-':
		default:
			return false
		}
	}
	return true
}

// OneOf 校验取值属于枚举集合，空值跳过。
func (v *Validator) OneOf(field, value string, allowed ...string) *Validator {
	if value == "" {
		return v
	}
	for _, a := range allowed {
		if value == a {
			return v
		}
	}
	return v.add(field, "取值必须是 [%s] 之一", strings.Join(allowed, ", "))
}

// InRange 校验整数位于 [min, max] 闭区间内。
func (v *Validator) InRange(field string, value, min, max int) *Validator {
	if value < min || value > max {
		return v.add(field, "取值需在 %d-%d 之间，当前 %d", min, max, value)
	}
	return v
}

// NoControlChars 拒绝换行、制表符等控制字符，避免日志注入与响应头污染。
func (v *Validator) NoControlChars(field, value string) *Validator {
	if value == "" {
		return v
	}
	for _, r := range value {
		if r == utf8.RuneError {
			continue
		}
		if r < ' ' || r == 0x7f {
			return v.add(field, "不能包含控制字符")
		}
	}
	return v
}

// Pattern 校验字符串匹配正则，空值跳过。
func (v *Validator) Pattern(field, value string, re *regexp.Regexp, hint string) *Validator {
	if value == "" {
		return v
	}
	if re == nil || re.MatchString(value) {
		return v
	}
	if hint == "" {
		hint = "格式不正确"
	}
	return v.add(field, "%s", hint)
}

// FieldsOrNil 从 error 链中提取字段级校验错误，不存在时返回 nil。
func FieldsOrNil(err error) Errors {
	var errs Errors
	if errors.As(err, &errs) {
		return errs
	}
	return nil
}
