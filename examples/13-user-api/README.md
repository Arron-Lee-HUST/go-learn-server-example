# 13 - User REST API（Gin + MySQL）

这是一个可运行的多层用户管理 API。它将 HTTP、业务规则、领域对象和 MySQL 持久化分开，并提供单元测试、Handler 测试与可选的真实 MySQL 集成测试。

## 1. 架构与请求调用链

```text
HTTP Client
  -> Gin Router / Handler
  -> UserService（校验、规范化、分页边界）
  -> UserRepository 接口
  -> MySQL Repository（参数化 SQL）
  -> MySQL 8
```

Service 只依赖自己使用的 Repository 接口，不依赖 Gin 或 SQL 驱动。Handler 把领域错误映射为 HTTP 状态码；Repository 把 MySQL 唯一键冲突转换为可识别错误。

## 2. 环境要求

- Go 1.24+
- Docker Compose
- curl

进入本目录执行以下命令。

```bash
docker compose up -d mysql
```

等待 MySQL 健康检查通过后启动服务。可以选择直接运行 Go 程序：

```bash
export MYSQL_DSN='user_api:local-user-password@tcp(127.0.0.1:3307)/user_api?parseTime=true&charset=utf8mb4'
go mod tidy
go run ./cmd/server
```

也可以直接用 Compose 同时构建并启动 API 与 MySQL（Compose 中的 JWT 密钥仅用于本地演示）：

```bash
docker compose up --build -d
```

服务启动时会检查数据库连接并自动应用幂等初始化迁移。生产环境应把迁移作为独立发布步骤，不应让多个服务副本同时竞争执行迁移。

## 3. API 手动验收

先准备一个 JWT secret（至少 32 字节），本地运行时可执行：

```bash
export JWT_SECRET="$(openssl rand -hex 32)"
export JWT_ISSUER=user-api
export JWT_AUDIENCE=user-api-client
```

注册账号：

```bash
curl -i -X POST http://localhost:8080/api/v1/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"name":"Alice","email":"alice@example.com","password":"correct-horse-battery-staple"}'
```

响应中的 `access_token` 是 Bearer Token。登录接口为 `POST /api/v1/auth/login`，请求体包含 email 和 password。把注册/登录返回的 token 保存到环境变量：

```bash
export TOKEN='粘贴 access_token'
```

查询、更新和删除必须携带 token，而且 URL 中的用户 ID 必须与 token subject 一致：

```bash
curl -i http://localhost:8080/api/v1/users/1 -H "Authorization: Bearer $TOKEN"
curl -i -X PUT http://localhost:8080/api/v1/users/1 \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"name":"Alice Updated","email":"alice@example.com"}'
curl -i -X DELETE http://localhost:8080/api/v1/users/1 -H "Authorization: Bearer $TOKEN"
```

其他用户的 ID 即使可猜测，也会返回 404；缺少、篡改或过期 Token 返回 401。请求体超过 1 MiB 返回 413。

## 4. 测试

不需要 MySQL 的单元测试和 HTTP 测试：

```bash
go test ./...
go test -race ./...
go vet ./...
```

真实 MySQL 集成测试使用单独的测试库。先启动 Compose，再设置测试 DSN：

```bash
docker compose up -d mysql
export MYSQL_TEST_DSN='user_api:local-user-password@tcp(127.0.0.1:3307)/user_api?parseTime=true&charset=utf8mb4'
go test ./internal/repository/mysql -run MySQL -count=1
```

集成测试会创建带唯一后缀的记录并清理。不要把测试 DSN 指向生产或个人重要数据库。

## 5. 配置

| 环境变量 | 默认值 | 说明 |
|---|---|---|
| MYSQL_DSN | 无，必填 | MySQL 驱动连接串 |
| HTTP_ADDR | :8080 | 监听地址 |
| HTTP_PORT | 无 | 设置后覆盖监听端口 |
| HTTP_READ_TIMEOUT | 5s | 请求读取超时 |
| HTTP_WRITE_TIMEOUT | 10s | 响应写入超时 |
| HTTP_IDLE_TIMEOUT | 60s | 空闲连接超时 |
| HTTP_SHUTDOWN_TIMEOUT | 10s | 优雅关闭等待时间 |
| AUTO_MIGRATE | true | 是否在 API 启动时执行迁移；生产发布建议设为 false |
| JWT_SECRET | 必填，至少 32 字节 | HS256 签名密钥；使用随机值，不得提交真实密钥 |
| JWT_ISSUER | user-api | Token 签发方 |
| JWT_AUDIENCE | user-api-client | Token 接收方 |
| JWT_TTL | 15m | Access Token 有效期 |

## 6. 目录说明

- cmd/server：进程入口、依赖组装和生命周期管理。
- internal/config：环境配置解析。
- internal/domain：领域实体。
- internal/service：业务规则和 Repository 接口。
- internal/handler：Gin HTTP 适配和错误映射。
- internal/repository/mysql：SQL 实现与迁移。
- internal/repository/mysql/migrations：带版本号的 up/down SQL，编译进程序并由 schema_migrations 记录。
- cmd/migrate：独立的一次性数据库迁移命令。
- internal/auth：bcrypt 密码哈希、JWT 签发/校验和认证用例。
- api/openapi.yaml：HTTP API 契约，供前后端联调与接口评审。

## 7. API 契约

接口定义见 [api/openapi.yaml](./api/openapi.yaml)。修改路由、参数或响应时，应同步更新 OpenAPI，并为新增行为补充 Handler 与集成测试。

## 8. 迁移、认证和安全边界

- 迁移按版本递增执行，`schema_migrations` 记录已应用版本；重复启动不会重复应用已登记版本。
- MySQL DDL 常隐式提交。迁移器不会假装 DDL 可通过一个 SQL 事务完整回滚；如果 DDL 执行成功但登记版本失败，必须检查真实 schema 再处理。
- down migration 是显式破坏性操作（例如删除列或表），只允许在可丢弃的开发/测试库中演练。生产环境应先备份并制定向前修复策略。
- 密码使用 bcrypt 哈希，数据库不保存明文密码；登录对“邮箱不存在”和“密码错误”返回同一种错误。
- JWT 使用 HS256，验证签名、issuer、audience、过期时间；密钥从环境变量读取，至少 32 字节。
- 账号资料接口要求 Bearer Token，并检查 token subject 与资源 ID 一致；越权访问返回 404，避免泄漏账号是否存在。
- 这是教学项目，不是完整生产认证系统：已加入进程内 IP 登录限流（每分钟 5 次，适合单实例教学演示）；尚未实现密码修改、持久化 Token 撤销、refresh token、密钥轮换、跨实例分布式限流、邮箱验证、密码重置和多因素认证。生产部署还必须使用 TLS、秘密管理系统和安全备份。
- 登录接口有进程内固定窗口限流，超过阈值返回 429 和 Retry-After；多副本部署必须改用共享限流存储或 API 网关。
- Request ID、JSON 结构化访问日志和 1 MiB 请求体限制已加入。日志不应记录密码、Authorization header 或请求体。



## 9. 认证安全的当前实现边界

| 能力 | 当前状态 | 说明 |
|---|---|---|
| bcrypt 密码哈希 | 已实现 | 不保存明文密码 |
| 登录限流 | 已实现，单进程 | 每个客户端 IP 每分钟 5 次；最多保留 10,000 个活跃客户端 key；多实例不共享 |
| 密码修改 | 尚未实现 | 结业挑战要求自行实现并补测试 |
| Token 撤销 | 尚未实现 | 当前短期 JWT 在过期前仍有效 |
| Refresh Token | 尚未实现 | 后续需实现轮换和重放检测 |
| 密钥轮换 | 设计阶段 | 需支持 kid、新旧密钥重叠验证与紧急轮换 |
| 用户 DTO | 已有安全边界 | domain.User 不包含 password_hash |

Token 撤销可选 jti denylist 或用户 token_version。前者需要每次认证查询撤销状态；后者适合密码修改或全端登出时递增版本。密钥轮换需要明确新密钥签发起点、旧密钥验证截止时间和泄漏时的紧急撤销过程。不要把“更换 JWT_SECRET”误认为支持无停机轮换。


## 10. 生产部署迁移流程（教学参考）

生产发布不建议让每个 API 副本都承担迁移职责。先运行一次性迁移命令，再滚动发布 API：

```bash
export MYSQL_DSN='user:password@tcp(mysql.internal:3306)/user_api?parseTime=true&charset=utf8mb4'
go run ./cmd/migrate
export AUTO_MIGRATE=false
go run ./cmd/server
```

容器化部署时，把 `cmd/migrate` 做成发布流水线中的 one-off job，确认成功后再更新 API Deployment。迁移使用 MySQL advisory lock 进行串行化，但这不替代发布编排、备份和回滚计划。MySQL DDL 可能隐式提交，迁移失败后必须检查实际 schema；生产环境优先使用向前修复，不要未经验证执行破坏性 down migration。

`AUTO_MIGRATE=false` 时，API 启动仍会 Ping 数据库，但不会执行 schema migration。若忘记先运行迁移命令，服务可能启动成功而在访问缺失字段时失败；发布流水线必须把迁移成功作为部署前置条件。
