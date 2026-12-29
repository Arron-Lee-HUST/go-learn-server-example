# 项目实战：从零构建任务管理 CLI

这是第一个完整项目。请严格按里程碑实现：每一步都要能运行、能测试，再进入下一步。最终得到一个支持新增、列表、完成、删除和 JSON 持久化的命令行工具。

## 最终效果
~~~bash
go run ./cmd/task add "学习 Go"
go run ./cmd/task list
go run ./cmd/task done 1
go run ./cmd/task delete 1
~~~

数据保存在本地 JSON 文件。先用内存存储理解业务，再替换为文件存储。

## 0. 创建项目
~~~bash
mkdir task-cli
cd task-cli
go mod init example.com/task-cli
mkdir -p cmd/task internal/task internal/storage
~~~

目录职责：
- cmd/task：程序入口，只负责读取命令行参数、调用业务服务和输出结果。
- internal/task：任务模型和业务规则。
- internal/storage：JSON 文件读写。
- internal 表示仅允许本模块内部代码导入。

## 1. 定义任务模型与业务规则
创建 internal/task/task.go：

~~~go
package task

import (
    "errors"
    "strings"
    "time"
)

var ErrEmptyTitle = errors.New("任务标题不能为空")
var ErrNotFound = errors.New("任务不存在")

type Task struct {
    ID        int       `json:"id"`
    Title     string    `json:"title"`
    Done      bool      `json:"done"`
    CreatedAt time.Time `json:"created_at"`
}

type Service struct {
    items  []Task
    nextID int
}

func NewService() *Service {
    return &Service{nextID: 1}
}

func (s *Service) Add(title string) (Task, error) {
    title = strings.TrimSpace(title)
    if title == "" {
        return Task{}, ErrEmptyTitle
    }
    item := Task{ID: s.nextID, Title: title, CreatedAt: time.Now()}
    s.nextID++
    s.items = append(s.items, item)
    return item, nil
}

func (s *Service) List() []Task {
    result := make([]Task, len(s.items))
    copy(result, s.items)
    return result
}

func (s *Service) Complete(id int) error {
    for i := range s.items {
        if s.items[i].ID == id {
            s.items[i].Done = true
            return nil
        }
    }
    return ErrNotFound
}

func (s *Service) Delete(id int) error {
    for i := range s.items {
        if s.items[i].ID == id {
            s.items = append(s.items[:i], s.items[i+1:]...)
            return nil
        }
    }
    return ErrNotFound
}
~~~

理解：Task 表示一条任务；Service 管理任务集合；Add 校验标题并分配 ID；List 返回副本，避免调用方直接修改内部 slice；Complete 和 Delete 找不到 ID 时返回稳定错误。

## 2. 先写测试，再接命令行
创建 internal/task/task_test.go：

~~~go
package task

import "testing"

func TestAddAndComplete(t *testing.T) {
    service := NewService()
    item, err := service.Add("学习 Go")
    if err != nil {
        t.Fatal(err)
    }
    if item.ID != 1 {
        t.Fatalf("id = %d, want 1", item.ID)
    }
    if err := service.Complete(item.ID); err != nil {
        t.Fatal(err)
    }
    got := service.List()
    if len(got) != 1 || !got[0].Done {
        t.Fatalf("unexpected tasks: %#v", got)
    }
}

func TestAddRejectsEmptyTitle(t *testing.T) {
    service := NewService()
    if _, err := service.Add("   "); err != ErrEmptyTitle {
        t.Fatalf("err = %v, want ErrEmptyTitle", err)
    }
}

func TestDeleteUnknownID(t *testing.T) {
    service := NewService()
    if err := service.Delete(999); err != ErrNotFound {
        t.Fatalf("err = %v, want ErrNotFound", err)
    }
}
~~~

运行 go test ./...。再补充重复完成、删除后列表、多个任务 ID 连续递增等测试。

## 3. 增加存储接口
创建 internal/storage/storage.go：

~~~go
package storage

import "example.com/task-cli/internal/task"

type Store interface {
    Load() ([]task.Task, error)
    Save([]task.Task) error
}
~~~

接口描述业务需要的能力，而不规定数据必须来自文件、数据库还是内存。先理解接口，再写 JSON 实现。

## 4. JSON 文件存储
创建 internal/storage/json.go。下面是可运行的最小实现：

~~~go
package storage

import (
    "encoding/json"
    "errors"
    "fmt"
    "os"
    "path/filepath"

    "example.com/task-cli/internal/task"
)

type JSONStore struct {
    Path string
}

func (s JSONStore) Load() ([]task.Task, error) {
    data, err := os.ReadFile(s.Path)
    if errors.Is(err, os.ErrNotExist) {
        return []task.Task{}, nil
    }
    if err != nil {
        return nil, fmt.Errorf("read tasks: %w", err)
    }
    var items []task.Task
    if err := json.Unmarshal(data, &items); err != nil {
        return nil, fmt.Errorf("decode tasks: %w", err)
    }
    if items == nil {
        items = []task.Task{}
    }
    return items, nil
}

func (s JSONStore) Save(items []task.Task) error {
    data, err := json.MarshalIndent(items, "", "  ")
    if err != nil {
        return fmt.Errorf("encode tasks: %w", err)
    }
    if err := os.MkdirAll(filepath.Dir(s.Path), 0755); err != nil {
        return fmt.Errorf("create data directory: %w", err)
    }
    temp := s.Path + ".tmp"
    if err := os.WriteFile(temp, data, 0600); err != nil {
        return fmt.Errorf("write temporary tasks: %w", err)
    }
    if err := os.Rename(temp, s.Path); err != nil {
        return fmt.Errorf("replace tasks file: %w", err)
    }
    return nil
}
~~~

首次启动时文件不存在，返回空列表；JSON 损坏必须报错，不能当作空列表覆盖原始数据。临时文件 + Rename 可降低写入中断导致文件被截断的风险。生产环境还应考虑并发写入、跨平台替换语义和 fsync 等耐久性要求。

## 5. 让 Service 从存储加载并保存
当前内存 Service 可以先保持不变。下一步为 Service 增加构造函数参数：加载已有任务、计算 nextID 为最大 ID 加 1；Add/Complete/Delete 修改数据后调用 Store.Save。要注意保存失败时不能假装成功。推荐先复制当前任务切片，在副本上修改并保存，保存成功后再替换内存状态。

这个步骤是一次有意识的重构：业务规则仍在 task 包，文件格式仍在 storage 包，命令行入口只负责组装两者。

## 6. 命令行参数与完整交互
使用 os.Args 或 flag。建议命令：
- add：后面跟任务标题。
- list：显示所有任务。
- done：后面跟正整数 ID。
- delete：后面跟正整数 ID。

解析命令时检查参数数量；ID 使用 strconv.Atoi 并检查大于 0。未知命令和参数缺失时输出 Usage。业务包不要读取 os.Args，也不要直接 fmt.Println，这样未来 HTTP Handler 也能复用同一 Service。

## 7. 每一步的开发循环
~~~bash
gofmt -w .
go test ./...
go vet ./...
go run ./cmd/task add "学习 Go"
go run ./cmd/task list
~~~

然后检查 JSON 文件，退出后重新运行 list，确认数据已持久化。

## 8. 常见问题
- 直接返回内部 slice，调用方可能修改内部状态。
- 删除元素时忽略索引边界。
- 把文件不存在和 JSON 损坏都当成空数据，可能造成数据丢失。
- 先改内存再保存，保存失败却仍报告成功。
- 在 Service 中读取命令行参数或打印终端内容。
- 测试依赖开发者电脑上的固定文件路径。

## 9. 分级练习
基础：完成内存版 Add/List/Complete/Delete 和测试。

进阶：实现 Store 接口和 JSONStore，覆盖首次启动、损坏文件、临时目录和保存失败。

独立编码：不看本课，从空目录重建 CLI；支持错误用法、持久化和完整测试。

扩展：增加 due date、priority、标签、状态筛选和 CSV 导出；随后将 task Service 复用到 REST API。

## 验收清单
- [ ] 标题不能为空。
- [ ] ID 自动递增且不会因删除而重复使用。
- [ ] 列表不会暴露内部 slice。
- [ ] 未知 ID 返回可识别错误。
- [ ] 文件不存在时能首次启动。
- [ ] JSON 损坏时不会覆盖原始数据。
- [ ] 重启程序后数据仍存在。
- [ ] 参数错误会显示用法并返回非零退出码。
- [ ] go test ./...、go vet ./... 通过。
- [ ] 能解释 cmd、internal、Service、Store 各自职责。

## 10. 对照仓库中的完整可运行版本

本仓库提供了完整多文件实现：[examples/05-task-cli](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/05-task-cli)。建议先按本课手写内存版，再对照这个示例理解如何组织真实项目。

在仓库根目录执行：

~~~bash
go test ./examples/05-task-cli/...
go run ./examples/05-task-cli -file /tmp/go-tasks.json add "学习 Go"
go run ./examples/05-task-cli -file /tmp/go-tasks.json list
go run ./examples/05-task-cli -file /tmp/go-tasks.json done 1
go run ./examples/05-task-cli -file /tmp/go-tasks.json delete 1
~~~

对照代码时重点回答：
1. 为什么 Task 和 Service 放在 task 包？
2. 为什么 JSON 文件读写放在 storage 包？
3. 为什么 main 负责解析参数，而 Service 不读取 os.Args？
4. 为什么 List 返回副本？
5. JSON 损坏时为什么必须报错，而不能返回空列表？
6. 为什么写文件先写临时文件再 Rename？

先尝试不看示例实现其中一个功能，再阅读实现进行比较。只复制运行成功，不代表已经掌握。
