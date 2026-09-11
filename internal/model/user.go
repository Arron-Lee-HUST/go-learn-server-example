package model

import (
	"fmt"
	"strings"
	"time"

	"example.com/server/pkg/uuid"
	"example.com/server/pkg/valid"
)

// UserStatus 表示用户账号的生命周期状态。
type UserStatus string

// 合法的用户状态。disabled 为终态，不可再流转。
const (
	UserStatusActive   UserStatus = "active"
	UserStatusInactive UserStatus = "inactive"
	UserStatusDisabled UserStatus = "disabled"
)

// 用户字段的领域约束。集中定义可避免魔法数字散落在各层。
const (
	UserNameMinRunes  = 1
	UserNameMaxRunes  = 64
	UserEmailMinRunes = 3
	UserEmailMaxRunes = 254
)

// UserStatuses 返回全部合法状态，顺序即对外展示顺序。
func UserStatuses() []UserStatus {
	return []UserStatus{UserStatusActive, UserStatusInactive, UserStatusDisabled}
}

// UserStatusNames 返回全部合法状态的字符串形式，用于校验提示与文档。
func UserStatusNames() []string {
	all := UserStatuses()
	names := make([]string, 0, len(all))
	for _, s := range all {
		names = append(names, string(s))
	}
	return names
}

// Valid 报告状态是否合法。
func (s UserStatus) Valid() bool {
	switch s {
	case UserStatusActive, UserStatusInactive, UserStatusDisabled:
		return true
	default:
		return false
	}
}

// String 实现 fmt.Stringer。
func (s UserStatus) String() string { return string(s) }

// ParseUserStatus 把字符串解析为 UserStatus，空值返回 active。
func ParseUserStatus(s string) (UserStatus, error) {
	trimmed := strings.ToLower(strings.TrimSpace(s))
	if trimmed == "" {
		return UserStatusActive, nil
	}
	status := UserStatus(trimmed)
	if !status.Valid() {
		return UserStatusActive, NewInvalidError("user status %q must be one of [%s]",
			s, strings.Join(UserStatusNames(), ", "))
	}
	return status, nil
}

// CanTransitionTo 报告状态机是否允许从 s 流转到 next。
//
//	active   -> inactive | disabled
//	inactive -> active   | disabled
//	disabled -> （终态，不允许任何流转）
func (s UserStatus) CanTransitionTo(next UserStatus) bool {
	if !s.Valid() || !next.Valid() {
		return false
	}
	if s == next {
		return true // 幂等：重复设置为同一状态视为成功
	}
	switch s {
	case UserStatusActive:
		return next == UserStatusInactive || next == UserStatusDisabled
	case UserStatusInactive:
		return next == UserStatusActive || next == UserStatusDisabled
	case UserStatusDisabled:
		return false
	default:
		return false
	}
}

// User 是用户聚合根。
//
// 所有字段均为值类型，因此可以直接按值拷贝来隔离仓储内部状态。
type User struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Email     string     `json:"email"`
	Status    UserStatus `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// NewUser 构造用户实体：归一化邮箱、补齐默认状态、统一创建/更新时间。
// id 为空时自动生成 UUID v4。
func NewUser(id, name, email string, status UserStatus, now time.Time) *User {
	if id == "" {
		id = uuid.NewString()
	}
	if !status.Valid() {
		status = UserStatusActive
	}
	stamp := now.UTC()
	return &User{
		ID:        id,
		Name:      strings.TrimSpace(name),
		Email:     NormalizeEmail(email),
		Status:    status,
		CreatedAt: stamp,
		UpdatedAt: stamp,
	}
}

// NormalizeEmail 归一化邮箱：去除首尾空白并统一小写。
// 归一化后的值同时作为唯一性索引键，避免 Alice@X.com 与 alice@x.com 被视为两个账号。
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// Validate 校验领域不变量，返回聚合后的字段错误（同时包装 ErrUserInvalid）。
func (u *User) Validate() error {
	if u == nil {
		return fmt.Errorf("%w: user is nil", ErrUserInvalid)
	}

	v := valid.New("user")
	v.Required("id", u.ID)
	if u.ID != "" && !uuid.Validate(u.ID) {
		v.Add("id", "必须是合法的 UUID")
	}
	v.Required("name", u.Name)
	v.RuneLength("name", strings.TrimSpace(u.Name), UserNameMinRunes, UserNameMaxRunes)
	v.NoControlChars("name", u.Name)
	v.Required("email", u.Email)
	v.Email("email", u.Email)
	v.RuneLength("email", u.Email, UserEmailMinRunes, UserEmailMaxRunes)
	if !u.Status.Valid() {
		v.Add("status", "必须是 [%s] 之一", strings.Join(UserStatusNames(), ", "))
	}
	if u.CreatedAt.IsZero() {
		v.Add("created_at", "创建时间不能为零值")
	}
	if !u.UpdatedAt.IsZero() && u.UpdatedAt.Before(u.CreatedAt) {
		v.Add("updated_at", "更新时间不能早于创建时间")
	}

	if err := v.Err(); err != nil {
		return fmt.Errorf("%w: %w", ErrUserInvalid, err)
	}
	return nil
}

// Touch 把更新时间刷新为 now（UTC）。
func (u *User) Touch(now time.Time) {
	if u == nil {
		return
	}
	u.UpdatedAt = now.UTC()
}

// Clone 返回实体的副本。User 全部由值类型组成，浅拷贝即为深拷贝。
func (u User) Clone() User { return u }

// DisplayName 返回用于页面展示的名称，name 为空时回退到邮箱。
func (u User) DisplayName() string {
	if strings.TrimSpace(u.Name) != "" {
		return u.Name
	}
	return u.Email
}
