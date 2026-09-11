// Package service 承载业务用例（应用服务层），位于 MVC 的 Controller 与 Model 之间。
//
// 职责边界：
//   - Controller 只做协议转换（HTTP <-> 领域对象），不写业务规则；
//   - Service 编排领域规则、事务边界与日志，不感知 HTTP；
//   - Repository 只负责存取，不含业务判断。
//
// 因此业务规则（邮箱唯一、状态机流转、分页上限）集中在本包，可脱离 HTTP 直接单测。
package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"example.com/server/internal/model"
	"example.com/server/internal/repository"
	"example.com/server/pkg/uuid"
)

// ErrMissingRepository 表示构造服务时未提供仓储实现。
var ErrMissingRepository = errors.New("service: user repository is required")

// CreateUserCommand 是创建用户的入参。
//
// 与 HTTP 层的 DTO 分离：DTO 关心 JSON 字段名与请求校验，Command 关心业务语义。
type CreateUserCommand struct {
	Name   string
	Email  string
	Status model.UserStatus
}

// UpdateUserCommand 是更新用户的入参。
//
// 使用指针字段区分「未提供」与「显式设置为零值」，从而实现 PATCH 语义的部分更新。
type UpdateUserCommand struct {
	Name   *string
	Email  *string
	Status *model.UserStatus
}

// IsEmpty 报告命令是否未携带任何待更新字段。
func (c UpdateUserCommand) IsEmpty() bool {
	return c.Name == nil && c.Email == nil && c.Status == nil
}

// ListUsersQuery 是列表查询入参。
type ListUsersQuery struct {
	Keyword string
	Status  model.UserStatus
	Page    int
	Size    int
	SortBy  string
	Order   model.SortOrder
}

// UserStatistics 是用户维度的聚合指标，供首页与健康检查使用。
type UserStatistics struct {
	Total    int            `json:"total"`
	ByStatus map[string]int `json:"by_status"`
}

// UserService 定义用户相关的业务用例。面向接口编程便于替换实现与编写测试替身。
type UserService interface {
	// Create 创建用户。
	Create(ctx context.Context, cmd CreateUserCommand) (*model.User, error)
	// Get 按 ID 查询用户。
	Get(ctx context.Context, id string) (*model.User, error)
	// List 按条件分页查询用户。
	List(ctx context.Context, query ListUsersQuery) (model.Page[model.User], error)
	// Update 部分更新用户字段。
	Update(ctx context.Context, id string, cmd UpdateUserCommand) (*model.User, error)
	// ChangeStatus 变更用户状态，遵循状态机约束。
	ChangeStatus(ctx context.Context, id string, status model.UserStatus) (*model.User, error)
	// Delete 删除用户。
	Delete(ctx context.Context, id string) error
	// Statistics 返回用户总数与各状态分布。
	Statistics(ctx context.Context) (model.UserStatistics, error)
}

// userService 是 UserService 的默认实现。
type userService struct {
	repo            repository.UserRepository
	log             *slog.Logger
	now             func() time.Time
	newID           func() string
	defaultPageSize int
	maxPageSize     int
}

// Option 是 NewUserService 的可选配置，采用函数式选项模式，
// 便于在不破坏既有调用方的前提下扩展构造参数。
type Option func(*userService)

// WithLogger 注入日志器；为 nil 时使用 slog.Default()。
func WithLogger(log *slog.Logger) Option {
	return func(s *userService) {
		if log != nil {
			s.log = log
		}
	}
}

// WithClock 注入时间源，使时间相关的断言在测试中可复现。
func WithClock(now func() time.Time) Option {
	return func(s *userService) {
		if now != nil {
			s.now = now
		}
	}
}

// WithIDGenerator 注入 ID 生成器，便于测试使用确定性 ID。
func WithIDGenerator(newID func() string) Option {
	return func(s *userService) {
		if newID != nil {
			s.newID = newID
		}
	}
}

// WithPaging 注入分页默认值与上限，通常来自配置。非正值会被忽略以保留默认行为。
func WithPaging(defaultSize, maxSize int) Option {
	return func(s *userService) {
		if maxSize > 0 {
			s.maxPageSize = maxSize
		}
		if defaultSize > 0 {
			s.defaultPageSize = defaultSize
		}
		if s.defaultPageSize > s.maxPageSize {
			s.defaultPageSize = s.maxPageSize
		}
	}
}

// NewUserService 构造用户服务。repo 为 nil 时返回错误，避免运行期空指针。
func NewUserService(repo repository.UserRepository, opts ...Option) (UserService, error) {
	if repo == nil {
		return nil, ErrMissingRepository
	}
	s := &userService{
		repo:            repo,
		log:             slog.Default(),
		now:             func() time.Time { return time.Now().UTC() },
		newID:           uuid.NewString,
		defaultPageSize: 20,
		maxPageSize:     100,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s, nil
}

// Create 创建用户：归一化输入 -> 领域校验 -> 唯一性预检 -> 落库。
func (s *userService) Create(ctx context.Context, cmd CreateUserCommand) (*model.User, error) {
	status, err := resolveStatus(cmd.Status)
	if err != nil {
		return nil, err
	}

	user := model.NewUser(s.newID(), cmd.Name, cmd.Email, status, s.now())
	if err := user.Validate(); err != nil {
		return nil, err
	}

	// 预检只为给出精确错误；最终一致性仍由仓储在写锁内保证。
	exists, err := s.repo.ExistsByEmail(ctx, user.Email)
	if err != nil {
		return nil, fmt.Errorf("service: check email uniqueness: %w", err)
	}
	if exists {
		return nil, model.ErrUserEmailExists
	}

	if err := s.repo.Create(ctx, user); err != nil {
		return nil, fmt.Errorf("service: create user: %w", err)
	}
	s.log.InfoContext(ctx, "user created", "user_id", user.ID, "status", string(user.Status))
	return user, nil
}

// Get 按 ID 查询用户。
func (s *userService) Get(ctx context.Context, id string) (*model.User, error) {
	if err := validateID(id); err != nil {
		return nil, err
	}
	user, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("service: get user: %w", err)
	}
	return user, nil
}

// List 按条件分页查询用户。分页与排序参数在此收敛，仓储只负责执行。
func (s *userService) List(ctx context.Context, query ListUsersQuery) (model.Page[model.User], error) {
	page, size := model.NormalizePaging(query.Page, query.Size, s.defaultPageSize, s.maxPageSize)

	order, err := model.ParseSortOrder(string(query.Order), model.SortDesc)
	if err != nil {
		return model.Page[model.User]{}, err
	}

	sortBy, ok := model.NormalizeSortField(query.SortBy)
	if !ok {
		return model.Page[model.User]{}, model.NewInvalidError(
			"sort_by %q must be one of [%s]", query.SortBy, strings.Join(model.SortableUserFields, ", "))
	}

	status := model.UserStatus(strings.TrimSpace(string(query.Status)))
	if status != "" && !status.Valid() {
		return model.Page[model.User]{}, model.NewInvalidError(
			"status %q must be one of [%s]", query.Status, strings.Join(model.UserStatusNames(), ", "))
	}

	result, err := s.repo.List(ctx, repository.UserListFilter{
		Keyword: strings.TrimSpace(query.Keyword),
		Status:  status,
		Page:    page,
		Size:    size,
		SortBy:  sortBy,
		Order:   order,
	})
	if err != nil {
		return model.Page[model.User]{}, fmt.Errorf("service: list users: %w", err)
	}
	return result, nil
}

// Update 部分更新用户字段。仅对显式提供的字段生效，并复用状态机约束。
func (s *userService) Update(ctx context.Context, id string, cmd UpdateUserCommand) (*model.User, error) {
	if err := validateID(id); err != nil {
		return nil, err
	}
	if cmd.IsEmpty() {
		return nil, model.NewInvalidError("at least one of name/email/status must be provided")
	}

	current, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("service: load user for update: %w", err)
	}

	updated := current.Clone()
	if cmd.Name != nil {
		updated.Name = strings.TrimSpace(*cmd.Name)
	}
	if cmd.Email != nil {
		updated.Email = model.NormalizeEmail(*cmd.Email)
	}
	if cmd.Status != nil {
		if err := applyStatusTransition(current.Status, *cmd.Status, &updated); err != nil {
			return nil, err
		}
	}

	if err := updated.Validate(); err != nil {
		return nil, err
	}
	updated.Touch(s.now())

	if err := s.repo.Update(ctx, &updated); err != nil {
		return nil, fmt.Errorf("service: update user: %w", err)
	}
	s.log.InfoContext(ctx, "user updated", "user_id", updated.ID)
	result := updated.Clone()
	return &result, nil
}

// ChangeStatus 变更用户状态，遵循领域状态机：disabled 为终态。
func (s *userService) ChangeStatus(ctx context.Context, id string, status model.UserStatus) (*model.User, error) {
	if err := validateID(id); err != nil {
		return nil, err
	}
	if !status.Valid() {
		return nil, model.NewInvalidError("status %q must be one of [%s]",
			status, strings.Join(model.UserStatusNames(), ", "))
	}

	current, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("service: load user for status change: %w", err)
	}

	updated := current.Clone()
	if err := applyStatusTransition(current.Status, status, &updated); err != nil {
		return nil, err
	}
	updated.Touch(s.now())

	if err := s.repo.Update(ctx, &updated); err != nil {
		return nil, fmt.Errorf("service: change user status: %w", err)
	}
	s.log.InfoContext(ctx, "user status changed",
		"user_id", updated.ID, "from", string(current.Status), "to", string(updated.Status))

	result := updated.Clone()
	return &result, nil
}

// Delete 删除用户。资源不存在时返回 model.ErrUserNotFound，由上层映射为 404。
func (s *userService) Delete(ctx context.Context, id string) error {
	if err := validateID(id); err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return fmt.Errorf("service: delete user: %w", err)
	}
	s.log.InfoContext(ctx, "user deleted", "user_id", id)
	return nil
}

// Statistics 返回用户总数与各状态分布。
func (s *userService) Statistics(ctx context.Context) (model.UserStatistics, error) {
	byStatus := make(map[string]int, len(model.UserStatuses()))
	for _, status := range model.UserStatuses() {
		page, err := s.repo.List(ctx, repository.UserListFilter{
			Status: status,
			Page:   1,
			Size:   1, // 只取总数，明细无需加载
		})
		if err != nil {
			return model.UserStatistics{}, fmt.Errorf("service: count users by status %s: %w", status, err)
		}
		byStatus[string(status)] = page.Total
	}

	total, err := s.repo.Count(ctx)
	if err != nil {
		return model.UserStatistics{}, fmt.Errorf("service: count users: %w", err)
	}
	return model.UserStatistics{Total: total, ByStatus: byStatus}, nil
}

// validateID 统一校验路径参数中的用户 ID。
func validateID(id string) error {
	trimmed := strings.TrimSpace(id)
	switch {
	case trimmed == "":
		return model.NewInvalidError("user id is required")
	case !uuid.Validate(trimmed):
		return model.NewInvalidError("user id %q is not a valid UUID", id)
	default:
		return nil
	}
}

// resolveStatus 解析创建时的目标状态，空值回退到 active。
func resolveStatus(status model.UserStatus) (model.UserStatus, error) {
	if status == "" {
		return model.UserStatusActive, nil
	}
	if !status.Valid() {
		return model.UserStatusActive, model.NewInvalidError("status %q must be one of [%s]",
			status, strings.Join(model.UserStatusNames(), ", "))
	}
	return status, nil
}

// applyStatusTransition 校验并应用状态流转。
func applyStatusTransition(from, to model.UserStatus, target *model.User) error {
	if target == nil {
		return model.ErrUserInvalid
	}
	if !from.CanTransitionTo(to) {
		return fmt.Errorf("%w: %s -> %s", model.ErrUserStatusIllegal, from, to)
	}
	target.Status = to
	return nil
}
