package valid

import (
	"errors"
	"regexp"
	"strings"
	"testing"
)

func TestErrReturnsRealNilWhenValid(t *testing.T) {
	v := New("ok")
	v.Required("name", " 张三 ")
	v.Email("email", "zhangsan@example.com")

	// 关键点：必须返回真正的 nil，而不是「类型非 nil 但内容为空」的 Errors，
	// 否则 if err != nil 会误判为失败。
	if err := v.Err(); err != nil {
		t.Fatalf("Err() = %v, want nil", err)
	}
	if v.Len() != 0 {
		t.Errorf("Len() = %d, want 0", v.Len())
	}
	if got := v.Target(); got != "ok" {
		t.Errorf("Target() = %q, want %q", got, "ok")
	}
}

func TestAccumulatesAllFieldErrors(t *testing.T) {
	v := New("CreateUserRequest")
	v.Required("name", "   ")
	v.Required("email", "")
	v.InRange("page", -1, 1, 100)

	err := v.Err()
	if err == nil {
		t.Fatal("Err() = nil, 期望收集到 3 条错误")
	}
	fields := FieldsOrNil(err)
	if len(fields) != 3 {
		t.Fatalf("字段错误数 = %d, want 3 (err=%v)", len(fields), err)
	}
	if !strings.Contains(err.Error(), "name") || !strings.Contains(err.Error(), "email") {
		t.Errorf("Error() = %q, 应包含全部字段名", err.Error())
	}
	if !errors.Is(err, ErrInvalidInput) {
		t.Error("errors.Is(err, ErrInvalidInput) = false, want true")
	}
}

func TestRuneLengthCountsRunesNotBytes(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		min     int
		max     int
		wantErr bool
	}{
		{"空值跳过", "", 1, 5, false},
		{"中文按字符计数", "张三丰", 1, 3, false},
		{"超出上限", "张三丰丰", 1, 3, true},
		{"低于下限", "张", 2, 3, true},
		{"字节数不等于字符数", "abc", 1, 3, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := New("t")
			v.RuneLength("name", tt.value, tt.min, tt.max)
			if gotErr := v.Err() != nil; gotErr != tt.wantErr {
				t.Errorf("RuneLength(%q, %d, %d) error = %v, wantErr %v",
					tt.value, tt.min, tt.max, v.Err(), tt.wantErr)
			}
		})
	}
}

func TestRuneLengthRejectsInvertedRange(t *testing.T) {
	v := New("t")
	v.RuneLength("name", "abc", 5, 1)
	if v.Err() == nil {
		t.Error("min > max 时应报告规则错误")
	}
}

func TestEmail(t *testing.T) {
	valid := []string{"a@b.co", "zhangsan@example.com", "user.name+tag@sub.domain.cn"}
	invalid := []string{
		"plainaddress", "@no-local.com", "no-at-sign",
		"a@b", "user@localhost", "张三@例え.com",
		"user name@example.com", "user@-bad.com", "user@bad-.com",
		"user@exa mple.com", "@", "user@",
	}

	for _, in := range valid {
		v := New("t")
		v.Email("email", in)
		if err := v.Err(); err != nil {
			t.Errorf("Email(%q) 应通过，实际错误: %v", in, err)
		}
	}
	for _, in := range invalid {
		v := New("t")
		v.Email("email", in)
		if v.Err() == nil {
			t.Errorf("Email(%q) 应失败", in)
		}
	}

	// 空值由 Required 负责，Email 直接跳过。
	v := New("t")
	v.Email("email", "")
	if v.Err() != nil {
		t.Error("Email 对空值应跳过校验")
	}
}

func TestOneOf(t *testing.T) {
	v := New("t")
	v.OneOf("status", "active", "active", "inactive")
	v.OneOf("status", "", "active", "inactive") // 空值跳过
	if err := v.Err(); err != nil {
		t.Errorf("OneOf 合法取值应通过: %v", err)
	}

	v = New("t")
	v.OneOf("status", "deleted", "active", "inactive")
	err := v.Err()
	if err == nil {
		t.Fatal("OneOf 非法取值应失败")
	}
	if !strings.Contains(err.Error(), "active, inactive") {
		t.Errorf("错误信息应列出可选值，实际: %v", err)
	}
}

func TestNoControlChars(t *testing.T) {
	v := New("t")
	v.NoControlChars("name", "正常文本")
	if v.Err() != nil {
		t.Errorf("正常文本不应报错: %v", v.Err())
	}

	for _, in := range []string{"line1\nline2", "tab\there", "bell\x07"} {
		v = New("t")
		v.NoControlChars("name", in)
		if v.Err() == nil {
			t.Errorf("NoControlChars(%q) 应失败", in)
		}
	}
}

func TestPattern(t *testing.T) {
	re := regexp.MustCompile("^[A-Z]{3}-[0-9]{4}$")

	v := New("t")
	v.Pattern("code", "ABC-1234", re, "需形如 ABC-1234")
	if v.Err() != nil {
		t.Errorf("合法值不应报错: %v", v.Err())
	}

	v = New("t")
	v.Pattern("code", "abc-1234", re, "需形如 ABC-1234")
	err := v.Err()
	if err == nil {
		t.Fatal("非法值应报错")
	}
	if !strings.Contains(err.Error(), "需形如 ABC-1234") {
		t.Errorf("应使用自定义提示，实际: %v", err)
	}

	// 空值与 nil 正则都应跳过。
	v = New("t")
	v.Pattern("code", "", re, "")
	v.Pattern("code", "anything", nil, "")
	if v.Err() != nil {
		t.Errorf("空值/nil 正则应跳过: %v", v.Err())
	}
}

func TestFieldsOrNil(t *testing.T) {
	if got := FieldsOrNil(nil); got != nil {
		t.Errorf("FieldsOrNil(nil) = %v, want nil", got)
	}
	if got := FieldsOrNil(errors.New("plain")); got != nil {
		t.Errorf("FieldsOrNil(普通错误) = %v, want nil", got)
	}

	v := New("t")
	v.Required("name", "")
	fields := FieldsOrNil(v.Err())
	if len(fields) != 1 || fields[0].Field != "name" {
		t.Errorf("FieldsOrNil() = %v, want 单条 name 错误", fields)
	}
}

func TestFieldErrorMessage(t *testing.T) {
	fe := FieldError{Field: "email", Message: "邮箱格式不正确"}
	if got := fe.Error(); got != "email: 邮箱格式不正确" {
		t.Errorf("Error() = %q", got)
	}
}

func TestAddAppendsCustomError(t *testing.T) {
	v := New("t")
	v.Add("page", "不能为负数，当前 %d", -3)
	err := v.Err()
	if err == nil || !strings.Contains(err.Error(), "不能为负数，当前 -3") {
		t.Errorf("Add 应格式化并追加错误，实际: %v", err)
	}
}
