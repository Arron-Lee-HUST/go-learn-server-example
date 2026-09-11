package model

import "strings"

// Page 是通用分页结果容器。
//
// 类型参数 T 受 any 约束，既可以是领域实体（model.User），也可以是出参 DTO，
// 使分页逻辑在仓储层与展示层之间复用同一套结构。
type Page[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
	Page  int `json:"page"`
	Size  int `json:"size"`
	Pages int `json:"pages"`
}

// NewPage 根据明细与总数构造分页结果，并自动计算总页数。
// items 为 nil 时会被替换为空切片，保证 JSON 序列化输出 [] 而非 null。
func NewPage[T any](items []T, total, page, size int) Page[T] {
	if items == nil {
		items = []T{}
	}
	pages := 0
	if size > 0 {
		pages = (total + size - 1) / size
	}
	return Page[T]{Items: items, Total: total, Page: page, Size: size, Pages: pages}
}

// HasNext 报告是否存在下一页。
func (p Page[T]) HasNext() bool { return p.Page < p.Pages }

// HasPrev 报告是否存在上一页。
func (p Page[T]) HasPrev() bool { return p.Page > 1 }

// Offset 返回当前页在完整结果集中的偏移量。
func (p Page[T]) Offset() int {
	if p.Page < 1 {
		return 0
	}
	return (p.Page - 1) * p.Size
}

// Map 逐项转换分页元素并保留分页元信息，常用于把领域实体映射为出参 DTO。
// 第二个类型参数 R 同样受 any 约束。
func Map[T, R any](src Page[T], fn func(T) R) Page[R] {
	items := make([]R, 0, len(src.Items))
	for _, item := range src.Items {
		items = append(items, fn(item))
	}
	return Page[R]{Items: items, Total: src.Total, Page: src.Page, Size: src.Size, Pages: src.Pages}
}

// NormalizePaging 把外部传入的页码与页大小收敛到合法区间，防止错误或恶意的分页参数。
//
//   - page < 1        -> 1
//   - size <= 0       -> defaultSize
//   - size > maxSize  -> maxSize
//   - defaultSize / maxSize 非法时回退到内置兜底值
func NormalizePaging(page, size, defaultSize, maxSize int) (int, int) {
	const (
		fallbackDefault = 20
		fallbackMax     = 100
		hardMax         = 1000
	)
	if defaultSize <= 0 {
		defaultSize = fallbackDefault
	}
	if maxSize <= 0 {
		maxSize = fallbackMax
	}
	if maxSize > hardMax {
		maxSize = hardMax
	}
	if defaultSize > maxSize {
		defaultSize = maxSize
	}
	if page < 1 {
		page = 1
	}
	if size <= 0 {
		size = defaultSize
	}
	if size > maxSize {
		size = maxSize
	}
	return page, size
}

// SortOrder 描述排序方向。
type SortOrder string

// 合法排序方向。
const (
	SortAsc  SortOrder = "asc"
	SortDesc SortOrder = "desc"
)

// ParseSortOrder 解析排序方向：空值回退到 fallback，非法值返回包装 ErrInvalid 的错误。
func ParseSortOrder(s string, fallback SortOrder) (SortOrder, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "":
		return fallback, nil
	case string(SortAsc), "ascending":
		return SortAsc, nil
	case string(SortDesc), "descending":
		return SortDesc, nil
	default:
		return fallback, NewInvalidError("sort order %q must be asc or desc", s)
	}
}
