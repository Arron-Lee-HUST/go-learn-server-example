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

也可以直接用 Compose 同时构建并启动 API 与 MySQL：

```bash
docker compose up --build -d
```

服务启动时会检查数据库连接并自动应用幂等初始化迁移。生产环境应把迁移作为独立发布步骤，不应让多个服务副本同时竞争执行迁移。

## 3. API 手动验收

健康检查：

```bash
curl -i http://localhost:8080/health/live
curl -i http://localhost:8080/health/ready
```

创建用户：

```bash
curl -i -X POST http://localhost:8080/api/v1/users \
  -H 'Content-Type: application/json' \
  -d '{"name":"Alice","email":"alice@example.com"}'
```

查询列表与详情：

```bash
curl -i 'http://localhost:8080/api/v1/users?page=1&page_size=10'
curl -i http://localhost:8080/api/v1/users/1
```

更新和删除：

```bash
curl -i -X PUT http://localhost:8080/api/v1/users/1 \
  -H 'Content-Type: application/json' \
  -d '{"name":"Alice Updated","email":"alice@example.com"}'
curl -i -X DELETE http://localhost:8080/api/v1/users/1
```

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
go test ./internal/repository/mysql -run Integration -count=1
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

## 6. 目录说明

- cmd/server：进程入口、依赖组装和生命周期管理。
- internal/config：环境配置解析。
- internal/domain：领域实体。
- internal/service：业务规则和 Repository 接口。
- internal/handler：Gin HTTP 适配和错误映射。
- internal/repository/mysql：SQL 实现与迁移。
- internal/repository/mysql/001_init.sql：初始化数据库结构，并通过 go:embed 编译进程序。
- api/openapi.yaml：HTTP API 契约，供前后端联调与接口评审。

## 7. API 契约

接口定义见 [api/openapi.yaml](./api/openapi.yaml)。修改路由、参数或响应时，应同步更新 OpenAPI，并为新增行为补充 Handler 与集成测试。

## 8. 当前边界与下一步

这是教学用的第一版 CRUD 服务，不包含用户认证、授权、密码、Redis、分布式事务和生产级迁移版本管理。后续练习应先增加 repository/service/handler 的失败路径测试，再逐步实现认证授权、可观测性和版本化迁移。不要把“能启动”误认为“已达到生产安全标准”。
