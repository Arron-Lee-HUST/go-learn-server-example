package model

import (
	"errors"
	"strings"
	"testing"
)

// errorIs 是 errors.Is 的本地别名，避免在多个测试文件中重复导入。
func errorIs(err, target error) bool { return errors.Is(err, target) }

func TestIsSortableField(t *testing.T) {
	for _, field := range SortableUserFields {
		if !IsSortableField(field) {
			t.Errorf("IsSortableField(%q) = false, want true", field)
		}
	}
	for _, field := range []string{"", "id", "password", "created_at; DROP TABLE users", "CREATED_AT"} {
		if IsSortableField(field) {
			t.Errorf("IsSortableField(%q) = true, want false（必须使用白名单）", field)
		}
	}
}

func TestNormalizeSortField(t *testing.T) {
	tests := []struct {
		in     string
		want   string
		wantOK bool
	}{
		{"", DefaultSortField, true},
		{"   ", DefaultSortField, true},
		{"created_at", SortFieldCreated, true},
		{"  NAME  ", SortFieldName, true},
		{"email", SortFieldEmail, true},
		{"updated_at", SortFieldUpdated, true},
		{"password", DefaultSortField, false},
		{"id", DefaultSortField, false},
	}
	for _, tt := range tests {
		t.Run("in="+tt.in, func(t *testing.T) {
			got, ok := NormalizeSortField(tt.in)
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("NormalizeSortField(%q) = (%q, %v), want (%q, %v)",
					tt.in, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestSortableUserFieldsAreUniqueAndLowercase(t *testing.T) {
	seen := make(map[string]struct{}, len(SortableUserFields))
	for _, field := range SortableUserFields {
		if field != strings.ToLower(field) {
			t.Errorf("排序字段 %q 应为小写", field)
		}
		if _, dup := seen[field]; dup {
			t.Errorf("排序字段 %q 重复", field)
		}
		seen[field] = struct{}{}
	}
	if _, ok := seen[DefaultSortField]; !ok {
		t.Errorf("默认排序字段 %q 必须出现在白名单中", DefaultSortField)
	}
}

func TestUserStatisticsCountOf(t *testing.T) {
	stats := UserStatistics{
		Total:    5,
		ByStatus: map[string]int{"active": 3, "inactive": 1, "disabled": 1},
	}
	if got := stats.CountOf(UserStatusActive); got != 3 {
		t.Errorf("CountOf(active) = %d, want 3", got)
	}
	if got := stats.CountOf(UserStatusDisabled); got != 1 {
		t.Errorf("CountOf(disabled) = %d, want 1", got)
	}

	var zero UserStatistics
	if got := zero.CountOf(UserStatusActive); got != 0 {
		t.Errorf("零值统计的 CountOf() = %d, want 0", got)
	}
}
