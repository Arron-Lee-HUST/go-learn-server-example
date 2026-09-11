package dto

import (
	"net/url"
	"strconv"
	"time"

	"example.com/server/internal/model"
)

// PageData 是所有 HTML 页面共享的基础数据。
//
// 各页面数据结构内嵌本类型，因此 layout.html 可以无条件访问导航与页脚所需字段。
type PageData struct {
	Title     string
	AppName   string
	Env       string
	APIPrefix string
	Version   string
	RequestID string
	Path      string
	Year      int
	Now       time.Time
}

// EndpointDoc 描述一个对外接口，用于首页与文档展示。
type EndpointDoc struct {
	Method  string
	Path    string
	Summary string
	Example string
}

// LayerDoc 描述一个架构分层，用于首页说明 MVC 依赖方向。
type LayerDoc struct {
	Name    string
	Package string
	Duty    string
}

// HomePageData 是首页（View 层的 HTML 演示）数据。
type HomePageData struct {
	PageData
	Statistics model.UserStatistics
	Endpoints  []EndpointDoc
	Layers     []LayerDoc
	CurlHints  []string
	GoVersion  string
	Driver     string
}

// UsersPageData 是用户列表页数据。
type UsersPageData struct {
	PageData
	Users      []UserResponse
	Statistics model.UserStatistics
	Statuses   []string
	SortFields []string

	Keyword string
	Status  string
	SortBy  string
	Order   string

	Total   int
	Page    int
	Size    int
	Pages   int
	HasPrev bool
	HasNext bool

	// Notice 是页面顶部的一次性提示文案，例如表单创建成功后的反馈。
	Notice string
}

// PrevPage 返回上一页页码，已在第一页时返回 1。
func (d UsersPageData) PrevPage() int {
	if d.Page <= 1 {
		return 1
	}
	return d.Page - 1
}

// NextPage 返回下一页页码，已在末页时返回当前页。
func (d UsersPageData) NextPage() int {
	if d.Pages == 0 || d.Page >= d.Pages {
		return d.Page
	}
	return d.Page + 1
}

// QueryString 构造保留当前过滤与排序条件的分页查询串。
//
// 通过 url.Values 编码而非字符串拼接，可自动处理中文关键字与特殊字符的转义。
func (d UsersPageData) QueryString(page int) string {
	q := url.Values{}
	if page > 1 {
		q.Set("page", strconv.Itoa(page))
	}
	if d.Size > 0 {
		q.Set("page_size", strconv.Itoa(d.Size))
	}
	if d.Keyword != "" {
		q.Set("keyword", d.Keyword)
	}
	if d.Status != "" {
		q.Set("status", d.Status)
	}
	if d.SortBy != "" && d.SortBy != model.DefaultSortField {
		q.Set("sort_by", d.SortBy)
	}
	if d.Order != "" {
		q.Set("order", d.Order)
	}
	if encoded := q.Encode(); encoded != "" {
		return "?" + encoded
	}
	return ""
}

// ErrorPageData 是 HTML 错误页数据。
type ErrorPageData struct {
	PageData
	Status  int
	Code    int
	Message string
	Hint    string
}
