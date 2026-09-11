package repository

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"example.com/server/internal/model"
	"example.com/server/pkg/uuid"
)

// baseTime 提供确定性的时间基准。
func baseTime() time.Time {
	return time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
}

// newTestUser 构造一个合法的测试用户。
func newTestUser(t *testing.T, name, email string, status model.UserStatus, createdAt time.Time) *model.User {
	t.Helper()
	u := model.NewUser(uuid.NewString(), name, email, status, createdAt)
	if err := u.Validate(); err != nil {
		t.Fatalf("测试用户不合法: %v", err)
	}
	return u
}

// seedUsers 批量写入用户，返回写入成功的实体。
func seedUsers(t *testing.T, repo *MemoryUserRepository, users ...*model.User) {
	t.Helper()
	ctx := context.Background()
	for _, u := range users {
		if err := repo.Create(ctx, u); err != nil {
			t.Fatalf("seed 用户 %s 失败: %v", u.Email, err)
		}
	}
}

func TestCreateAndGetByID(t *testing.T) {
	repo := NewMemoryUserRepository()
	ctx := context.Background()
	want := newTestUser(t, "张三", "zhangsan@example.com", model.UserStatusActive, baseTime())

	if err := repo.Create(ctx, want); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	got, err := repo.GetByID(ctx, want.ID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if got.ID != want.ID || got.Name != want.Name || got.Email != want.Email || got.Status != want.Status {
		t.Errorf("GetByID() = %+v, want %+v", got, want)
	}

	count, err := repo.Count(ctx)
	if err != nil || count != 1 {
		t.Errorf("Count() = (%d, %v), want (1, nil)", count, err)
	}
}

func TestCreateRejectsDuplicateEmailCaseInsensitively(t *testing.T) {
	repo := NewMemoryUserRepository()
	ctx := context.Background()
	seedUsers(t, repo, newTestUser(t, "Alice", "alice@example.com", model.UserStatusActive, baseTime()))

	// 大小写与空白不同，但归一化后是同一个邮箱。
	dup := newTestUser(t, "Alice Again", "  ALICE@Example.COM ", model.UserStatusActive, baseTime())
	err := repo.Create(ctx, dup)
	if !errors.Is(err, model.ErrUserEmailExists) || !errors.Is(err, model.ErrConflict) {
		t.Fatalf("Create() error = %v, want ErrUserEmailExists", err)
	}

	count, _ := repo.Count(ctx)
	if count != 1 {
		t.Errorf("冲突写入不应留下脏数据，Count() = %d, want 1", count)
	}
}

func TestCreateRejectsDuplicateID(t *testing.T) {
	repo := NewMemoryUserRepository()
	ctx := context.Background()
	first := newTestUser(t, "A", "a@example.com", model.UserStatusActive, baseTime())
	seedUsers(t, repo, first)

	second := newTestUser(t, "B", "b@example.com", model.UserStatusActive, baseTime())
	second.ID = first.ID
	if err := repo.Create(ctx, second); !errors.Is(err, model.ErrConflict) {
		t.Errorf("Create() error = %v, want ErrConflict", err)
	}
}

func TestCreateRejectsNilAndCanceledContext(t *testing.T) {
	repo := NewMemoryUserRepository()

	if err := repo.Create(context.Background(), nil); !errors.Is(err, model.ErrUserInvalid) {
		t.Errorf("Create(nil) error = %v, want ErrUserInvalid", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	user := newTestUser(t, "C", "c@example.com", model.UserStatusActive, baseTime())
	for name, call := range map[string]func() error{
		"Create":        func() error { return repo.Create(ctx, user) },
		"GetByID":       func() error { _, err := repo.GetByID(ctx, user.ID); return err },
		"GetByEmail":    func() error { _, err := repo.GetByEmail(ctx, user.Email); return err },
		"ExistsByEmail": func() error { _, err := repo.ExistsByEmail(ctx, user.Email); return err },
		"Update":        func() error { return repo.Update(ctx, user) },
		"Delete":        func() error { return repo.Delete(ctx, user.ID) },
		"Count":         func() error { _, err := repo.Count(ctx); return err },
		"List":          func() error { _, err := repo.List(ctx, UserListFilter{}); return err },
	} {
		if err := call(); !errors.Is(err, context.Canceled) {
			t.Errorf("%s 应传播 context.Canceled，实际 %v", name, err)
		}
	}
}

func TestGetReturnsIsolatedCopies(t *testing.T) {
	repo := NewMemoryUserRepository()
	ctx := context.Background()
	seedUsers(t, repo, newTestUser(t, "原始名称", "d@example.com", model.UserStatusActive, baseTime()))

	first, err := repo.GetByID(ctx, mustOnlyID(t, repo))
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	first.Name = "被外部修改"
	first.Email = "hacked@example.com"
	first.Status = model.UserStatusDisabled

	second, err := repo.GetByID(ctx, first.ID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if second.Name != "原始名称" || second.Email != "d@example.com" || second.Status != model.UserStatusActive {
		t.Errorf("仓储内部状态被调用方修改污染: %+v", second)
	}
}

func TestGetByEmail(t *testing.T) {
	repo := NewMemoryUserRepository()
	ctx := context.Background()
	seedUsers(t, repo, newTestUser(t, "E", "e@example.com", model.UserStatusActive, baseTime()))

	if _, err := repo.GetByEmail(ctx, "  E@EXAMPLE.COM "); err != nil {
		t.Errorf("GetByEmail 应做归一化匹配，实际 error = %v", err)
	}
	if _, err := repo.GetByEmail(ctx, "missing@example.com"); !errors.Is(err, model.ErrUserNotFound) {
		t.Errorf("GetByEmail(不存在) error = %v, want ErrUserNotFound", err)
	}

	exists, err := repo.ExistsByEmail(ctx, "e@example.com")
	if err != nil || !exists {
		t.Errorf("ExistsByEmail() = (%v, %v), want (true, nil)", exists, err)
	}
	exists, err = repo.ExistsByEmail(ctx, "nope@example.com")
	if err != nil || exists {
		t.Errorf("ExistsByEmail(不存在) = (%v, %v), want (false, nil)", exists, err)
	}
}

func TestGetByIDNotFound(t *testing.T) {
	repo := NewMemoryUserRepository()
	_, err := repo.GetByID(context.Background(), uuid.NewString())
	if !errors.Is(err, model.ErrUserNotFound) || !errors.Is(err, model.ErrNotFound) {
		t.Errorf("GetByID(不存在) error = %v, want ErrUserNotFound", err)
	}
}

func TestUpdateKeepsEmailIndexConsistent(t *testing.T) {
	repo := NewMemoryUserRepository()
	ctx := context.Background()
	original := newTestUser(t, "F", "f-old@example.com", model.UserStatusActive, baseTime())
	other := newTestUser(t, "G", "g@example.com", model.UserStatusActive, baseTime())
	seedUsers(t, repo, original, other)

	// 改邮箱后，旧邮箱必须立即失效、新邮箱必须可用。
	updated := original.Clone()
	updated.Email = model.NormalizeEmail("f-new@example.com")
	updated.Name = "F 改名"
	updated.Touch(baseTime().Add(time.Hour))
	if err := repo.Update(ctx, &updated); err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	if _, err := repo.GetByEmail(ctx, "f-old@example.com"); !errors.Is(err, model.ErrUserNotFound) {
		t.Errorf("旧邮箱应已从索引移除，实际 error = %v", err)
	}
	if got, err := repo.GetByEmail(ctx, "f-new@example.com"); err != nil || got.ID != original.ID {
		t.Errorf("新邮箱应指向同一用户，实际 (%+v, %v)", got, err)
	}
	if exists, _ := repo.ExistsByEmail(ctx, "f-new@example.com"); !exists {
		t.Error("ExistsByEmail 应识别新邮箱")
	}
	count, _ := repo.Count(ctx)
	if count != 2 {
		t.Errorf("Count() = %d, want 2（改邮箱不应产生新用户）", count)
	}
}

func TestUpdateRejectsStolenEmail(t *testing.T) {
	repo := NewMemoryUserRepository()
	ctx := context.Background()
	first := newTestUser(t, "H", "h@example.com", model.UserStatusActive, baseTime())
	second := newTestUser(t, "I", "i@example.com", model.UserStatusActive, baseTime())
	seedUsers(t, repo, first, second)

	stolen := second.Clone()
	stolen.Email = model.NormalizeEmail("H@Example.com")
	if err := repo.Update(ctx, &stolen); !errors.Is(err, model.ErrUserEmailExists) {
		t.Errorf("Update() error = %v, want ErrUserEmailExists", err)
	}

	// 冲突失败后索引不能被破坏。
	if _, err := repo.GetByEmail(ctx, "h@example.com"); err != nil {
		t.Errorf("冲突后原邮箱索引应完好，实际 error = %v", err)
	}
	if _, err := repo.GetByEmail(ctx, "i@example.com"); err != nil {
		t.Errorf("冲突后自身邮箱索引应完好，实际 error = %v", err)
	}
}

func TestUpdateAndDeleteNotFound(t *testing.T) {
	repo := NewMemoryUserRepository()
	ctx := context.Background()
	ghost := newTestUser(t, "Ghost", "ghost@example.com", model.UserStatusActive, baseTime())

	if err := repo.Update(ctx, ghost); !errors.Is(err, model.ErrUserNotFound) {
		t.Errorf("Update(不存在) error = %v, want ErrUserNotFound", err)
	}
	if err := repo.Delete(ctx, ghost.ID); !errors.Is(err, model.ErrUserNotFound) {
		t.Errorf("Delete(不存在) error = %v, want ErrUserNotFound", err)
	}
	if err := repo.Update(ctx, nil); !errors.Is(err, model.ErrUserInvalid) {
		t.Errorf("Update(nil) error = %v, want ErrUserInvalid", err)
	}
}

func TestDeleteCleansAllIndexes(t *testing.T) {
	repo := NewMemoryUserRepository()
	ctx := context.Background()
	user := newTestUser(t, "J", "j@example.com", model.UserStatusActive, baseTime())
	seedUsers(t, repo, user)

	if err := repo.Delete(ctx, user.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := repo.GetByID(ctx, user.ID); !errors.Is(err, model.ErrUserNotFound) {
		t.Error("删除后 GetByID 应返回 not found")
	}
	if exists, _ := repo.ExistsByEmail(ctx, user.Email); exists {
		t.Error("删除后邮箱索引应被清理")
	}
	page, err := repo.List(ctx, UserListFilter{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if page.Total != 0 || len(page.Items) != 0 {
		t.Errorf("删除后列表应为空，实际 %+v", page)
	}

	// 删除后同一邮箱应可被重新注册。
	reborn := newTestUser(t, "J2", "j@example.com", model.UserStatusActive, baseTime())
	if err := repo.Create(ctx, reborn); err != nil {
		t.Errorf("删除后应允许复用邮箱，实际 error = %v", err)
	}
}

func TestListFiltering(t *testing.T) {
	repo := NewMemoryUserRepository()
	ctx := context.Background()
	seedUsers(t, repo,
		newTestUser(t, "Alice Wang", "alice@example.com", model.UserStatusActive, baseTime()),
		newTestUser(t, "Bob Li", "bob@example.com", model.UserStatusInactive, baseTime().Add(time.Hour)),
		newTestUser(t, "Carol Zhang", "carol@other.org", model.UserStatusActive, baseTime().Add(2*time.Hour)),
		newTestUser(t, "David", "david@example.com", model.UserStatusDisabled, baseTime().Add(3*time.Hour)),
	)

	tests := []struct {
		name      string
		filter    UserListFilter
		wantTotal int
	}{
		{"无条件返回全部", UserListFilter{}, 4},
		{"按状态过滤", UserListFilter{Status: model.UserStatusActive}, 2},
		{"按状态过滤-停用", UserListFilter{Status: model.UserStatusDisabled}, 1},
		{"按名称关键字", UserListFilter{Keyword: "bob"}, 1},
		{"按名称关键字-大小写不敏感", UserListFilter{Keyword: "ALICE"}, 1},
		{"按邮箱关键字", UserListFilter{Keyword: "other.org"}, 1},
		{"按邮箱域关键字", UserListFilter{Keyword: "@example.com"}, 3},
		{"关键字与状态同时生效", UserListFilter{Keyword: "example.com", Status: model.UserStatusActive}, 1},
		{"无匹配", UserListFilter{Keyword: "nobody"}, 0},
		{"空白关键字等价于无条件", UserListFilter{Keyword: "   "}, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, err := repo.List(ctx, tt.filter)
			if err != nil {
				t.Fatalf("List() error = %v", err)
			}
			if page.Total != tt.wantTotal {
				t.Errorf("Total = %d, want %d (items=%+v)", page.Total, tt.wantTotal, page.Items)
			}
			if len(page.Items) != tt.wantTotal {
				t.Errorf("Items 长度 = %d, want %d", len(page.Items), tt.wantTotal)
			}
		})
	}
}

func TestListSorting(t *testing.T) {
	repo := NewMemoryUserRepository()
	ctx := context.Background()
	seedUsers(t, repo,
		newTestUser(t, "Charlie", "charlie@example.com", model.UserStatusActive, baseTime()),
		newTestUser(t, "alice", "alice@example.com", model.UserStatusActive, baseTime().Add(time.Hour)),
		newTestUser(t, "Bob", "bob@example.com", model.UserStatusActive, baseTime().Add(2*time.Hour)),
	)

	names := func(t *testing.T, filter UserListFilter) []string {
		t.Helper()
		page, err := repo.List(ctx, filter)
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		out := make([]string, 0, len(page.Items))
		for _, u := range page.Items {
			out = append(out, u.Name)
		}
		return out
	}

	t.Run("默认按创建时间倒序", func(t *testing.T) {
		got := names(t, UserListFilter{})
		want := []string{"Bob", "alice", "Charlie"}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("排序 = %v, want %v", got, want)
		}
	})

	t.Run("按创建时间升序", func(t *testing.T) {
		got := names(t, UserListFilter{SortBy: model.SortFieldCreated, Order: model.SortAsc})
		want := []string{"Charlie", "alice", "Bob"}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("排序 = %v, want %v", got, want)
		}
	})

	t.Run("按名称升序且大小写不敏感", func(t *testing.T) {
		got := names(t, UserListFilter{SortBy: model.SortFieldName, Order: model.SortAsc})
		want := []string{"alice", "Bob", "Charlie"}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("排序 = %v, want %v（应按小写形式比较）", got, want)
		}
	})

	t.Run("按邮箱降序", func(t *testing.T) {
		got := names(t, UserListFilter{SortBy: model.SortFieldEmail, Order: model.SortDesc})
		want := []string{"Charlie", "Bob", "alice"}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("排序 = %v, want %v", got, want)
		}
	})

	t.Run("非法排序字段回退到默认值", func(t *testing.T) {
		got := names(t, UserListFilter{SortBy: "password; DROP TABLE users", Order: model.SortAsc})
		want := []string{"Charlie", "alice", "Bob"}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("排序 = %v, want %v", got, want)
		}
	})
}

func TestListPagination(t *testing.T) {
	repo := NewMemoryUserRepository()
	ctx := context.Background()
	for i := 0; i < 25; i++ {
		seedUsers(t, repo, newTestUser(t,
			fmt.Sprintf("user-%02d", i),
			fmt.Sprintf("user%02d@example.com", i),
			model.UserStatusActive,
			baseTime().Add(time.Duration(i)*time.Minute),
		))
	}

	tests := []struct {
		name      string
		page      int
		size      int
		wantLen   int
		wantSize  int
		wantTotal int
		wantPages int
	}{
		{"第一页", 1, 10, 10, 10, 25, 3},
		{"第二页", 2, 10, 10, 10, 25, 3},
		{"最后一页不满", 3, 10, 5, 10, 25, 3},
		{"越界页返回空", 9, 10, 0, 10, 25, 3},
		{"非法页码归一化", 0, 10, 10, 10, 25, 3},
		{"非法页大小使用默认值", 1, 0, 20, 20, 25, 2},
		{"页大小超上限被截断", 1, 5000, 25, 100, 25, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, err := repo.List(ctx, UserListFilter{Page: tt.page, Size: tt.size})
			if err != nil {
				t.Fatalf("List() error = %v", err)
			}
			if len(page.Items) != tt.wantLen {
				t.Errorf("len(Items) = %d, want %d", len(page.Items), tt.wantLen)
			}
			if page.Size != tt.wantSize {
				t.Errorf("Size = %d, want %d", page.Size, tt.wantSize)
			}
			if page.Total != tt.wantTotal {
				t.Errorf("Total = %d, want %d", page.Total, tt.wantTotal)
			}
			if page.Pages != tt.wantPages {
				t.Errorf("Pages = %d, want %d", page.Pages, tt.wantPages)
			}
			if len(page.Items) > 0 && len(page.Items[0].ID) == 0 {
				t.Error("分页项不应为空实体")
			}
		})
	}
}

func TestListPaginationDoesNotOverlap(t *testing.T) {
	repo := NewMemoryUserRepository()
	ctx := context.Background()
	for i := 0; i < 23; i++ {
		seedUsers(t, repo, newTestUser(t, fmt.Sprintf("u%02d", i), fmt.Sprintf("u%02d@example.com", i),
			model.UserStatusActive, baseTime().Add(time.Duration(i)*time.Second)))
	}

	seen := make(map[string]int)
	for page := 1; page <= 3; page++ {
		result, err := repo.List(ctx, UserListFilter{Page: page, Size: 10})
		if err != nil {
			t.Fatalf("List(page=%d) error = %v", page, err)
		}
		for _, u := range result.Items {
			seen[u.ID]++
		}
	}
	if len(seen) != 23 {
		t.Errorf("三页合计应覆盖 23 个用户，实际 %d", len(seen))
	}
	for id, times := range seen {
		if times != 1 {
			t.Errorf("用户 %s 在分页结果中出现 %d 次，应恰好 1 次", id, times)
		}
	}
}

func TestListReturnsIsolatedCopies(t *testing.T) {
	repo := NewMemoryUserRepository()
	ctx := context.Background()
	seedUsers(t, repo, newTestUser(t, "原名", "k@example.com", model.UserStatusActive, baseTime()))

	page, err := repo.List(ctx, UserListFilter{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	page.Items[0].Name = "被篡改"

	again, err := repo.List(ctx, UserListFilter{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if again.Items[0].Name != "原名" {
		t.Errorf("列表结果应为副本，实际 %q", again.Items[0].Name)
	}
}

func TestConcurrentAccessIsSafe(t *testing.T) {
	repo := NewMemoryUserRepository()
	ctx := context.Background()

	const (
		writers      = 16
		perWriter    = 20
		readers      = 16
		opsPerReader = 50
	)

	var wg sync.WaitGroup
	wg.Add(writers + readers)

	for w := 0; w < writers; w++ {
		go func(w int) {
			defer wg.Done()
			for i := 0; i < perWriter; i++ {
				user := newTestUser(t,
					fmt.Sprintf("w%d-u%d", w, i),
					fmt.Sprintf("w%d.u%d@example.com", w, i),
					model.UserStatusActive, baseTime())
				if err := repo.Create(ctx, user); err != nil {
					t.Errorf("并发 Create 失败: %v", err)
					return
				}
				if _, err := repo.GetByID(ctx, user.ID); err != nil {
					t.Errorf("并发 GetByID 失败: %v", err)
					return
				}
				if i%5 == 0 {
					if err := repo.Delete(ctx, user.ID); err != nil {
						t.Errorf("并发 Delete 失败: %v", err)
						return
					}
				}
			}
		}(w)
	}

	for r := 0; r < readers; r++ {
		go func() {
			defer wg.Done()
			for i := 0; i < opsPerReader; i++ {
				if _, err := repo.List(ctx, UserListFilter{Page: 1, Size: 10}); err != nil {
					t.Errorf("并发 List 失败: %v", err)
					return
				}
				if _, err := repo.Count(ctx); err != nil {
					t.Errorf("并发 Count 失败: %v", err)
					return
				}
			}
		}()
	}

	wg.Wait()

	total, err := repo.Count(ctx)
	if err != nil {
		t.Fatalf("Count() error = %v", err)
	}
	want := writers*perWriter - writers*((perWriter+4)/5)
	if total != want {
		t.Errorf("Count() = %d, want %d（每 5 条删除 1 条）", total, want)
	}
}

func TestMemoryUserRepositorySatisfiesInterface(t *testing.T) {
	// 该断言在编译期已由包级 var 保证，这里再验证零值可用性。
	var repo UserRepository = NewMemoryUserRepository()
	if _, err := repo.Count(context.Background()); err != nil {
		t.Errorf("空仓储 Count() error = %v", err)
	}
}

// mustOnlyID 返回仓储中唯一用户的 ID，用于简化断言。
func mustOnlyID(t *testing.T, repo *MemoryUserRepository) string {
	t.Helper()
	page, err := repo.List(context.Background(), UserListFilter{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("期望仓储中恰好 1 个用户，实际 %d", len(page.Items))
	}
	return page.Items[0].ID
}
