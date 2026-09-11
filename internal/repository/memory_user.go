package repository

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"example.com/server/internal/model"
)

// MemoryUserRepository 是 UserRepository 的并发安全内存实现。
//
// 适用于本地开发、演示与单元测试：进程启动即有数据，无需任何外部依赖。
// 三个字段共同维护一致性——byID 是主存储，byEmail 是唯一性索引，
// order 记录插入顺序以保证分页结果稳定，全部由同一把 mu 保护。
type MemoryUserRepository struct {
	mu      sync.RWMutex
	byID    map[string]model.User
	byEmail map[string]string // 归一化邮箱 -> 用户 ID
	order   []string          // 用户 ID 的插入顺序
}

// 编译期断言：确保实现与接口签名始终一致。
var _ UserRepository = (*MemoryUserRepository)(nil)

// NewMemoryUserRepository 创建一个空的内存仓储。
func NewMemoryUserRepository() *MemoryUserRepository {
	return &MemoryUserRepository{
		byID:    make(map[string]model.User),
		byEmail: make(map[string]string),
	}
}

// Create 写入新用户。邮箱唯一性在持有写锁的临界区内校验，因此并发写入不会产生重复账号。
func (r *MemoryUserRepository) Create(ctx context.Context, user *model.User) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if user == nil {
		return fmt.Errorf("%w: user is nil", model.ErrUserInvalid)
	}

	emailKey := model.NormalizeEmail(user.Email)

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, taken := r.byEmail[emailKey]; taken {
		return model.ErrUserEmailExists
	}
	if _, exists := r.byID[user.ID]; exists {
		return fmt.Errorf("%w: user id %s already exists", model.ErrConflict, user.ID)
	}

	r.byID[user.ID] = user.Clone()
	r.byEmail[emailKey] = user.ID
	r.order = append(r.order, user.ID)
	return nil
}

// GetByID 按主键查询用户副本。
func (r *MemoryUserRepository) GetByID(ctx context.Context, id string) (*model.User, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	user, ok := r.byID[id]
	if !ok {
		return nil, fmt.Errorf("%w: id=%s", model.ErrUserNotFound, id)
	}
	clone := user.Clone()
	return &clone, nil
}

// GetByEmail 按归一化邮箱查询用户副本。
func (r *MemoryUserRepository) GetByEmail(ctx context.Context, email string) (*model.User, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	id, ok := r.byEmail[model.NormalizeEmail(email)]
	if !ok {
		return nil, fmt.Errorf("%w: email=%s", model.ErrUserNotFound, model.NormalizeEmail(email))
	}
	user := r.byID[id].Clone()
	return &user, nil
}

// ExistsByEmail 报告邮箱是否已被占用。
func (r *MemoryUserRepository) ExistsByEmail(ctx context.Context, email string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	_, ok := r.byEmail[model.NormalizeEmail(email)]
	return ok, nil
}

// Update 以整体覆盖方式更新用户，并在同一临界区内维护邮箱索引。
func (r *MemoryUserRepository) Update(ctx context.Context, user *model.User) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if user == nil {
		return fmt.Errorf("%w: user is nil", model.ErrUserInvalid)
	}

	newKey := model.NormalizeEmail(user.Email)

	r.mu.Lock()
	defer r.mu.Unlock()

	current, ok := r.byID[user.ID]
	if !ok {
		return fmt.Errorf("%w: id=%s", model.ErrUserNotFound, user.ID)
	}
	if ownerID, taken := r.byEmail[newKey]; taken && ownerID != user.ID {
		return model.ErrUserEmailExists
	}

	oldKey := model.NormalizeEmail(current.Email)
	if oldKey != newKey {
		delete(r.byEmail, oldKey)
	}
	r.byEmail[newKey] = user.ID
	r.byID[user.ID] = user.Clone()
	return nil
}

// Delete 删除用户并同步清理索引与顺序记录。
func (r *MemoryUserRepository) Delete(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	current, ok := r.byID[id]
	if !ok {
		return fmt.Errorf("%w: id=%s", model.ErrUserNotFound, id)
	}

	delete(r.byID, id)
	delete(r.byEmail, model.NormalizeEmail(current.Email))
	r.order = slices.DeleteFunc(r.order, func(v string) bool { return v == id })
	return nil
}

// Count 返回用户总数。
func (r *MemoryUserRepository) Count(ctx context.Context) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	return len(r.byID), nil
}

// List 按条件过滤、排序并分页。
//
// 过滤与排序在读锁内完成快照拷贝，分页切片在释放锁后进行，
// 既保证一致性又尽量缩短临界区。
func (r *MemoryUserRepository) List(ctx context.Context, filter UserListFilter) (model.Page[model.User], error) {
	if err := ctx.Err(); err != nil {
		return model.Page[model.User]{}, err
	}

	// 传入 0/0 让 model 使用统一的兜底默认值，避免默认页大小在多处重复定义。
	page, size := model.NormalizePaging(filter.Page, filter.Size, 0, 0)
	sortBy := filter.SortBy
	if !model.IsSortableField(sortBy) {
		sortBy = model.DefaultSortField
	}
	order := filter.Order
	if order != model.SortAsc && order != model.SortDesc {
		order = model.SortDesc
	}

	r.mu.RLock()
	matched := make([]model.User, 0, len(r.order))
	for _, id := range r.order {
		user, ok := r.byID[id]
		if !ok {
			continue
		}
		if !filter.matches(user) {
			continue
		}
		matched = append(matched, user.Clone())
	}
	r.mu.RUnlock()

	sortUsers(matched, sortBy, order)

	total := len(matched)
	start := (page - 1) * size
	if start > total {
		start = total
	}
	end := min(start+size, total)

	return model.NewPage(matched[start:end], total, page, size), nil
}

// matches 报告用户是否命中过滤条件。
func (f UserListFilter) matches(user model.User) bool {
	if f.Status != "" && user.Status != f.Status {
		return false
	}
	keyword := strings.ToLower(strings.TrimSpace(f.Keyword))
	if keyword == "" {
		return true
	}
	return strings.Contains(strings.ToLower(user.Name), keyword) ||
		strings.Contains(user.Email, keyword)
}

// sortUsers 按指定字段稳定排序；同值时以 ID 兜底，保证分页结果可复现。
func sortUsers(items []model.User, sortBy string, order model.SortOrder) {
	slices.SortStableFunc(items, func(a, b model.User) int {
		var c int
		switch sortBy {
		case model.SortFieldName:
			c = cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		case model.SortFieldEmail:
			c = cmp.Compare(a.Email, b.Email)
		case model.SortFieldUpdated:
			c = a.UpdatedAt.Compare(b.UpdatedAt)
		default: // model.SortFieldCreated
			c = a.CreatedAt.Compare(b.CreatedAt)
		}
		if c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	if order == model.SortDesc {
		slices.Reverse(items)
	}
}
