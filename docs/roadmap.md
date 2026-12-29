# Go 从 0 到 100：完整学习路线

这条路线面向零基础学习者，也适合有其他语言经验、希望系统掌握 Go 后端开发的工程师。目标不是记住语法，而是逐步形成独立设计、实现、测试、排错和交付服务的能力。

## 路线总览

| 阶段 | 核心主题 | 学习成果 | 参考周期 |
|---|---|---|---|
| 01. 入门起步 | 环境、模块、变量、类型、流程控制、函数、包 | 独立写出命令行程序 | 1–2 周 |
| 02. 核心语法 | 数组、切片、Map、指针、结构体、方法、接口 | 建模并操作业务数据 | 2 周 |
| 03. 进阶语言 | error、defer、panic/recover、泛型、反射、Context | 编写健壮、可复用代码 | 1–2 周 |
| 04. 并发编程 | Goroutine、Channel、Select、WaitGroup、Mutex、atomic | 构建并发任务池 | 2 周 |
| 05. 标准库与工程 | IO、JSON、时间、日志、配置、测试、Benchmark | 交付可测试的小工具 | 2 周 |
| 06. 网络编程 | HTTP/HTTPS、TCP/UDP、WebSocket、RPC | 编写服务端与客户端 | 2 周 |
| 07. Go 后端 | Gin、REST、MySQL、Redis、事务、JWT、中间件 | 完成用户管理 API | 3 周 |
| 08. 架构设计 | 分层、DI、DDD、微服务、消息队列、限流熔断 | 设计可演进的服务 | 3 周 |
| 09. 底层与性能 | GMP、GC、内存分配、逃逸分析、pprof、trace | 定位并解释性能问题 | 2–3 周 |
| 10. 综合项目 | 需求、架构、编码、测试、部署、监控、压测 | 独立交付完整后端系统 | 3–4 周 |

以上是参考节奏，不是硬性进度。遇到薄弱知识点，应以阶段验收通过为准。

## 01–02：从 0 到 1，掌握语言

### 阶段 01：入门起步
- 安装 Go，理解 GOROOT、GOPATH、GOMOD 与工作区。
- 理解 module、package、import、main 的关系。
- 掌握变量声明、常量、基础类型、类型转换、零值。
- 掌握 if、for、switch、range。
- 掌握函数、多返回值、可变参数、作用域和包可见性。

**阶段产出：** 命令行计算器、温度转换器、简单文件统计工具。

### 阶段 02：核心语法
- 数组与切片：长度、容量、append、copy、底层数组和切片陷阱。
- Map：零值、comma ok、遍历顺序与并发安全。
- 指针：地址、解引用、值传递与引用语义。
- 结构体与方法：组合、指针接收者、构造函数习惯。
- 接口：隐式实现、接口值、nil interface、依赖抽象。

**阶段产出：** 通讯录、购物车、简单内存仓储。

## 03–05：从 1 到 10，写出可靠代码

### 阶段 03：进阶语言特性
- error 链、errors.Is / As、自定义错误。
- defer 的执行顺序、panic/recover 的边界。
- 泛型类型参数、约束与类型推断。
- Context 的取消、超时、截止时间和请求级数据。
- 反射的适用场景与成本。

### 阶段 04：并发编程
- Goroutine 生命周期与调度基本概念。
- Channel 缓冲、关闭、单向 channel、select。
- WaitGroup、Mutex、RWMutex、Once、atomic。
- Worker Pool、Pipeline、Fan-in / Fan-out。
- 数据竞争、死锁、goroutine 泄漏和背压。

### 阶段 05：标准库与工程实践
- io、os、bufio、path/filepath、encoding/json。
- time、context、flag、log/slog。
- table-driven test、httptest、testify（按需）。
- Benchmark、覆盖率、race detector、go vet。
- 配置管理、日志规范、错误分层和目录组织。

**阶段产出：** 并发网页探测器、可测试的文件处理工具。

## 06–08：成为 Go 后端工程师

### 阶段 06：网络编程
理解 HTTP 请求生命周期、Header、Cookie、状态码、连接复用；进一步学习 TCP 粘包拆包、超时、TLS、WebSocket 与 RPC。

### 阶段 07：后端开发
从标准库 net/http 过渡到 Gin 等框架。掌握 REST 资源建模、参数校验、MySQL 索引与事务、Redis 缓存策略、JWT、认证授权、中间件和优雅关闭。

### 阶段 08：架构与分布式系统
学习分层架构、依赖注入、DDD 基础、服务拆分边界、消息队列、幂等、最终一致性、服务发现、配置中心、限流、熔断、重试和可观测性。

**阶段产出：** 带持久化、缓存、认证、日志和监控的业务 API。

## 09–10：深入原理，完成系统交付

### 阶段 09：运行时与性能
- GMP：G、M、P 的职责与调度协作。
- GC：三色标记、写屏障、GC 触发与调优指标。
- 内存分配、栈增长、逃逸分析与对象生命周期。
- pprof、trace、benchmark、火焰图和性能回归。
- 先测量再优化，避免无依据的微优化。

### 阶段 10：综合项目
完整经历需求拆解、技术方案、数据建模、API 设计、编码、自动化测试、容器化部署、日志指标、压测和复盘。项目必须有 README、架构图、接口文档、测试报告和运行说明。

## 学习节奏与验收

建议每天 2 小时：30 分钟阅读概念，60 分钟编码实验，20 分钟独立练习，10 分钟复盘。每阶段至少完成一个可运行成果；验收时能够不看教程讲清原理、独立实现核心功能、覆盖边界条件，并通过 gofmt、go vet、go test。详细练习见[动手实验室](/practice/labs)，工具命令见[速查表](/reference/commands)。


## 课程与可运行代码索引

建议按课程顺序运行代码，不要跳过前置知识。仓库示例与主要知识点对应如下：

| 示例目录 | 对应知识 | 推荐命令 |
|---|---|---|
| `examples/01-hello` | Go 程序入口、包声明、格式化输出 | `go run ./examples/01-hello` |
| `examples/02-slices-maps` | 数组、slice、map、底层数组 | `go run ./examples/02-slices-maps` |
| `examples/03-concurrency` | Goroutine、Channel 和基础同步 | `go run ./examples/03-concurrency` |
| `examples/05-task-cli` | 结构体、接口、分层、JSON 持久化、测试 | `go test ./examples/05-task-cli/...` |
| `examples/06-concurrency-lab` | Mutex、data race、取消、死锁 | `go test -race ./examples/06-concurrency-lab/...` |
| `examples/07-network-framing` | TCP 字节流、长度前缀、半包和边界测试 | `go test ./examples/07-network-framing/...` |
| `examples/08-runtime-lab` | 运行时信息、GC、逃逸分析、pprof | `go build -gcflags="-m=2" ./examples/08-runtime-lab` |
| `examples/09-functions-packages` | 函数、多返回值、错误、package/module | `go test ./examples/09-functions-packages/...` |
| `examples/10-struct-account` | 结构体封装、方法集、指针接收者、不变量 | `go test ./examples/10-struct-account/...` |
| `examples/11-testing-lab` | 表驱动测试、httptest、Fuzz、Benchmark | `go test ./examples/11-testing-lab/...` |
| `examples/12-worker-pool` | 有界并发、取消、错误传播、生命周期 | `go test -race ./examples/12-worker-pool/...` |
| `examples/13-user-api` | Gin、分层 REST API、MySQL、集成测试 | `cd examples/13-user-api && go test ./...` |

示例不意味着该知识点已经穷尽。每个示例都应配合课程阅读、预测修改、补充失败路径和独立练习。完整命令及实验注意事项见[示例索引](https://github.com/Arron-Lee-HUST/go-learn-server-example/blob/feat/go-learning-roadmap/examples/README.md)。
