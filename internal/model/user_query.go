package model

import "strings"

// 用户列表允许的排序字段。
//
// 采用白名单而非直接拼接调用方输入，可从根本上杜绝排序字段注入。
// 定义在 model 层是因为 dto / service / repository 三层都需要引用它，
// 而 model 是它们唯一的公共下游。
const (
	DefaultSortField = "created_at"
	SortFieldCreated = "created_at"
	SortFieldUpdated = "updated_at"
	SortFieldName    = "name"
	SortFieldEmail   = "email"
)

// SortableUserFields 是排序字段白名单，顺序即文档展示顺序。
var SortableUserFields = []string{SortFieldCreated, SortFieldUpdated, SortFieldName, SortFieldEmail}

// IsSortableField 报告字段是否允许用于排序。
func IsSortableField(field string) bool {
	trimmed := strings.TrimSpace(field)
	for _, f := range SortableUserFields {
		if f == trimmed {
			return true
		}
	}
	return false
}

// NormalizeSortField 归一化排序字段：空值回退到 DefaultSortField。
// 第二个返回值报告原始输入是否合法，便于上层决定是回退还是报错。
func NormalizeSortField(field string) (string, bool) {
	trimmed := strings.ToLower(strings.TrimSpace(field))
	if trimmed == "" {
		return DefaultSortField, true
	}
	if !IsSortableField(trimmed) {
		return DefaultSortField, false
	}
	return trimmed, true
}

// UserStatistics 是用户维度的聚合读模型，供首页与健康检查使用。
type UserStatistics struct {
	Total    int            `json:"total"`
	ByStatus map[string]int `json:"by_status"`
}

// CountOf 返回指定状态的用户数，状态不存在时返回 0。
func (s UserStatistics) CountOf(status UserStatus) int {
	if s.ByStatus == nil {
		return 0
	}
	return s.ByStatus[string(status)]
}
