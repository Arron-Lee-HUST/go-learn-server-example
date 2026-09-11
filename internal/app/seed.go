package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"example.com/server/internal/model"
	"example.com/server/internal/repository"
)

// seedEntry 描述一条演示数据。
type seedEntry struct {
	id     string
	name   string
	email  string
	status model.UserStatus
	age    time.Duration
}

// demoEntries 是内置的演示数据。
//
// 使用固定的 UUID 而非随机 ID，这样 README 与首页给出的 curl 示例可以开箱即用；
// 创建时间按 age 依次错开，便于观察排序与分页效果。
var demoEntries = []seedEntry{
	{id: "6f1e2a34-5b6c-4d7e-8f90-1a2b3c4d5e60", name: "张伟", email: "zhangwei@example.com", status: model.UserStatusActive, age: 96 * time.Hour},
	{id: "a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d", name: "李娜", email: "lina@example.com", status: model.UserStatusActive, age: 72 * time.Hour},
	{id: "2c3d4e5f-6a7b-4c8d-9e0f-1a2b3c4d5e6f", name: "王强", email: "wangqiang@example.com", status: model.UserStatusInactive, age: 48 * time.Hour},
	{id: "9e8d7c6b-5a49-4321-8765-432109876543", name: "Alice Johnson", email: "alice@example.com", status: model.UserStatusActive, age: 24 * time.Hour},
	{id: "0b1c2d3e-4f50-4a6b-9c7d-8e9f0a1b2c3d", name: "Bob Smith", email: "bob@example.com", status: model.UserStatusDisabled, age: 6 * time.Hour},
	{id: "7d6c5b4a-3921-4098-ba76-543210fedcba", name: "赵敏", email: "zhaomin@example.com", status: model.UserStatusActive, age: 2 * time.Hour},
}

// seedDemoData 把演示数据写入仓储。
//
// 数据直接经过仓储写入而非服务层，因为这里需要固定的 ID 与创建时间；
// 但写入前仍会执行 model.User.Validate，确保领域不变量不被绕过。
// 邮箱冲突会被静默跳过，使重复启动或多次调用具备幂等性。
func seedDemoData(ctx context.Context, repo repository.UserRepository, log *slog.Logger, now time.Time) (int, error) {
	if repo == nil {
		return 0, fmt.Errorf("app: repository is required for seeding")
	}
	if log == nil {
		log = slog.Default()
	}

	inserted := 0
	for _, entry := range demoEntries {
		user := model.NewUser(entry.id, entry.name, entry.email, entry.status, now.Add(-entry.age))
		if err := user.Validate(); err != nil {
			return inserted, fmt.Errorf("app: invalid seed user %s: %w", entry.email, err)
		}
		if err := repo.Create(ctx, user); err != nil {
			if errors.Is(err, model.ErrConflict) {
				log.DebugContext(ctx, "seed user already exists, skipped", "email", user.Email)
				continue
			}
			return inserted, fmt.Errorf("app: seed user %s: %w", entry.email, err)
		}
		inserted++
	}

	if inserted > 0 {
		log.InfoContext(ctx, "demo data seeded", "inserted", inserted, "total_entries", len(demoEntries))
	}
	return inserted, nil
}
