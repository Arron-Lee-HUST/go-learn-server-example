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
