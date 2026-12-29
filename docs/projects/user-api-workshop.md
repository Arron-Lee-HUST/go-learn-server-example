# 用户 API 连续实验：从空目录到可验收服务

本教程面向第一次编写 Go 后端的学习者。目标不是让你复制最终代码，而是让你能解释每一层的职责，并在没有答案的情况下完成一项新需求。参考工程：[examples/13-user-api](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/13-user-api)。

## 学习约定

建议每个实验安排 60–120 分钟。每次按“五轮训练法”执行：先运行、预测修改、补全缺失、加入失败路径、最后关闭答案独立重做。不要在第一轮就复制参考实现。

## 实验 0：从空目录创建最小 HTTP 服务

### 目标

理解 Go module、main package、HTTP server、handler 和进程退出。

### 动手

```bash
mkdir user-api-lab && cd user-api-lab
go mod init example.com/user-api-lab
mkdir -p cmd/server
```

创建 `cmd/server/main.go`：

```go
package main

import (
    "log"
    "net/http"
)

func main() {
    mux := http.NewServeMux()
    mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "application/json")
        w.WriteHeader(http.StatusOK)
        _, _ = w.Write([]byte(`{"status":"alive"}`))
    })
    log.Fatal(http.ListenAndServe(":8080", mux))
}
```

运行 `go run ./cmd/server`，另开终端执行：

```bash
curl -i http://localhost:8080/health/live
```

### 逐步理解

- `package main` 表示可执行程序入口。
- `http.NewServeMux` 创建路由分发器。
- `HandleFunc` 将 HTTP 方法和路径绑定到处理函数。
- `ResponseWriter` 用于写响应头、状态码和响应体。
- `Request` 描述客户端请求；后续数据库调用应传递 `r.Context()`。
- `ListenAndServe` 会阻塞当前 goroutine，直到服务停止或发生错误。

### 常见错误

- 端口已被占用：换一个端口或结束旧进程。
- 修改响应头后才调用 Write：首次写响应体会隐式发送 200，响应头应提前设置。
- 把所有逻辑写在 handler：后续无法脱离 HTTP 测试业务规则。

### 验收

- [ ] 能从空目录创建 module 并启动服务。
- [ ] 能解释 handler、mux、request 和 response writer。
- [ ] 能处理端口占用错误，而不是忽略 ListenAndServe 返回值。

## 实验 1：建立分层和依赖方向

### 目标

把 HTTP 适配、业务规则、数据访问分开，并通过接口隔离数据库。

推荐结构：

```text
cmd/server/main.go
internal/domain/user.go
internal/service/user.go
internal/handler/user.go
internal/repository/memory/user.go
```

先定义领域对象，再定义 Repository 接口。接口放在使用它的一侧（Service 所在 package），避免为了抽象而抽象。

```go
type User struct {
    ID int64
    Name string
    Email string
}

type UserRepository interface {
    Create(context.Context, User) (User, error)
    GetByID(context.Context, int64) (User, error)
}
```

Service 负责姓名和邮箱校验、业务错误；Handler 只负责解析 HTTP、调用 Service、映射状态码。Repository 负责持久化细节。

### 练习

1. 实现内存 Repository，使用 map 存储用户。
2. 实现 Service 的 Create 和 Get。
3. 用表驱动测试覆盖空姓名、非法邮箱、重复邮箱和不存在 ID。
4. 不启动 HTTP server，直接测试 Service。

### 常见错误

- 在 Handler 里直接写 SQL：HTTP 层与数据库耦合。
- Repository 返回 HTTP 状态码：数据层不应该依赖 HTTP。
- 让 Service 依赖具体 MySQL struct：测试需要真实数据库，替换实现困难。

### 验收

- [ ] Service 测试不启动 HTTP、不连接 MySQL。
- [ ] 用 Fake Repository 能测试业务错误。
- [ ] Handler 不包含 SQL 语句。

## 实验 2：MySQL、唯一约束和事务

### 目标

理解 SQL 参数化、唯一约束、事务边界、迁移版本。

先启动 MySQL，再运行参考项目的迁移：

```bash
cd examples/13-user-api
docker compose up -d mysql
export MYSQL_DSN='user_api:local-user-password@tcp(127.0.0.1:3307)/user_api?parseTime=true&charset=utf8mb4'
go test ./internal/repository/mysql -run Integration -count=1
```

阅读 `internal/repository/mysql/migrations`，对每个 up migration 回答：

- 新增了什么结构？
- 哪个约束保证数据正确？
- 对已有数据是否有影响？
- down migration 会丢失什么？

### 事务实验

注册账号需要同时插入 users 和 account_events。把两条 INSERT 放进同一个 `sql.Tx`。故意让第二条 INSERT 失败，然后查询 users 表，确认第一条 INSERT 也已回滚。

**不要误解 MySQL DDL：** DDL 可能隐式提交。业务数据事务和 schema migration 是两类不同操作；不能宣称把 ALTER TABLE 放入事务就能完整回滚。

### 并发实验

对相同邮箱并发注册 8 次。先实现“先 SELECT 再 INSERT”，观察竞态，再依赖数据库 UNIQUE KEY 兜底。最终必须恰好一次成功。

### 验收

- [ ] 重复运行 migration 不重复执行。
- [ ] 未知 migration 版本被拒绝。
- [ ] 第二条写入失败时第一条写入回滚。
- [ ] 并发重复邮箱只有一个成功。
- [ ] 所有 SQL 参数使用占位符，不拼接用户输入。

## 实验 3：密码哈希、登录和访问控制

### 目标

理解密码哈希、认证与授权的区别。

注册时只保存 bcrypt 哈希。不要保存明文密码，不要把 password_hash 放进 API 响应。登录时，邮箱不存在和密码错误返回相同的认证错误。

### 自己完成

1. 注册请求：name、email、password。
2. 密码长度校验；bcrypt 生成哈希。
3. 登录请求：email、password。
4. JWT 签发与验证，检查签名、issuer、audience 和 exp。
5. 受保护路由从 token subject 获取用户 ID。
6. 访问 `/users/{id}` 时检查 token 用户 ID 与路径 ID 一致。

### 安全实验

- 不带 Authorization header：应为 401。
- 修改 JWT payload 但保留旧签名：应为 401。
- 使用过期 Token：应为 401。
- Alice 的 Token 访问 Bob 的 ID：应为 404。
- 同一个邮箱并发注册：数据库唯一约束必须生效。

### 登录限流边界

参考实现包含进程内按客户端 IP 的固定窗口限制：每分钟最多 5 次登录尝试。它适合教学和单实例演示，但多副本部署时每个进程的计数互不共享，且内存状态会在重启后丢失。生产应使用网关或共享存储实现分布式限流，并结合账号维度、IP 维度、设备风险和告警；不要只依赖单一 IP。

### Token 撤销与密钥轮换设计题

当前示例的 JWT 是短期自包含访问令牌，尚未实现持久化撤销。请先画出设计，再编码：

- 方案 A：JWT 增加 jti，数据库保存撤销记录直到 exp；每次请求查询撤销状态。
- 方案 B：用户保存 token_version，JWT 携带版本号；密码修改或全端登出时递增版本。
- 方案 C：短期 access token + refresh token rotation，refresh token 以哈希形式存储并检测重放。

比较每种方案的请求开销、撤销速度、数据库依赖和多实例一致性。密钥轮换应支持 key ID（kid）、新旧密钥重叠验证窗口、停止旧密钥签发、到期移除旧密钥，并准备泄漏时的紧急轮换流程。不能只把 JWT_SECRET 换一个值就称为无停机轮换。

### 验收

- [ ] 数据库只保存 bcrypt 哈希。
- [ ] 不存在账号与错误密码响应一致。
- [ ] 签名、过期时间、issuer、audience 均被验证。
- [ ] 认证成功后仍执行资源归属校验。
- [ ] 能说明当前进程内限流与分布式限流的区别。
- [ ] 能比较三种 Token 撤销方案并解释密钥轮换步骤。

## 实验 4：工程质量与故障路径

### 目标

让服务在真实故障下可诊断、可控。

逐项检查：

- Request ID 是否出现在响应头和结构化日志中？
- 日志是否泄漏密码、Token、请求体或数据库连接串？
- 请求体是否有大小限制？
- 所有数据库调用是否使用请求 Context？
- HTTP Server 是否配置 ReadHeaderTimeout、ReadTimeout、WriteTimeout、IdleTimeout？
- 配置缺失、端口非法、timeout 非正数时是否拒绝启动？
- SIGTERM 是否触发优雅关闭？

### 故障注入

- 关闭 MySQL 后调用 readiness：应返回 503。
- 发送超过 1 MiB 的 JSON：应返回 413。
- 取消数据库查询 Context：查询应尽快结束。
- 使用不存在的邮箱登录：错误响应不得泄露账号信息。

### 验收命令

```bash
gofmt -w .
go test ./... -count=1
go test -race ./...
go vet ./...
```

## 实验 5：契约测试和真实数据库端到端

### 目标

让 OpenAPI、HTTP Handler 和 MySQL 的真实行为保持一致。

以 `examples/13-user-api/api/openapi.yaml` 为接口事实来源。每次修改请求字段、响应结构、状态码或认证要求时，都必须同步修改 OpenAPI。

真实 MySQL 端到端流程：

1. 注册 Alice，拿到 access token。
2. 使用同一邮箱和密码登录。
3. Alice 查询自己的资料，得到 200。
4. 构造 subject 为另一个用户的合法 token，访问 Alice 资料，得到 404。
5. 用错误密码登录，得到 401。
6. 使用不存在邮箱登录，得到完全相同的错误结构。

当前真实 MySQL E2E 测试通过 `MYSQL_TEST_DSN` 开启；未配置时会 Skip。CI 必须启动 MySQL service 并设置该变量，不能把 Skip 当成集成测试通过。

## 结业挑战：独立完成密码修改

不看参考答案，为用户 API 增加 `POST /api/v1/users/me/password`：

- 请求必须包含 current_password 和 new_password。
- 验证当前密码后才能更新哈希。
- 新密码必须符合长度与强度策略。
- 数据库只保存哈希。
- 明确旧 Token 如何失效；不能只修改密码却让所有旧会话无限期有效。
- 更新 OpenAPI，补齐错误码和端到端测试。
- 模拟数据库更新失败，确保接口返回稳定的内部错误，不泄漏 SQL 信息。

完成后再设计并实现 refresh token rotation 和 key rotation。**不要把尚未实现的撤销或轮换能力写进 API 文档当成已经上线的功能。**
