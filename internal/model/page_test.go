package model

import (
	"strings"
	"testing"
)

func TestNewPageCalculatesPages(t *testing.T) {
	tests := []struct {
		name      string
		total     int
		page      int
		size      int
		wantPages int
	}{
		{"空结果", 0, 1, 20, 0},
		{"恰好一页", 20, 1, 20, 1},
		{"多出一页", 21, 1, 20, 2},
		{"整除", 40, 2, 20, 2},
		{"有余数", 41, 2, 20, 3},
		{"size 为 0 时不计算页数", 10, 1, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewPage([]int{1, 2, 3}, tt.total, tt.page, tt.size)
			if p.Pages != tt.wantPages {
				t.Errorf("Pages = %d, want %d", p.Pages, tt.wantPages)
			}
			if p.Total != tt.total || p.Page != tt.page || p.Size != tt.size {
				t.Errorf("分页元信息不一致: %+v", p)
			}
		})
	}
}

func TestNewPageReplacesNilItemsWithEmptySlice(t *testing.T) {
	p := NewPage[string](nil, 0, 1, 20)
	if p.Items == nil {
		t.Error("Items 为 nil 时应替换为空切片，避免 JSON 输出 null")
	}
	if len(p.Items) != 0 {
		t.Errorf("Items 长度 = %d, want 0", len(p.Items))
	}
}

func TestPageNavigationHelpers(t *testing.T) {
	mid := NewPage([]int{}, 100, 2, 10) // 共 10 页
	if !mid.HasNext() || !mid.HasPrev() {
		t.Error("中间页应同时存在上一页与下一页")
	}
	if got := mid.Offset(); got != 10 {
		t.Errorf("Offset() = %d, want 10", got)
	}

	first := NewPage([]int{}, 100, 1, 10)
	if first.HasPrev() {
		t.Error("第一页不应有上一页")
	}
	last := NewPage([]int{}, 100, 10, 10)
	if last.HasNext() {
		t.Error("最后一页不应有下一页")
	}

	// 防御：page < 1 时 Offset 不应为负。
	if got := (Page[int]{Page: 0, Size: 10}).Offset(); got != 0 {
		t.Errorf("Offset() = %d, want 0", got)
	}
}

func TestMapPreservesPagingMetadata(t *testing.T) {
	src := NewPage([]int{1, 2, 3}, 30, 2, 3)
	got := Map(src, func(n int) string { return strings.Repeat("x", n) })

	if strings.Join(got.Items, ",") != "x,xx,xxx" {
		t.Errorf("Items = %v", got.Items)
	}
	if got.Total != 30 || got.Page != 2 || got.Size != 3 || got.Pages != 10 {
		t.Errorf("分页元信息应原样保留: %+v", got)
	}

	// 空分页转换后 Items 不应为 nil。
	empty := Map(NewPage[int](nil, 0, 1, 10), func(n int) string { return "" })
	if empty.Items == nil {
		t.Error("空分页 Map 后 Items 不应为 nil")
	}
}

func TestNormalizePaging(t *testing.T) {
	tests := []struct {
		name                 string
		page, size, def, max int
		wantPage, wantSize   int
	}{
		{"常规取值", 3, 25, 20, 100, 3, 25},
		{"page 为 0 回退到 1", 0, 25, 20, 100, 1, 25},
		{"page 为负回退到 1", -5, 25, 20, 100, 1, 25},
		{"size 为 0 使用默认值", 1, 0, 20, 100, 1, 20},
		{"size 为负使用默认值", 1, -1, 20, 100, 1, 20},
		{"size 超上限被截断", 1, 5000, 20, 100, 1, 100},
		{"默认值为 0 使用兜底值", 1, 0, 0, 0, 1, 20},
		{"上限为 0 使用兜底值", 1, 500, 20, 0, 1, 100},
		{"默认值大于上限时收敛", 1, 0, 500, 100, 1, 100},
		{"上限超过硬顶时被压低", 1, 100000, 20, 100000, 1, 1000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, size := NormalizePaging(tt.page, tt.size, tt.def, tt.max)
			if page != tt.wantPage || size != tt.wantSize {
				t.Errorf("NormalizePaging(%d, %d, %d, %d) = (%d, %d), want (%d, %d)",
					tt.page, tt.size, tt.def, tt.max, page, size, tt.wantPage, tt.wantSize)
			}
		})
	}
}

func TestParseSortOrder(t *testing.T) {
	tests := []struct {
		in       string
		fallback SortOrder
		want     SortOrder
		wantErr  bool
	}{
		{"", SortDesc, SortDesc, false},
		{"asc", SortDesc, SortAsc, false},
		{"ASC", SortDesc, SortAsc, false},
		{"  desc  ", SortAsc, SortDesc, false},
		{"ascending", SortDesc, SortAsc, false},
		{"descending", SortAsc, SortDesc, false},
		{"sideways", SortDesc, SortDesc, true},
	}
	for _, tt := range tests {
		t.Run("in="+tt.in, func(t *testing.T) {
			got, err := ParseSortOrder(tt.in, tt.fallback)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseSortOrder(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("ParseSortOrder(%q) = %q, want %q", tt.in, got, tt.want)
			}
			if tt.wantErr && !errorIs(err, ErrInvalid) {
				t.Errorf("错误应包装 ErrInvalid，实际 %v", err)
			}
		})
	}
}
