package model

import (
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/server/pkg/uuid"
)

// fixedTime 提供确定性的时间基准，避免测试受系统时钟影响。
func fixedTime() time.Time {
	return time.Date(2026, 9, 10, 8, 30, 0, 0, time.UTC)
}

func validUser(t *testing.T) *User {
	t.Helper()
	u := NewUser("", "张三", "  ZhangSan@Example.COM ", "", fixedTime())
	if err := u.Validate(); err != nil {
		t.Fatalf("构造的基准用户应当合法，实际错误: %v", err)
	}
	return u
}

func TestNewUserAppliesDefaultsAndNormalization(t *testing.T) {
	now := fixedTime()
	u := NewUser("", "  张三  ", "  ZhangSan@Example.COM ", "", now)

	if !uuid.Validate(u.ID) {
		t.Errorf("ID 为空时应自动生成 UUID，实际 %q", u.ID)
	}
	if u.Name != "张三" {
		t.Errorf("Name = %q, 应去除首尾空白", u.Name)
	}
	if u.Email != "zhangsan@example.com" {
		t.Errorf("Email = %q, 应去空白并转小写", u.Email)
	}
	if u.Status != UserStatusActive {
		t.Errorf("Status = %q, 空值应回退到 active", u.Status)
	}
	if !u.CreatedAt.Equal(now) || !u.UpdatedAt.Equal(now) {
		t.Errorf("CreatedAt/UpdatedAt 应等于传入时间: %v / %v", u.CreatedAt, u.UpdatedAt)
	}
}

func TestNewUserKeepsExplicitIDAndStatus(t *testing.T) {
	const id = "6f1e2a34-5b6c-4d7e-8f90-1a2b3c4d5e60"
	u := NewUser(id, "李四", "lisi@example.com", UserStatusDisabled, fixedTime())
	if u.ID != id {
		t.Errorf("ID = %q, want %q", u.ID, id)
	}
	if u.Status != UserStatusDisabled {
		t.Errorf("Status = %q, want disabled", u.Status)
	}
}

func TestNewUserFallsBackOnInvalidStatus(t *testing.T) {
	u := NewUser("", "王五", "wangwu@example.com", UserStatus("deleted"), fixedTime())
	if u.Status != UserStatusActive {
		t.Errorf("非法状态应回退到 active，实际 %q", u.Status)
	}
}

func TestNewUserNormalizesToUTC(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	local := time.Date(2026, 9, 10, 16, 0, 0, 0, loc)
	u := NewUser("", "赵六", "zhaoliu@example.com", UserStatusActive, local)
	if u.CreatedAt.Location() != time.UTC {
		t.Errorf("CreatedAt 应统一为 UTC，实际 %v (%v)", u.CreatedAt, u.CreatedAt.Location())
	}
}

func TestNormalizeEmail(t *testing.T) {
	tests := []struct{ in, want string }{
		{"  Alice@Example.COM ", "alice@example.com"},
		{"bob@example.com", "bob@example.com"},
		{"", ""},
		{"\tCAROL@X.IO\n", "carol@x.io"},
	}
	for _, tt := range tests {
		if got := NormalizeEmail(tt.in); got != tt.want {
			t.Errorf("NormalizeEmail(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestUserValidate(t *testing.T) {
	tests := []struct {
		name      string
		mutate    func(*User)
		wantField string
	}{
		{"ID 为空", func(u *User) { u.ID = "" }, "id"},
		{"ID 非 UUID", func(u *User) { u.ID = "not-a-uuid" }, "id"},
		{"Name 为空", func(u *User) { u.Name = "   " }, "name"},
		{"Name 过长", func(u *User) { u.Name = strings.Repeat("张", UserNameMaxRunes+1) }, "name"},
		{"Name 含换行", func(u *User) { u.Name = "a\nb" }, "name"},
		{"Email 为空", func(u *User) { u.Email = "" }, "email"},
		{"Email 格式错误", func(u *User) { u.Email = "not-an-email" }, "email"},
		{"Email 过长", func(u *User) { u.Email = strings.Repeat("a", UserEmailMaxRunes-10) + "@example.com" }, "email"},
		{"Status 非法", func(u *User) { u.Status = UserStatus("deleted") }, "status"},
		{"CreatedAt 为零值", func(u *User) { u.CreatedAt = time.Time{} }, "created_at"},
		{"UpdatedAt 早于 CreatedAt", func(u *User) { u.UpdatedAt = u.CreatedAt.Add(-time.Hour) }, "updated_at"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := validUser(t)
			tt.mutate(u)

			err := u.Validate()
			if err == nil {
				t.Fatalf("Validate() = nil, 期望报告 %s 字段错误", tt.wantField)
			}
			if !errors.Is(err, ErrInvalid) || !errors.Is(err, ErrUserInvalid) {
				t.Errorf("错误应包装 ErrInvalid，实际 %v", err)
			}
			if !strings.Contains(err.Error(), tt.wantField) {
				t.Errorf("错误信息应包含字段名 %q，实际: %v", tt.wantField, err)
			}
		})
	}
}

func TestUserValidateNilReceiver(t *testing.T) {
	var u *User
	if err := u.Validate(); !errors.Is(err, ErrUserInvalid) {
		t.Errorf("nil 用户的 Validate() = %v, want ErrUserInvalid", err)
	}
}

func TestUserValidateAccumulatesAllProblems(t *testing.T) {
	u := &User{}
	err := u.Validate()
	if err == nil {
		t.Fatal("空用户应校验失败")
	}
	// 一次校验必须暴露全部问题，而不是修一个报一个。
	for _, field := range []string{"id", "name", "email", "status", "created_at"} {
		if !strings.Contains(err.Error(), field) {
			t.Errorf("错误信息缺少字段 %q，实际: %v", field, err)
		}
	}
}

func TestUserStatusValid(t *testing.T) {
	for _, s := range UserStatuses() {
		if !s.Valid() {
			t.Errorf("%q 应为合法状态", s)
		}
	}
	for _, s := range []UserStatus{"", "deleted", "ACTIVE", "Active"} {
		if s.Valid() {
			t.Errorf("%q 不应为合法状态（状态值大小写敏感）", s)
		}
	}
	if got := UserStatusActive.String(); got != "active" {
		t.Errorf("String() = %q, want active", got)
	}
}

func TestParseUserStatus(t *testing.T) {
	tests := []struct {
		in      string
		want    UserStatus
		wantErr bool
	}{
		{"", UserStatusActive, false},
		{"  ACTIVE ", UserStatusActive, false},
		{"inactive", UserStatusInactive, false},
		{"Disabled", UserStatusDisabled, false},
		{"deleted", UserStatusActive, true},
	}
	for _, tt := range tests {
		t.Run("in="+tt.in, func(t *testing.T) {
			got, err := ParseUserStatus(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseUserStatus(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("ParseUserStatus(%q) = %q, want %q", tt.in, got, tt.want)
			}
			if tt.wantErr && !errors.Is(err, ErrInvalid) {
				t.Errorf("错误应包装 ErrInvalid，实际 %v", err)
			}
		})
	}
}

func TestCanTransitionTo(t *testing.T) {
	tests := []struct {
		from, to UserStatus
		want     bool
	}{
		{UserStatusActive, UserStatusActive, true}, // 幂等
		{UserStatusActive, UserStatusInactive, true},
		{UserStatusActive, UserStatusDisabled, true},
		{UserStatusInactive, UserStatusActive, true},
		{UserStatusInactive, UserStatusInactive, true},
		{UserStatusInactive, UserStatusDisabled, true},
		{UserStatusDisabled, UserStatusDisabled, true}, // 幂等：终态重设自身仍成功
		{UserStatusDisabled, UserStatusActive, false},  // 终态不可恢复
		{UserStatusDisabled, UserStatusInactive, false},
		{UserStatus("bogus"), UserStatusActive, false},
		{UserStatusActive, UserStatus("bogus"), false},
	}
	for _, tt := range tests {
		if got := tt.from.CanTransitionTo(tt.to); got != tt.want {
			t.Errorf("%s.CanTransitionTo(%s) = %v, want %v", tt.from, tt.to, got, tt.want)
		}
	}
}

func TestTouchUpdatesOnlyUpdatedAt(t *testing.T) {
	u := validUser(t)
	later := fixedTime().Add(2 * time.Hour)
	u.Touch(later)

	if !u.UpdatedAt.Equal(later) {
		t.Errorf("UpdatedAt = %v, want %v", u.UpdatedAt, later)
	}
	if !u.CreatedAt.Equal(fixedTime()) {
		t.Errorf("CreatedAt 不应被 Touch 修改，实际 %v", u.CreatedAt)
	}

	var nilUser *User
	nilUser.Touch(later) // 不应 panic
}

func TestCloneIsIndependent(t *testing.T) {
	u := validUser(t)
	clone := u.Clone()
	clone.Name = "被修改的名字"
	clone.Status = UserStatusDisabled

	if u.Name == clone.Name || u.Status == clone.Status {
		t.Errorf("Clone 应产生独立副本，原对象被污染: %+v", u)
	}
}

func TestDisplayName(t *testing.T) {
	u := validUser(t)
	if got := u.DisplayName(); got != "张三" {
		t.Errorf("DisplayName() = %q, want 张三", got)
	}
	u.Name = "   "
	if got := u.DisplayName(); got != u.Email {
		t.Errorf("Name 为空时 DisplayName() = %q, want %q", got, u.Email)
	}
}

func TestUserStatusNames(t *testing.T) {
	names := UserStatusNames()
	if len(names) != len(UserStatuses()) {
		t.Fatalf("UserStatusNames() 长度 = %d, want %d", len(names), len(UserStatuses()))
	}
	if strings.Join(names, ",") != "active,inactive,disabled" {
		t.Errorf("UserStatusNames() = %v", names)
	}
}

func TestDomainErrorsAreWrappable(t *testing.T) {
	tests := []struct {
		err    error
		target error
	}{
		{ErrUserNotFound, ErrNotFound},
		{ErrUserEmailExists, ErrConflict},
		{ErrUserInvalid, ErrInvalid},
		{ErrUserStatusIllegal, ErrIllegalTransition},
		{NewInvalidError("boom"), ErrInvalid},
	}
	for _, tt := range tests {
		if !errors.Is(tt.err, tt.target) {
			t.Errorf("errors.Is(%v, %v) = false, want true", tt.err, tt.target)
		}
	}
}
