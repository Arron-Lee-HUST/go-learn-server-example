# 任务管理 CLI：分层与 JSON 持久化示例

本示例配合教程 [任务管理 CLI](/projects/task-cli) 使用。它把业务规则、文件存储和命令行入口分开，并提供单元测试。

## 运行

在仓库根目录执行：

~~~bash
go test ./examples/05-task-cli/...
go run ./examples/05-task-cli -file /tmp/go-tasks.json add "学习 Go"
go run ./examples/05-task-cli -file /tmp/go-tasks.json list
go run ./examples/05-task-cli -file /tmp/go-tasks.json done 1
go run ./examples/05-task-cli -file /tmp/go-tasks.json delete 1
~~~

不传 -file 时，默认在当前工作目录创建 tasks.json。请勿将真实个人数据提交到仓库。

## 目录职责

- main.go：解析命令、组装依赖、输出终端信息。
- internal/task：任务模型和业务规则。
- internal/storage：JSON 文件读写。
- *_test.go：验证业务边界和持久化行为。

## 练习

1. 为 Task 增加 Priority 字段和合法范围校验。
2. 增加 list --done / --pending 筛选。
3. 为存储层增加文件权限和写入失败测试。
4. 将 Store 抽象成接口，让 Service 不依赖 JSON 文件实现。
5. 为并发访问增加明确的同步策略，并运行 race detector。

## 已知边界

这是单进程本地 CLI 示例，不提供跨进程锁，也不适合作为多人同时写入的数据库。临时文件替换可降低文件被截断的风险，但不同操作系统的替换语义和断电耐久性仍需按目标环境验证。
