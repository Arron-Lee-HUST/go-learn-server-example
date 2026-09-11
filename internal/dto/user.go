package dto

import (
	"strings"
	"time"

	"example.com/server/internal/model"
	"example.com/server/pkg/valid"
)

// keywordMaxRunes 限制模糊搜索关键字长度，避免超长输入拖慢扫描。
const keywordMaxRunes = 64

// CreateUserRequest 是 POST {prefix}/users 的请求体。
type CreateUserRequest struct {
	Name   string `json:"name"`
	Email  string `json:"email"`
	Status string `json:"status"`
}

// Normalize 归一化输入：去除首尾空白并统一状态大小写。
// 必须在 Validate 之前调用，使校验规则只需面对规整后的数据。
func (r *CreateUserRequest) Normalize() {
	r.Name = strings.TrimSpace(r.Name)
	r.Email = strings.TrimSpace(r.Email)
	r.Status = strings.ToLower(strings.TrimSpace(r.Status))
}

// Validate 校验请求体，返回聚合后的全部字段错误。
func (r *CreateUserRequest) Validate() error {
	v := valid.New("CreateUserRequest")
	v.Required("name", r.Name)
	v.RuneLength("name", r.Name, model.UserNameMinRunes, model.UserNameMaxRunes)
	v.NoControlChars("name", r.Name)
	v.Required("email", r.Email)
	v.Email("email", r.Email)
	v.RuneLength("email", r.Email, model.UserEmailMinRunes, model.UserEmailMaxRunes)
	v.OneOf("status", r.Status, model.UserStatusNames()...)
	return v.Err()
}

// UpdateUserRequest 是 PUT/PATCH {prefix}/users/{id} 的请求体。
//
// 使用指针字段区分「未提供」与「显式设置为空」，从而实现部分更新语义。
type UpdateUserRequest struct {
	Name   *string `json:"name"`
	Email  *string `json:"email"`
	Status *string `json:"status"`
}

// Normalize 归一化已提供的字段。
func (r *UpdateUserRequest) Normalize() {
	r.Name = normalizePointer(r.Name, strings.TrimSpace)
	r.Email = normalizePointer(r.Email, strings.TrimSpace)
	r.Status = normalizePointer(r.Status, func(s string) string {
		return strings.ToLower(strings.TrimSpace(s))
	})
}

// Validate 校验请求体。至少需要提供一个字段。
func (r *UpdateUserRequest) Validate() error {
	v := valid.New("UpdateUserRequest")
	if r.Name == nil && r.Email == nil && r.Status == nil {
		v.Add("body", "至少需要提供 name、email、status 中的一个字段")
	}
	if r.Name != nil {
		v.Required("name", *r.Name)
		v.RuneLength("name", *r.Name, model.UserNameMinRunes, model.UserNameMaxRunes)
		v.NoControlChars("name", *r.Name)
	}
	if r.Email != nil {
		v.Required("email", *r.Email)
		v.Email("email", *r.Email)
		v.RuneLength("email", *r.Email, model.UserEmailMinRunes, model.UserEmailMaxRunes)
	}
	if r.Status != nil {
		v.Required("status", *r.Status)
		v.OneOf("status", *r.Status, model.UserStatusNames()...)
	}
	return v.Err()
}

// Fields 返回已提供的字段名，用于日志与错误提示。
func (r *UpdateUserRequest) Fields() []string {
	fields := make([]string, 0, 3)
	if r.Name != nil {
		fields = append(fields, "name")
	}
	if r.Email != nil {
		fields = append(fields, "email")
	}
	if r.Status != nil {
		fields = append(fields, "status")
	}
	return fields
}

// ChangeStatusRequest 是 PATCH {prefix}/users/{id}/status 的请求体。
type ChangeStatusRequest struct {
	Status string `json:"status"`
}

// Normalize 归一化状态取值。
func (r *ChangeStatusRequest) Normalize() {
	r.Status = strings.ToLower(strings.TrimSpace(r.Status))
}

// Validate 校验状态取值。
func (r *ChangeStatusRequest) Validate() error {
	v := valid.New("ChangeStatusRequest")
	v.Required("status", r.Status)
	v.OneOf("status", r.Status, model.UserStatusNames()...)
	return v.Err()
}

// ListUsersQuery 是 GET {prefix}/users 的查询参数集合。
//
// 标签由 pkg/httpx.DecodeQuery 解析，支持的类型见该函数文档。
type ListUsersQuery struct {
	Keyword string `query:"keyword"`
	Status  string `query:"status"`
	Page    int    `query:"page"`
	Size    int    `query:"page_size"`
	SortBy  string `query:"sort_by"`
	Order   string `query:"order"`
}

// Normalize 归一化查询参数。
func (q *ListUsersQuery) Normalize() {
	q.Keyword = strings.TrimSpace(q.Keyword)
	q.Status = strings.ToLower(strings.TrimSpace(q.Status))
	q.SortBy = strings.ToLower(strings.TrimSpace(q.SortBy))
	q.Order = strings.ToLower(strings.TrimSpace(q.Order))
}

// Validate 校验查询参数。分页越界不报错，由服务层收敛为合法区间。
func (q *ListUsersQuery) Validate() error {
	v := valid.New("ListUsersQuery")
	v.RuneLength("keyword", q.Keyword, 0, keywordMaxRunes)
	v.NoControlChars("keyword", q.Keyword)
	v.OneOf("status", q.Status, model.UserStatusNames()...)
	v.OneOf("sort_by", q.SortBy, model.SortableUserFields...)
	v.OneOf("order", q.Order, string(model.SortAsc), string(model.SortDesc))
	if q.Page < 0 {
		v.Add("page", "不能为负数，当前 %d", q.Page)
	}
	if q.Size < 0 {
		v.Add("page_size", "不能为负数，当前 %d", q.Size)
	}
	return v.Err()
}

// UserResponse 是用户资源的出参表示。
type UserResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// NewUserResponse 把领域实体转换为出参 DTO。
func NewUserResponse(user model.User) UserResponse {
	return UserResponse{
		ID:        user.ID,
		Name:      user.Name,
		Email:     user.Email,
		Status:    string(user.Status),
		CreatedAt: user.CreatedAt,
		UpdatedAt: user.UpdatedAt,
	}
}

// UserListResponse 是列表接口的 data 字段。
type UserListResponse struct {
	Items []UserResponse `json:"items"`
	Total int            `json:"total"`
	Page  int            `json:"page"`
	Size  int            `json:"size"`
	Pages int            `json:"pages"`
}

// NewUserListResponse 把领域分页结果转换为出参分页结果。
// 这里复用了泛型函数 model.Map，避免手写一遍分页字段拷贝。
func NewUserListResponse(page model.Page[model.User]) UserListResponse {
	mapped := model.Map(page, NewUserResponse)
	return UserListResponse{
		Items: mapped.Items,
		Total: mapped.Total,
		Page:  mapped.Page,
		Size:  mapped.Size,
		Pages: mapped.Pages,
	}
}

// normalizePointer 对可选字符串字段应用归一化函数，nil 保持 nil。
func normalizePointer(p *string, fn func(string) string) *string {
	if p == nil {
		return nil
	}
	normalized := fn(*p)
	return &normalized
}
