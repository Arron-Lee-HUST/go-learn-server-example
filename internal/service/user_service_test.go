package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"example.com/server/internal/model"
	"example.com/server/internal/repository"
	"example.com/server/pkg/logx"
	"example.com/server/pkg/uuid"
	"example.com/server/pkg/valid"
)

// testTime 提供确定性的时间基准，避免测试依赖真实时钟。
func testTime() time.Time {
	return time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
}

// sequenceIDs 返回递增的合法 UUID 生成器，使断言可以精确匹配 ID。
func sequenceIDs() func() string {
	seq := 0
	return func() string {
		seq++
		return fmt.Sprintf("11111111-1111-4111-8111-%012d", seq)
	}
}

// newTestService 构造带确定性时钟与 ID 的服务，并返回底层仓储以便直接布置数据。
func newTestService(t *testing.T, opts ...Option) (UserService, *repository.MemoryUserRepository) {
	t.Helper()
	repo := repository.NewMemoryUserRepository()
	base := []Option{
		WithLogger(logx.Nop()),
		WithClock(func() time.Time { return testTime() }),
		WithIDGenerator(sequenceIDs()),
	}
	svc, err := NewUserService(repo, append(base, opts...)...)
	if err != nil {
		t.Fatalf("NewUserService() error = %v", err)
	}
	return svc, repo
}

// seed 直接向仓储写入用户，返回写入的实体。
func seed(t *testing.T, repo *repository.MemoryUserRepository, id, name, email string, status model.UserStatus, createdAt time.Time) model.User {
	t.Helper()
	u := model.NewUser(id, name, email, status, createdAt)
	if err := u.Validate(); err != nil {
		t.Fatalf("种子用户不合法: %v", err)
	}
	if err := repo.Create(context.Background(), u); err != nil {
		t.Fatalf("写入种子用户 %s 失败: %v", email, err)
	}
	return *u
}

func TestNewUserServiceRejectsNilRepository(t *testing.T) {
	svc, err := NewUserService(nil)
	if svc != nil || err == nil {
		t.Fatalf("NewUserService(nil) = (%v, %v), want (nil, error)", svc, err)
	}
	if !errors.Is(err, ErrMissingRepository) {
		t.Errorf("error = %v, want ErrMissingRepository", err)
	}
}

func TestOptionsAreDefensive(t *testing.T) {
	s := &userService{defaultPageSize: 20, maxPageSize: 100}

	// nil 选项不应 panic，也不应改写既有值。
	WithLogger(nil)(s)
	WithClock(nil)(s)
	WithIDGenerator(nil)(s)
	WithPaging(0, -1)(s)
	if s.defaultPageSize != 20 || s.maxPageSize != 100 {
		t.Errorf("非正值分页选项被采纳: default=%d max=%d", s.defaultPageSize, s.maxPageSize)
	}

	// 默认值超过上限时应被收敛到上限。
	WithPaging(500, 50)(s)
	if s.defaultPageSize != 50 || s.maxPageSize != 50 {
		t.Errorf("WithPaging(500, 50) 后 default=%d max=%d, want 50/50", s.defaultPageSize, s.maxPageSize)
	}

	// 选项同样对构造函数中的 nil 元素保持健壮。
	if _, err := NewUserService(repository.NewMemoryUserRepository(), nil, WithLogger(logx.Nop())); err != nil {
		t.Errorf("含 nil 选项的构造失败: %v", err)
	}
}

func TestUserServiceCreate(t *testing.T) {
	svc, repo := newTestService(t)
	ctx := context.Background()

	got, err := svc.Create(ctx, CreateUserCommand{
		Name:   "  张三  ",
		Email:  "  ZhangSan@Example.COM ",
		Status: "",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if got.Name != "张三" {
		t.Errorf("Name = %q, want %q", got.Name, "张三")
	}
	if got.Email != "zhangsan@example.com" {
		t.Errorf("Email = %q, want %q", got.Email, "zhangsan@example.com")
	}
	if got.Status != model.UserStatusActive {
		t.Errorf("Status = %q, want %q", got.Status, model.UserStatusActive)
	}
	if got.ID != "11111111-1111-4111-8111-000000000001" {
		t.Errorf("ID = %q, want 注入的确定性 ID", got.ID)
	}
	if !uuid.Validate(got.ID) {
		t.Errorf("ID %q 不是合法 UUID", got.ID)
	}
	if !got.CreatedAt.Equal(testTime()) || !got.UpdatedAt.Equal(testTime()) {
		t.Errorf("时间戳 = (%v, %v), want (%v, %v)", got.CreatedAt, got.UpdatedAt, testTime(), testTime())
	}

	stored, err := repo.GetByID(ctx, got.ID)
	if err != nil {
		t.Fatalf("创建后应能按 ID 读回: %v", err)
	}
	if stored.Email != got.Email || stored.Status != got.Status {
		t.Errorf("落库实体 = %+v, want %+v", stored, got)
	}
}

func TestUserServiceCreateRejectsInvalidInput(t *testing.T) {
	longName := strings.Repeat("名", model.UserNameMaxRunes+1)
	tests := []struct {
		name      string
		cmd       CreateUserCommand
		wantField string
	}{
		{"名称为空", CreateUserCommand{Name: "   ", Email: "a@example.com"}, "name"},
		{"名称超长", CreateUserCommand{Name: longName, Email: "a@example.com"}, "name"},
		{"名称含控制字符", CreateUserCommand{Name: "bad\x00name", Email: "a@example.com"}, "name"},
		{"邮箱为空", CreateUserCommand{Name: "李四", Email: "  "}, "email"},
		{"邮箱格式错误", CreateUserCommand{Name: "李四", Email: "not-an-email"}, "email"},
		{"邮箱缺少顶级域", CreateUserCommand{Name: "李四", Email: "lisi@example"}, "email"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			got, err := svc.Create(context.Background(), tt.cmd)
			if err == nil {
				t.Fatalf("Create(%+v) 应返回错误, got %+v", tt.cmd, got)
			}
			if got != nil {
				t.Errorf("出错时不应返回实体, got %+v", got)
			}
			if !errors.Is(err, model.ErrInvalid) {
				t.Errorf("error = %v, want 包装 model.ErrInvalid", err)
			}
			fields := valid.FieldsOrNil(err)
			if len(fields) == 0 {
				t.Fatalf("error = %v, want 字段级错误", err)
			}
			found := false
			for _, fe := range fields {
				if fe.Field == tt.wantField {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("字段错误 = %v, want 含 %q", fields, tt.wantField)
			}
		})
	}
}

func TestUserServiceCreateRejectsUnknownStatus(t *testing.T) {
	svc, _ := newTestService(t)
	_, err := svc.Create(context.Background(), CreateUserCommand{
		Name: "王五", Email: "wangwu@example.com", Status: model.UserStatus("ghost"),
	})
	if !errors.Is(err, model.ErrInvalid) {
		t.Fatalf("error = %v, want 包装 model.ErrInvalid", err)
	}
	if !strings.Contains(err.Error(), "ghost") {
		t.Errorf("错误信息应包含非法取值, got %q", err.Error())
	}
}

func TestUserServiceCreateRejectsDuplicateEmail(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	if _, err := svc.Create(ctx, CreateUserCommand{Name: "张三", Email: "dup@example.com"}); err != nil {
		t.Fatalf("首次创建失败: %v", err)
	}
	// 大小写与空白差异不应绕过唯一性约束。
	_, err := svc.Create(ctx, CreateUserCommand{Name: "张三二号", Email: " DUP@Example.com "})
	if !errors.Is(err, model.ErrUserEmailExists) {
		t.Fatalf("error = %v, want ErrUserEmailExists", err)
	}
	if !errors.Is(err, model.ErrConflict) {
		t.Errorf("error = %v, want 同时包装 model.ErrConflict", err)
	}
}

func TestUserServiceGet(t *testing.T) {
	svc, repo := newTestService(t)
	ctx := context.Background()
	want := seed(t, repo, "22222222-2222-4222-8222-000000000001", "赵六", "zhaoliu@example.com", model.UserStatusActive, testTime())

	got, err := svc.Get(ctx, want.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.ID != want.ID || got.Name != want.Name || got.Email != want.Email {
		t.Errorf("Get() = %+v, want %+v", got, want)
	}

	t.Run("不存在", func(t *testing.T) {
		_, err := svc.Get(ctx, "33333333-3333-4333-8333-000000000001")
		if !errors.Is(err, model.ErrUserNotFound) || !errors.Is(err, model.ErrNotFound) {
			t.Errorf("error = %v, want ErrUserNotFound", err)
		}
	})

	for _, id := range []string{"", "   ", "not-a-uuid"} {
		t.Run("非法ID_"+id, func(t *testing.T) {
			_, err := svc.Get(ctx, id)
			if !errors.Is(err, model.ErrInvalid) {
				t.Errorf("Get(%q) error = %v, want 包装 model.ErrInvalid", id, err)
			}
		})
	}
}

func TestUserServiceListFiltersAndPaging(t *testing.T) {
	svc, repo := newTestService(t, WithPaging(2, 5))
	ctx := context.Background()
	base := testTime()
	seed(t, repo, "44444444-4444-4444-8444-000000000001", "Alice", "alice@example.com", model.UserStatusActive, base.Add(-4*time.Minute))
	seed(t, repo, "44444444-4444-4444-8444-000000000002", "Bob", "bob@example.com", model.UserStatusInactive, base.Add(-3*time.Minute))
	seed(t, repo, "44444444-4444-4444-8444-000000000003", "Carol", "carol@example.com", model.UserStatusActive, base.Add(-2*time.Minute))
	seed(t, repo, "44444444-4444-4444-8444-000000000004", "Dave", "dave@example.com", model.UserStatusDisabled, base.Add(-1*time.Minute))

	t.Run("默认分页参数被收敛", func(t *testing.T) {
		page, err := svc.List(ctx, ListUsersQuery{})
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		if page.Page != 1 || page.Size != 2 {
			t.Errorf("分页参数 = (%d, %d), want (1, 2)", page.Page, page.Size)
		}
		if page.Total != 4 || page.Pages != 2 {
			t.Errorf("Total/Pages = (%d, %d), want (4, 2)", page.Total, page.Pages)
		}
		if len(page.Items) != 2 {
			t.Errorf("len(Items) = %d, want 2", len(page.Items))
		}
	})

	t.Run("页大小超上限被截断", func(t *testing.T) {
		page, err := svc.List(ctx, ListUsersQuery{Size: 9999})
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		if page.Size != 5 {
			t.Errorf("Size = %d, want 5", page.Size)
		}
		if len(page.Items) != 4 {
			t.Errorf("len(Items) = %d, want 4", len(page.Items))
		}
	})

	t.Run("按关键字过滤大小写不敏感", func(t *testing.T) {
		page, err := svc.List(ctx, ListUsersQuery{Keyword: " ALICE ", Size: 10})
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		if page.Total != 1 || page.Items[0].Name != "Alice" {
			t.Errorf("关键字过滤结果 = %+v, want 仅 Alice", page.Items)
		}
	})

	t.Run("按邮箱关键字过滤", func(t *testing.T) {
		page, err := svc.List(ctx, ListUsersQuery{Keyword: "bob@", Size: 10})
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		if page.Total != 1 || page.Items[0].Email != "bob@example.com" {
			t.Errorf("关键字过滤结果 = %+v, want 仅 Bob", page.Items)
		}
	})

	t.Run("按状态过滤", func(t *testing.T) {
		page, err := svc.List(ctx, ListUsersQuery{Status: model.UserStatusActive, Size: 10})
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		if page.Total != 2 {
			t.Fatalf("Total = %d, want 2", page.Total)
		}
		for _, u := range page.Items {
			if u.Status != model.UserStatusActive {
				t.Errorf("混入非 active 用户 %+v", u)
			}
		}
	})

	t.Run("按名称升序", func(t *testing.T) {
		page, err := svc.List(ctx, ListUsersQuery{SortBy: model.SortFieldName, Order: model.SortAsc, Size: 10})
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		names := make([]string, 0, len(page.Items))
		for _, u := range page.Items {
			names = append(names, u.Name)
		}
		if want := []string{"Alice", "Bob", "Carol", "Dave"}; fmt.Sprint(names) != fmt.Sprint(want) {
			t.Errorf("升序结果 = %v, want %v", names, want)
		}
	})

	t.Run("分页不重叠", func(t *testing.T) {
		first, err := svc.List(ctx, ListUsersQuery{Page: 1, Size: 2, Order: model.SortAsc, SortBy: model.SortFieldName})
		if err != nil {
			t.Fatalf("List(1) error = %v", err)
		}
		second, err := svc.List(ctx, ListUsersQuery{Page: 2, Size: 2, Order: model.SortAsc, SortBy: model.SortFieldName})
		if err != nil {
			t.Fatalf("List(2) error = %v", err)
		}
		if len(first.Items) != 2 || len(second.Items) != 2 {
			t.Fatalf("分页长度 = (%d, %d), want (2, 2)", len(first.Items), len(second.Items))
		}
		if first.Items[1].ID == second.Items[0].ID {
			t.Errorf("第 1 页与第 2 页出现重复项 %s", first.Items[1].ID)
		}
		if first.HasNext() != true || second.HasNext() != false {
			t.Errorf("HasNext = (%v, %v), want (true, false)", first.HasNext(), second.HasNext())
		}
	})
}

func TestUserServiceListRejectsInvalidQuery(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	tests := []struct {
		name  string
		query ListUsersQuery
		want  string
	}{
		{"非法状态", ListUsersQuery{Status: model.UserStatus("ghost")}, "status"},
		{"非法排序字段", ListUsersQuery{SortBy: "password"}, "sort_by"},
		{"非法排序方向", ListUsersQuery{Order: model.SortOrder("sideways")}, "sort order"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.List(ctx, tt.query)
			if !errors.Is(err, model.ErrInvalid) {
				t.Fatalf("error = %v, want 包装 model.ErrInvalid", err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("错误信息 = %q, want 含 %q", err.Error(), tt.want)
			}
		})
	}
}

func TestUserServiceUpdate(t *testing.T) {
	svc, repo := newTestService(t)
	ctx := context.Background()
	origin := seed(t, repo, "55555555-5555-4555-8555-000000000001", "张三", "zhangsan@example.com", model.UserStatusActive, testTime().Add(-time.Hour))

	t.Run("仅更新提供的字段", func(t *testing.T) {
		name := "  张三丰  "
		got, err := svc.Update(ctx, origin.ID, UpdateUserCommand{Name: &name})
		if err != nil {
			t.Fatalf("Update() error = %v", err)
		}
		if got.Name != "张三丰" {
			t.Errorf("Name = %q, want %q", got.Name, "张三丰")
		}
		if got.Email != origin.Email {
			t.Errorf("Email 被意外修改: %q", got.Email)
		}
		if !got.UpdatedAt.Equal(testTime()) {
			t.Errorf("UpdatedAt = %v, want %v", got.UpdatedAt, testTime())
		}
		if got.CreatedAt != origin.CreatedAt {
			t.Errorf("CreatedAt 被意外修改: %v", got.CreatedAt)
		}
	})

	t.Run("邮箱归一化后落库", func(t *testing.T) {
		email := "  NewMail@Example.com "
		got, err := svc.Update(ctx, origin.ID, UpdateUserCommand{Email: &email})
		if err != nil {
			t.Fatalf("Update() error = %v", err)
		}
		if got.Email != "newmail@example.com" {
			t.Errorf("Email = %q, want newmail@example.com", got.Email)
		}
	})

	t.Run("状态随更新流转", func(t *testing.T) {
		status := model.UserStatusInactive
		got, err := svc.Update(ctx, origin.ID, UpdateUserCommand{Status: &status})
		if err != nil {
			t.Fatalf("Update() error = %v", err)
		}
		if got.Status != model.UserStatusInactive {
			t.Errorf("Status = %q, want inactive", got.Status)
		}
	})

	t.Run("空命令被拒绝", func(t *testing.T) {
		_, err := svc.Update(ctx, origin.ID, UpdateUserCommand{})
		if !errors.Is(err, model.ErrInvalid) {
			t.Errorf("error = %v, want 包装 model.ErrInvalid", err)
		}
	})

	t.Run("目标不存在", func(t *testing.T) {
		name := "某人"
		_, err := svc.Update(ctx, "66666666-6666-4666-8666-000000000001", UpdateUserCommand{Name: &name})
		if !errors.Is(err, model.ErrUserNotFound) {
			t.Errorf("error = %v, want ErrUserNotFound", err)
		}
	})

	t.Run("邮箱冲突", func(t *testing.T) {
		seed(t, repo, "55555555-5555-4555-8555-000000000002", "李四", "lisi@example.com", model.UserStatusActive, testTime())
		email := "LISI@example.com"
		_, err := svc.Update(ctx, origin.ID, UpdateUserCommand{Email: &email})
		if !errors.Is(err, model.ErrUserEmailExists) {
			t.Errorf("error = %v, want ErrUserEmailExists", err)
		}
	})

	t.Run("非法状态流转", func(t *testing.T) {
		disabled := seed(t, repo, "55555555-5555-4555-8555-000000000003", "王五", "wangwu@example.com", model.UserStatusDisabled, testTime())
		status := model.UserStatusActive
		_, err := svc.Update(ctx, disabled.ID, UpdateUserCommand{Status: &status})
		if !errors.Is(err, model.ErrUserStatusIllegal) {
			t.Errorf("error = %v, want ErrUserStatusIllegal", err)
		}
	})

	t.Run("更新后不合法被拒绝", func(t *testing.T) {
		name := "   "
		_, err := svc.Update(ctx, origin.ID, UpdateUserCommand{Name: &name})
		if !errors.Is(err, model.ErrInvalid) {
			t.Errorf("error = %v, want 包装 model.ErrInvalid", err)
		}
	})
}

func TestUserServiceChangeStatus(t *testing.T) {
	svc, repo := newTestService(t)
	ctx := context.Background()
	user := seed(t, repo, "77777777-7777-4777-8777-000000000001", "张三", "zhangsan@example.com", model.UserStatusActive, testTime().Add(-time.Hour))

	steps := []struct {
		to   model.UserStatus
		want model.UserStatus
	}{
		{model.UserStatusInactive, model.UserStatusInactive},
		{model.UserStatusInactive, model.UserStatusInactive}, // 幂等
		{model.UserStatusActive, model.UserStatusActive},
		{model.UserStatusDisabled, model.UserStatusDisabled},
	}
	for i, step := range steps {
		got, err := svc.ChangeStatus(ctx, user.ID, step.to)
		if err != nil {
			t.Fatalf("第 %d 步 ChangeStatus(%s) error = %v", i+1, step.to, err)
		}
		if got.Status != step.want {
			t.Errorf("第 %d 步 Status = %q, want %q", i+1, got.Status, step.want)
		}
	}

	t.Run("终态不可再流转", func(t *testing.T) {
		_, err := svc.ChangeStatus(ctx, user.ID, model.UserStatusActive)
		if !errors.Is(err, model.ErrUserStatusIllegal) || !errors.Is(err, model.ErrIllegalTransition) {
			t.Errorf("error = %v, want ErrUserStatusIllegal", err)
		}
	})

	t.Run("非法状态取值", func(t *testing.T) {
		_, err := svc.ChangeStatus(ctx, user.ID, model.UserStatus("ghost"))
		if !errors.Is(err, model.ErrInvalid) {
			t.Errorf("error = %v, want 包装 model.ErrInvalid", err)
		}
	})

	t.Run("目标不存在", func(t *testing.T) {
		_, err := svc.ChangeStatus(ctx, "88888888-8888-4888-8888-000000000001", model.UserStatusActive)
		if !errors.Is(err, model.ErrUserNotFound) {
			t.Errorf("error = %v, want ErrUserNotFound", err)
		}
	})

	t.Run("非法ID", func(t *testing.T) {
		_, err := svc.ChangeStatus(ctx, "nope", model.UserStatusActive)
		if !errors.Is(err, model.ErrInvalid) {
			t.Errorf("error = %v, want 包装 model.ErrInvalid", err)
		}
	})
}

func TestUserServiceDelete(t *testing.T) {
	svc, repo := newTestService(t)
	ctx := context.Background()
	user := seed(t, repo, "99999999-9999-4999-8999-000000000001", "张三", "zhangsan@example.com", model.UserStatusActive, testTime())

	if err := svc.Delete(ctx, user.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := repo.GetByID(ctx, user.ID); !errors.Is(err, model.ErrUserNotFound) {
		t.Errorf("删除后仍可读到用户: %v", err)
	}
	exists, err := repo.ExistsByEmail(ctx, user.Email)
	if err != nil || exists {
		t.Errorf("删除后邮箱索引未清理: exists=%v err=%v", exists, err)
	}

	if err := svc.Delete(ctx, user.ID); !errors.Is(err, model.ErrUserNotFound) {
		t.Errorf("重复删除 error = %v, want ErrUserNotFound", err)
	}
	if err := svc.Delete(ctx, "nope"); !errors.Is(err, model.ErrInvalid) {
		t.Errorf("非法 ID error = %v, want 包装 model.ErrInvalid", err)
	}
}

func TestUserServiceStatistics(t *testing.T) {
	svc, repo := newTestService(t)
	ctx := context.Background()
	seed(t, repo, "aaaaaaaa-aaaa-4aaa-8aaa-000000000001", "A", "a@example.com", model.UserStatusActive, testTime())
	seed(t, repo, "aaaaaaaa-aaaa-4aaa-8aaa-000000000002", "B", "b@example.com", model.UserStatusActive, testTime())
	seed(t, repo, "aaaaaaaa-aaaa-4aaa-8aaa-000000000003", "C", "c@example.com", model.UserStatusInactive, testTime())

	stats, err := svc.Statistics(ctx)
	if err != nil {
		t.Fatalf("Statistics() error = %v", err)
	}
	if stats.Total != 3 {
		t.Errorf("Total = %d, want 3", stats.Total)
	}
	if got := stats.CountOf(model.UserStatusActive); got != 2 {
		t.Errorf("active = %d, want 2", got)
	}
	if got := stats.CountOf(model.UserStatusInactive); got != 1 {
		t.Errorf("inactive = %d, want 1", got)
	}
	if got := stats.CountOf(model.UserStatusDisabled); got != 0 {
		t.Errorf("disabled = %d, want 0", got)
	}
	if len(stats.ByStatus) != len(model.UserStatuses()) {
		t.Errorf("ByStatus = %v, want 覆盖全部 %d 种状态", stats.ByStatus, len(model.UserStatuses()))
	}
}

// errBoom 是仓储层故障的哨兵错误。
var errBoom = errors.New("boom")

// failingRepository 让所有方法都失败，用于验证服务层的错误包装与传播。
type failingRepository struct{}

var _ repository.UserRepository = failingRepository{}

func (failingRepository) Create(context.Context, *model.User) error { return errBoom }
func (failingRepository) GetByID(context.Context, string) (*model.User, error) {
	return nil, errBoom
}
func (failingRepository) GetByEmail(context.Context, string) (*model.User, error) {
	return nil, errBoom
}
func (failingRepository) ExistsByEmail(context.Context, string) (bool, error) { return false, errBoom }
func (failingRepository) List(context.Context, repository.UserListFilter) (model.Page[model.User], error) {
	return model.Page[model.User]{}, errBoom
}
func (failingRepository) Update(context.Context, *model.User) error { return errBoom }
func (failingRepository) Delete(context.Context, string) error      { return errBoom }
func (failingRepository) Count(context.Context) (int, error)        { return 0, errBoom }

func TestUserServicePropagatesRepositoryErrors(t *testing.T) {
	svc, err := NewUserService(failingRepository{}, WithLogger(logx.Nop()), WithIDGenerator(sequenceIDs()))
	if err != nil {
		t.Fatalf("NewUserService() error = %v", err)
	}
	ctx := context.Background()
	name, email, status := "张三", "zhangsan@example.com", model.UserStatusActive

	tests := []struct {
		name string
		call func() error
	}{
		{"Create", func() error {
			_, err := svc.Create(ctx, CreateUserCommand{Name: name, Email: email})
			return err
		}},
		{"Get", func() error { _, err := svc.Get(ctx, "11111111-1111-4111-8111-000000000001"); return err }},
		{"List", func() error { _, err := svc.List(ctx, ListUsersQuery{}); return err }},
		{"Update", func() error {
			_, err := svc.Update(ctx, "11111111-1111-4111-8111-000000000001", UpdateUserCommand{Name: &name})
			return err
		}},
		{"ChangeStatus", func() error {
			_, err := svc.ChangeStatus(ctx, "11111111-1111-4111-8111-000000000001", status)
			return err
		}},
		{"Delete", func() error { return svc.Delete(ctx, "11111111-1111-4111-8111-000000000001") }},
		{"Statistics", func() error { _, err := svc.Statistics(ctx); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call()
			if !errors.Is(err, errBoom) {
				t.Fatalf("error = %v, want 包装 errBoom", err)
			}
			if !strings.Contains(err.Error(), "service:") {
				t.Errorf("错误信息 = %q, want 含 service: 前缀", err.Error())
			}
		})
	}
}

func TestUserServiceHonorsContextCancellation(t *testing.T) {
	svc, repo := newTestService(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	seed(t, repo, "bbbbbbbb-bbbb-4bbb-8bbb-000000000001", "张三", "zhangsan@example.com", model.UserStatusActive, testTime())

	if _, err := svc.Create(ctx, CreateUserCommand{Name: "李四", Email: "lisi@example.com"}); !errors.Is(err, context.Canceled) {
		t.Errorf("Create() error = %v, want context.Canceled", err)
	}
	if _, err := svc.Get(ctx, "bbbbbbbb-bbbb-4bbb-8bbb-000000000001"); !errors.Is(err, context.Canceled) {
		t.Errorf("Get() error = %v, want context.Canceled", err)
	}
	if _, err := svc.List(ctx, ListUsersQuery{}); !errors.Is(err, context.Canceled) {
		t.Errorf("List() error = %v, want context.Canceled", err)
	}
	if _, err := svc.Statistics(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Statistics() error = %v, want context.Canceled", err)
	}
	if err := svc.Delete(ctx, "bbbbbbbb-bbbb-4bbb-8bbb-000000000001"); !errors.Is(err, context.Canceled) {
		t.Errorf("Delete() error = %v, want context.Canceled", err)
	}
}
