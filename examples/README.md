# 示例代码

示例按学习阶段排列。每个目录都可以从仓库根目录运行，仓库根目录的 go.mod 统一管理依赖。

## 运行顺序

~~~bash
go run ./examples/01-hello
go run ./examples/02-slices-maps
go run ./examples/03-concurrency
go run ./examples/04-task-manager
go test ./examples/05-task-cli/...
~~~

任务管理 CLI 是分层项目，支持独立业务包、JSON 存储和测试：

~~~bash
go run ./examples/05-task-cli -file /tmp/go-tasks.json add "学习 Go"
go run ./examples/05-task-cli -file /tmp/go-tasks.json list
go run ./examples/05-task-cli -file /tmp/go-tasks.json done 1
~~~

建议先运行，再修改输入和逻辑，观察输出变化。并发示例可额外执行 go run -race ./examples/03-concurrency；完整测试执行 go test ./...。


## 并发、网络与 Runtime 实验

```bash
# 并发：安全计数、race、取消、死锁
go run ./examples/06-concurrency-lab -mode safe
go run -race ./examples/06-concurrency-lab -mode race
go run ./examples/06-concurrency-lab -mode cancel
go run ./examples/06-concurrency-lab -mode deadlock

# TCP framing：长度前缀、碎片化读取与边界测试
go run ./examples/07-network-framing
go test -v ./examples/07-network-framing/...

# Runtime：逃逸分析、GC 日志、pprof
go build -gcflags="-m=2" ./examples/08-runtime-lab
go run ./examples/08-runtime-lab
```

`race` 与 `deadlock` 是故意失败的教学模式，不应作为 CI 成功步骤。pprof 默认监听 127.0.0.1，切勿直接暴露到公网。


## 基础语法与领域建模实验

```bash
# 函数、多返回值、package/module、错误处理
go test ./examples/09-functions-packages/...
go run ./examples/09-functions-packages/cmd/demo add 12 5

# 结构体、私有字段、指针接收者与业务不变量
go test ./examples/10-struct-account/...
```

这两个示例分别对应[函数与包课程](/beginner/03-functions-packages)和[结构体与方法课程](/syntax/struct-methods)。请先阅读课程，再运行代码；不要只把示例当成答案。


## 测试工程实验

```bash
# 表驱动测试、httptest、Fuzz 与 Benchmark
go test ./examples/11-testing-lab/...
go test -race ./examples/11-testing-lab/...
go test -run '^$' -bench . -benchmem ./examples/11-testing-lab/...
go test -fuzz FuzzParsePositiveID -fuzztime 10s ./examples/11-testing-lab
```

对应课程：[测试与工程质量](/standard-library/testing)。请尝试增加新的 Handler 失败路径，并通过 fake 依赖验证错误不会泄漏到 HTTP 响应。


## 有界并发任务池

```bash
go test ./examples/12-worker-pool/...
go test -race ./examples/12-worker-pool/...
```

该项目演示固定 worker 数量、Context 取消、错误传播、结果顺序和 goroutine 生命周期，对应 [Goroutine 与 Channel 课程](/concurrency/goroutine-channel)。


## 完整 REST API 工程：Gin + MySQL

```bash
cd examples/13-user-api
docker compose up -d mysql
export MYSQL_DSN='user_api:local-user-password@tcp(127.0.0.1:3307)/user_api?parseTime=true&charset=utf8mb4'
go mod tidy
go test ./...
go run ./cmd/server
```

该项目包含 Handler、Service、Repository、MySQL 迁移、连接池、HTTP 超时、优雅关闭、健康检查和集成测试。完整启动、curl 验收与测试说明见 [User REST API README](./13-user-api/README.md)。
