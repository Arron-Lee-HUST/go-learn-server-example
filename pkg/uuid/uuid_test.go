package uuid

import (
	"regexp"
	"strings"
	"testing"
)

// canonicalPattern 匹配 v4 UUID 的规范字符串形式：版本号固定为 4，变体位为 8/9/a/b。
var canonicalPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestNewStringMatchesCanonicalForm(t *testing.T) {
	for i := 0; i < 100; i++ {
		got := NewString()
		if !canonicalPattern.MatchString(got) {
			t.Fatalf("NewString() = %q, 不符合 v4 UUID 规范形式", got)
		}
	}
}

func TestNewSetsVersionAndVariant(t *testing.T) {
	u, err := New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if got := u.Version(); got != 4 {
		t.Errorf("Version() = %d, want 4", got)
	}
	// 变体位：第 9 字节的高 2 位必须为 10。
	if variant := u[8] >> 6; variant != 2 {
		t.Errorf("variant bits = %d, want 2 (RFC 4122)", variant)
	}
	if u.IsZero() {
		t.Error("IsZero() = true, 随机 UUID 不应为零值")
	}
}

func TestNewStringIsUnique(t *testing.T) {
	const count = 20000
	seen := make(map[string]struct{}, count)
	for i := 0; i < count; i++ {
		id := NewString()
		if _, dup := seen[id]; dup {
			t.Fatalf("第 %d 次生成出现重复 ID: %s", i, id)
		}
		seen[id] = struct{}{}
	}
}

func TestStringRoundTrip(t *testing.T) {
	original := MustNew()
	parsed, err := Parse(original.String())
	if err != nil {
		t.Fatalf("Parse(%q) error = %v", original.String(), err)
	}
	if parsed != original {
		t.Errorf("round trip mismatch: got %s, want %s", parsed, original)
	}
}

func TestParse(t *testing.T) {
	const withDashes = "550e8400-e29b-41d4-a716-446655440000"
	const withoutDashes = "550e8400e29b41d4a716446655440000"

	// hex.Decode 本身大小写不敏感，这与 google/uuid 的行为一致：
	// 输入解析放宽，输出统一小写。
	t.Run("accepts uppercase input", func(t *testing.T) {
		got, err := Parse(strings.ToUpper(withDashes))
		if err != nil {
			t.Fatalf("Parse(大写) error = %v", err)
		}
		if got.String() != withDashes {
			t.Errorf("String() = %q, want 小写规范形式 %q", got.String(), withDashes)
		}
	})

	t.Run("accepts both forms", func(t *testing.T) {
		a, err := Parse(withDashes)
		if err != nil {
			t.Fatalf("Parse(with dashes) error = %v", err)
		}
		b, err := Parse(withoutDashes)
		if err != nil {
			t.Fatalf("Parse(without dashes) error = %v", err)
		}
		if a != b {
			t.Errorf("两种形式解析结果不一致: %s vs %s", a, b)
		}
		if got := a.String(); got != withDashes {
			t.Errorf("String() = %q, want %q", got, withDashes)
		}
	})

	invalid := []string{
		"",
		"not-a-uuid",
		"550e8400-e29b-41d4-a716-44665544000",   // 少一位
		"550e8400-e29b-41d4-a716-4466554400000", // 多一位
		"550e8400e29b41d4a71644665544000z",      // 非法十六进制
		"550e8400_e29b-41d4-a716-446655440000",  // 分隔符错误
	}
	for _, in := range invalid {
		t.Run("rejects/"+in, func(t *testing.T) {
			if _, err := Parse(in); err == nil {
				t.Errorf("Parse(%q) 期望返回错误，实际为 nil", in)
			}
			if Validate(in) {
				t.Errorf("Validate(%q) = true, want false", in)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	if !Validate(NewString()) {
		t.Error("Validate(新生成的 UUID) = false, want true")
	}
	if Validate("") {
		t.Error("Validate(空字符串) = true, want false")
	}
}

func TestZeroUUID(t *testing.T) {
	var u UUID
	if !u.IsZero() {
		t.Error("零值 UUID 的 IsZero() 应为 true")
	}
	if got := u.String(); got != "00000000-0000-0000-0000-000000000000" {
		t.Errorf("零值 String() = %q", got)
	}
}
