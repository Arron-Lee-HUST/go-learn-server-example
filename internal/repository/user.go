// Package repository 定义数据访问抽象及其实现，是 MVC 中 M（Model）层的持久化部分。
//
// service 层只依赖本包声明的接口，不感知具体存储介质。因此把内存实现替换为
// MySQL / PostgreSQL（例如 gorm.io/gorm + gorm.io/driver/mysql）时，
// 业务代码与 HTTP 层完全不需要改动，只需新增一个实现并在装配处替换即可。
package repository

import (
	"context"

	"example.com/server/internal/model"
)

// UserListFilter 描述用户列表的查询条件。
type UserListFilter struct {
	Keyword string           // 名称或邮箱的模糊匹配，大小写不敏感
	Status  model.UserStatus // 零值表示不按状态过滤
	Page    int              // 从 1 开始，应先经 model.NormalizePaging 收敛
	Size    int              // 每页条数，应先经 model.NormalizePaging 收敛
	SortBy  string           // 排序字段，取值见 model.SortableUserFields
	Order   model.SortOrder  // 排序方向
}

// UserRepository 是用户数据的持久化契约。
//
// 实现方必须遵守：
//   - 在入口处检查 ctx.Err()，正确传播取消与超时；
//   - 资源不存在时返回包装 model.ErrNotFound 的错误，绝不返回 (nil, nil)；
//   - 唯一性冲突时返回包装 model.ErrConflict 的错误；
//   - 返回的实体是副本，调用方修改不得影响存储内部状态。
type UserRepository interface {
	// Create 写入一个新用户；邮箱已存在时返回 model.ErrUserEmailExists。
	Create(ctx context.Context, user *model.User) error
	// GetByID 按主键查询；不存在时返回 model.ErrUserNotFound。
	GetByID(ctx context.Context, id string) (*model.User, error)
	// GetByEmail 按归一化邮箱查询；不存在时返回 model.ErrUserNotFound。
	GetByEmail(ctx context.Context, email string) (*model.User, error)
	// ExistsByEmail 报告归一化邮箱是否已被占用。
	ExistsByEmail(ctx context.Context, email string) (bool, error)
	// List 按条件分页查询。
	List(ctx context.Context, filter UserListFilter) (model.Page[model.User], error)
	// Update 以整体覆盖方式更新用户；不存在时返回 model.ErrUserNotFound。
	Update(ctx context.Context, user *model.User) error
	// Delete 删除用户；不存在时返回 model.ErrUserNotFound。
	Delete(ctx context.Context, id string) error
	// Count 返回用户总数。
	Count(ctx context.Context) (int, error)
}
