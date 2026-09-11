# go-mvc-server

一个用 **Go 标准库** 实现的 MVC 分层 Web 服务示例：既有面向浏览器的 HTML 页面（View 的经典用法），也有一套带统一响应包体的 JSON API，还配齐了配置、日志、中间件、探针、测试、构建与容器化等工程化设施。

> 为什么没有第三方依赖？本仓库在**离线环境**中完成，`go get` 不可用，因此全部能力都基于标准库实现（Go 1.22+ 增强的 `net/http.ServeMux` 路由、`log/slog` 结构化日志、`html/template` + `go:embed` 模板内嵌）。这恰好也说明：一个规范的 Go Web 服务并不必然依赖框架。文末给出切换到 **Gin + GORM** 的最小改造路径。

---

## 特性

- **零第三方依赖**：`go.mod` 里只有模块声明与 Go 版本，`go build` 不需要联网。
- **严格分层**：`cmd` → `internal/app` → `router` → `controller` → `service` → `repository` → `model`，依赖只能自上而下。
- **MVC 完整闭环**：Controller 只做协议转换，Model 承载领域规则，View 同时负责 JSON 包体与 HTML 渲染。
- **统一响应包体**：所有 JSON 接口返回 `{ code, message, data, errors, request_id, timestamp }`。
- **领域错误 → HTTP 状态码** 的映射集中在一处（`internal/controller/controller.go` 的 `toHTTPError`），领域层完全不感知 HTTP。
- **中间件链**：请求 ID、访问日志、panic 恢复、CORS、安全响应头；404 兜底会按路径类型返回 JSON 或 HTML，并正确保留 405 与 `Allow` 头。
- **强类型配置**：环境变量 + 命令行 flag，加载后立即归一化并校验，非法配置在启动期就失败。
- **结构化日志**：`log/slog`，支持 text / json 两种格式与级别解析，访问日志按状态码分级。
- **优雅关闭**：`SIGINT` / `SIGTERM` 触发排水式关闭，超时后强制退出。
- **Kubernetes 风格探针**：`/healthz`（存活，不检查依赖）、`/readyz`（就绪，逐项检查）、`/versionz`（构建信息）。
- **测试覆盖**：全部 16 个包都有测试，语句覆盖率 86%–99%（详见下文）。

---

## 快速开始

### 环境要求

| 项目 | 要求 |
| --- | --- |
| Go | 1.24 或更高（用到 `ServeMux` 增强路由、`slog`、`t.Context()`） |
| 操作系统 | Windows / Linux / macOS 均可 |
| 外部依赖 | 无（数据源为进程内存） |

### 直接运行

```bash
go run ./cmd/server
```

启动后终端会打印可点击的入口地址：

```text
  go-mvc-server dev (development)

  首页       http://localhost:8080/
  用户管理   http://localhost:8080/users
  JSON API   http://localhost:8080/api/v1/users
  健康检查   http://localhost:8080/healthz   http://localhost:8080/readyz

  按 Ctrl+C 优雅关闭
```

默认会写入 6 条演示数据（`SEED_DEMO_DATA=true`），使用**固定 UUID**，因此下面的 curl 示例可以原样复制执行。

### 常用启动参数

```bash
server -addr 127.0.0.1:9090 -log-level debug      # 覆盖监听地址与日志级别
server -env production -log-format json -no-seed   # 生产形态：JSON 日志、不写演示数据
server -version                                    # 打印构建信息后退出
server -h                                          # 查看完整用法
```

配置优先级：**命令行 flag > 环境变量 > 内置默认值**。flag 会被翻译成环境变量键，从而复用同一套解析与校验逻辑。

### Windows（PowerShell）

```powershell
./scripts/run.ps1                 # 开发模式启动（debug 日志 + 文本格式）
./scripts/run.ps1 -Port 9090      # 指定端口
./scripts/build.ps1               # 编译到 bin/server.exe 并注入版本信息
./scripts/check.ps1 -Fix          # 质量门禁：格式化 + vet + 测试 + 覆盖率
```

> 脚本同时兼容 Windows PowerShell 5.1 与 PowerShell 7+：文件以带 BOM 的 UTF-8 保存，调用 `go` 时统一使用 `-flag value` 的空格写法。5.1 对这两点都很敏感，原因见下方「常见问题」。

### Linux / macOS（Make）

```bash
make help        # 查看全部目标
make run         # 开发模式启动
make build       # 编译到 bin/server
make check       # 格式检查 + go vet + 竞态测试
make cover       # 覆盖率报告（低于 60% 阈值即失败）
make docker-build
```

### Docker

```bash
docker build --build-arg VERSION=1.0.0 --build-arg COMMIT=$(git rev-parse --short HEAD) -t go-mvc-server:1.0.0 .
docker run --rm -p 8080:8080 go-mvc-server:1.0.0
curl -s http://127.0.0.1:8080/readyz
```

镜像为多阶段构建，运行阶段基于 `alpine`、以非 root 用户运行、内置 `HEALTHCHECK`。

---

## 试用接口

```bash
BASE=http://127.0.0.1:8080

# 探针
curl -s $BASE/healthz
curl -s $BASE/readyz
curl -s $BASE/versionz

# 分页 + 过滤 + 排序
curl -s "$BASE/api/v1/users?page=1&page_size=5&keyword=a&status=active&sort_by=created_at&order=desc"

# 创建（201 + Location 头）
curl -s -i -X POST $BASE/api/v1/users \
  -H 'Content-Type: application/json' \
  -d '{"name":"李四","email":"lisi@example.com","status":"active"}'

# 查询单个（把 <user-id> 换成上一步返回的 id，或用演示数据的固定 id）
curl -s $BASE/api/v1/users/6f1e2a34-5b6c-4d7e-8f90-1a2b3c4d5e60

# 部分更新：只提交需要改的字段
curl -s -X PATCH $BASE/api/v1/users/<user-id> \
  -H 'Content-Type: application/json' -d '{"name":"李四（已改名）"}'

# 状态流转（disabled 是终态，再流转会得到 409）
curl -s -X PATCH $BASE/api/v1/users/<user-id>/status \
  -H 'Content-Type: application/json' -d '{"status":"inactive"}'

# 删除（204）
curl -s -i -X DELETE $BASE/api/v1/users/<user-id>

# 复现 400：查看 errors 字段明细
curl -s -X POST $BASE/api/v1/users -H 'Content-Type: application/json' -d '{"name":"","email":"not-an-email"}'

# 复现 409：邮箱已存在
curl -s -X POST $BASE/api/v1/users -H 'Content-Type: application/json' -d '{"name":"重复邮箱","email":"alice@example.com"}'

# 复现 404
curl -s $BASE/api/v1/users/00000000-0000-4000-8000-000000000000
```

---

## 目录结构

```text
server/
├── cmd/
│   └── server/              # 进程入口：flag 解析、信号监听、退出码
│       ├── main.go
│       └── main_test.go
├── internal/                # 私有实现，外部模块无法导入
│   ├── app/                 # 组装根（composition root）+ HTTP 生命周期
│   │   ├── app.go           #   New / NewServer / Run / Shutdown
│   │   └── seed.go          #   演示数据（固定 UUID，幂等）
│   ├── config/              # 环境变量驱动的强类型配置 + 校验
│   ├── model/               # M：领域实体、值对象、状态机、领域错误
│   ├── repository/          # M：数据访问接口与内存实现
│   ├── service/             # 业务用例编排（唯一性、状态流转、分页收敛）
│   ├── dto/                 # HTTP 边界的数据契约与视图模型
│   ├── view/                # V：JSON 包体 + html/template 渲染
│   │   ├── view.go
│   │   └── templates/       #   go:embed 内嵌的 HTML 模板
│   ├── middleware/          # 请求 ID、日志、恢复、CORS、安全头
│   ├── controller/          # C：请求解析 → 校验 → 调用 service → 交给 view
│   └── router/              # 路由表装配、404 兜底、中间件编排
├── pkg/                     # 可跨项目复用的通用能力
│   ├── buildinfo/           #   -ldflags 注入的版本信息
│   ├── httpx/               #   错误模型、JSON 解码、查询绑定、响应写出
│   ├── logx/                #   slog 构建与级别解析
│   ├── uuid/                #   UUID v4 生成与解析
│   └── valid/               #   无反射的累积式字段校验
├── configs/app.env.example  # 环境变量样例
├── scripts/                 # PowerShell 脚本（run / build / check）
├── docs/                    # 架构说明、编码规范、OpenAPI
├── Makefile  Dockerfile  .golangci.yml  .editorconfig
└── go.mod
```

`internal` 与 `pkg` 的划分遵循 Go 社区惯例：`pkg/*` 不含任何业务语义、可被其它项目直接复用；`internal/*` 是本服务私有的分层实现，编译器会强制阻止外部导入。

---

## 架构与依赖方向

```text
        ┌──────────────────────────────────────────────┐
        │  cmd/server        进程入口、信号、退出码     │
        └───────────────┬──────────────────────────────┘
                        │
        ┌───────────────▼──────────────────────────────┐
        │  internal/app      组装根 + 生命周期          │
        └───────────────┬──────────────────────────────┘
                        │
        ┌───────────────▼──────────────────────────────┐
        │  internal/router   路由表 + 中间件链          │
        └───────────────┬──────────────────────────────┘
                        │
        ┌───────────────▼──────────────────────────────┐
        │  internal/controller        C：协议转换       │
        └──────┬──────────────────────────┬────────────┘
               │                          │
   ┌───────────▼──────────┐   ┌───────────▼───────────┐
   │ internal/service     │   │ internal/view   V     │
   │ 业务用例编排          │   │ JSON 包体 + HTML 渲染  │
   └───────────┬──────────┘   └───────────┬───────────┘
               │                          │
   ┌───────────▼──────────┐               │
   │ internal/repository  │               │
   │ 数据访问抽象          │               │
   └───────────┬──────────┘               │
               │                          │
        ┌──────▼──────────────────────────▼────────────┐
        │  internal/dto   ·   internal/model    M      │
        └──────────────────────┬───────────────────────┘
                               │
        ┌──────────────────────▼───────────────────────┐
        │  pkg/*   httpx · valid · logx · uuid · info   │
        └──────────────────────────────────────────────┘
```

几条硬约束（在 `docs/CODING_STANDARDS.md` 中有完整说明）：

1. `model` 处于最底层，**不得**导入 `net/http`、不得感知 JSON 字段名。
2. `service` 不感知 HTTP；业务规则（邮箱唯一、状态机、分页上限）只写在这里。
3. `controller` 不写业务规则、不直接访问 `repository`、不手工拼 JSON/HTML。
4. `middleware` 只依赖 `pkg/*` 与标准库；需要写业务响应体时通过 `ErrorHandler` 回调由 `view` 注入，避免 `middleware → view` 的反向依赖。
5. 所有跨层装配只在 `internal/app` 完成，不使用全局变量与包级 `init`。

---

## 接口一览

### 探针

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/healthz` | 存活探针：进程能响应即 200，**不检查任何依赖** |
| GET | `/readyz` | 就绪探针：逐项执行依赖检查，任一失败返回 503 |
| GET | `/versionz` | 返回 version / commit / date / go_version / platform |

存活探针刻意不检查外部依赖——依赖抖动不应该触发容器重启风暴。

### HTML 页面

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/` | 首页：架构分层说明、接口清单、curl 速查、实时统计 |
| GET | `/users` | 用户列表页：关键字搜索、状态筛选、排序、分页 |
| POST | `/users` | 表单创建用户，成功后 303 跳转（POST-Redirect-GET） |
| GET | `/favicon.ico` | 直接返回 204，避免无意义的 404 日志 |

### JSON API（前缀由 `API_PREFIX` 配置，默认 `/api/v1`）

| 方法 | 路径 | 成功码 | 说明 |
| --- | --- | --- | --- |
| GET | `{prefix}/users` | 200 | 分页查询，支持 `keyword` / `status` / `sort_by` / `order` / `page` / `page_size` |
| POST | `{prefix}/users` | 201 | 创建用户，响应带 `Location` 头 |
| GET | `{prefix}/users/{id}` | 200 | 按 ID 查询 |
| PUT | `{prefix}/users/{id}` | 200 | 部分更新（与 PATCH 等价） |
| PATCH | `{prefix}/users/{id}` | 200 | 部分更新，仅对显式提供的字段生效 |
| PATCH | `{prefix}/users/{id}/status` | 200 | 状态流转，遵循领域状态机 |
| DELETE | `{prefix}/users/{id}` | 204 | 删除用户 |

查询参数：

| 参数 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `keyword` | string | 空 | 名称或邮箱模糊匹配，大小写不敏感，最长 64 字符 |
| `status` | string | 空 | `active` / `inactive` / `disabled` |
| `sort_by` | string | `created_at` | `created_at` / `updated_at` / `name` / `email`（白名单，杜绝注入） |
| `order` | string | `desc` | `asc` / `desc` |
| `page` | int | 1 | 小于 1 时归一化为 1 |
| `page_size` | int | `API_DEFAULT_PAGE_SIZE`(20) | 超过 `API_MAX_PAGE_SIZE`(100) 时被截断 |

机器可读的接口契约见 `docs/openapi.yaml`。

---

## 统一响应包体

### 成功

```json
{
  "code": 0,
  "message": "ok",
  "data": {
    "items": [
      {
        "id": "6f1e2a34-5b6c-4d7e-8f90-1a2b3c4d5e60",
        "name": "张伟",
        "email": "zhangwei@example.com",
        "status": "active",
        "created_at": "2026-09-06T12:00:00Z",
        "updated_at": "2026-09-06T12:00:00Z"
      }
    ],
    "total": 6,
    "page": 1,
    "size": 20,
    "pages": 1
  },
  "request_id": "6f9c1e2a-...",
  "timestamp": 1788624000000
}
```

约定：`code = 0` 表示成功；`data` 在出错时省略；空列表序列化为 `[]` 而非 `null`；`request_id` 与响应头 `X-Request-ID` 一致，排障时优先提供它。

### 失败

```json
{
  "code": 40900,
  "message": "email already registered",
  "request_id": "6f9c1e2a-...",
  "timestamp": 1788624000000
}
```

### 字段校验失败

一次返回**全部**字段问题，前端可以一次性提示：

```json
{
  "code": 40000,
  "message": "request validation failed",
  "errors": [
    { "field": "name",  "message": "不能为空" },
    { "field": "email", "message": "必须是合法的邮箱地址" }
  ],
  "request_id": "6f9c1e2a-...",
  "timestamp": 1788624000000
}
```

---

## 业务错误码

约定：`<HTTP 状态码> * 100 + 两位序号`，`0` 表示成功。客户端据此做精确分支，而不必解析自然语言消息。

| code | HTTP | 含义 |
| --- | --- | --- |
| 0 | 2xx | 成功 |
| 40000 | 400 | 请求语法或参数不合法（含 JSON 解析失败、字段校验失败） |
| 40100 | 401 | 缺少或无效的认证凭据 |
| 40300 | 403 | 已认证但无权限 |
| 40400 | 404 | 资源或路由不存在 |
| 40900 | 409 | 与当前资源状态冲突（邮箱重复、非法状态流转） |
| 41300 | 413 | 请求体超出 `API_MAX_BODY_BYTES` |
| 42200 | 422 | 格式正确但语义无法处理（如路径参数不是合法 UUID） |
| 50000 | 500 | 服务内部错误（对外消息不含实现细节） |
| 50300 | 503 | 服务暂不可用（依赖不可达或请求被取消） |
| 50400 | 504 | 上游超时 |

领域错误 → HTTP 状态的完整映射见 `internal/controller/controller.go` 的 `toHTTPError`。

---

## 领域状态机

```text
  active ◄──────────► inactive      （双向可逆）
     │                    │
     │                    │
     └───────► disabled ◄─┘         （任意状态都可禁用）
                  │
                  └──► ✗ 终态，任何后续流转都返回 409
```

- `active → inactive`、`inactive → active` 允许；
- 任意状态 `→ disabled` 允许；
- `disabled` 是**终态**，再次流转返回 409（`code = 40900`）；
- 重复设置为当前状态视为幂等成功。

---

## 配置项

全部配置都有安全的内置默认值，**开箱即用**；样例见 `configs/app.env.example`。

| 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `APP_NAME` | `go-mvc-server` | 应用名，展示在页面与日志中 |
| `APP_ENV` | `development` | `development` / `test` / `production` |
| `APP_DEBUG` | `false` | 生产环境开启会触发启动告警 |
| `SERVER_HOST` | `0.0.0.0` | 监听地址 |
| `SERVER_PORT` | `8080` | 监听端口，1–65535 |
| `SERVER_READ_TIMEOUT` | `15s` | 读取整个请求的超时 |
| `SERVER_WRITE_TIMEOUT` | `15s` | 写出响应的超时 |
| `SERVER_IDLE_TIMEOUT` | `60s` | keep-alive 空闲超时 |
| `SERVER_SHUTDOWN_TIMEOUT` | `10s` | 优雅关闭的排水时长 |
| `LOG_LEVEL` | `info` | `debug` / `info` / `warn` / `error`，也支持 `INFO+2` 形式 |
| `LOG_FORMAT` | `text` | `text` / `json` |
| `LOG_ADD_SOURCE` | `false` | 输出调用位置，仅建议开发环境开启 |
| `CORS_ALLOWED_ORIGINS` | `*` | 逗号分隔白名单；开启凭据时不得使用 `*` |
| `CORS_ALLOWED_METHODS` | 常用 6 种 | 逗号分隔 |
| `CORS_ALLOWED_HEADERS` | `Content-Type,Authorization,X-Request-ID` | 逗号分隔 |
| `CORS_ALLOW_CREDENTIALS` | `false` | 为 true 时 `Allow-Origin` 强制回显具体来源并附带 `Vary: Origin` |
| `CORS_MAX_AGE` | `12h` | 预检结果缓存时长 |
| `API_PREFIX` | `/api/v1` | JSON 接口前缀，必须以 `/` 开头且不以 `/` 结尾 |
| `API_MAX_BODY_BYTES` | `1048576` | 请求体上限，1 字节 – 64 MiB |
| `API_DEFAULT_PAGE_SIZE` | `20` | 默认页大小 |
| `API_MAX_PAGE_SIZE` | `100` | 页大小上限，硬上限 1000 |
| `DB_DRIVER` | `memory` | 目前仅实现内存驱动 |
| `DB_DSN` | 空 | 非 memory 驱动时必填 |
| `SEED_DEMO_DATA` | `true` | 启动时写入 6 条演示数据 |

所有环境变量在加载阶段统一解析，**任何一项非法都会聚合后一次性报错**，不会让你反复重启才发现下一个拼写错误。

---

## 开发工作流

```bash
gofmt -l -w .                    # 格式化
go vet ./...                     # 官方静态检查
go test ./... -count=1           # 全量测试
go test ./... -count=1 -race     # 竞态检测（需要可用的 64 位 C 工具链）
go test ./... -cover             # 覆盖率
golangci-lint run ./...          # 完整 lint（配置见 .golangci.yml）
```

一键执行：PowerShell 用 `./scripts/check.ps1 -Fix`，类 Unix 用 `make check`。

当前覆盖率：

```text
cmd/server                90.4%      internal/router       94.9%
internal/app              86.3%      internal/service      95.4%
internal/config           97.3%      internal/view         92.2%
internal/controller       94.4%      pkg/httpx             97.6%
internal/dto              98.9%      pkg/logx              94.1%
internal/middleware       99.4%      pkg/uuid              94.3%
internal/model            99.1%      pkg/valid             90.5%
internal/repository       98.3%
```

测试风格约定：表驱动 + 中文子测试名；HTTP 层用 `httptest.NewRecorder` 直接驱动 handler，**不绑定真实端口**；只有 `internal/app` 与 `cmd/server` 的集成测试会申请一个内核分配的空闲端口，用于验证真实监听与优雅关闭。

---

## 换成 Gin + GORM 需要改什么

当前实现刻意只用标准库。接入网络后，迁移成本被架构限制在了很小的范围：

```bash
go get github.com/gin-gonic/gin
go get gorm.io/gorm gorm.io/driver/mysql
```

**1. 路由与中间件（`internal/router`）**

`ServeMux` 的模式字符串换成 Gin 的分组与参数占位符即可，控制器方法体几乎不用改：

```go
// 现在
mux.HandleFunc("GET "+base+"/{id}", c.handleGet)
id := r.PathValue("id")

// 换成 Gin
api.GET("/users/:id", c.handleGet)
id := c.Param("id")
```

`middleware` 里的每个函数都是 `func(http.Handler) http.Handler`，用 `gin.WrapH` / `gin.HandlerFunc` 适配即可；`view.Failure` 的签名与 `middleware.ErrorHandler` 完全一致，替换成 `c.JSON(...)` 也不影响其它层。

**2. 数据访问（`internal/repository`）**

新增一个 `GormUserRepository` 实现既有的 `UserRepository` 接口，然后在 `internal/app/app.go` 的 `newRepository` 里补一个 `case`：

```go
func newRepository(cfg *config.Config) (repository.UserRepository, error) {
	switch cfg.Database.Driver {
	case config.DriverMemory:
		return repository.NewMemoryUserRepository(), nil
	case "mysql":
		db, err := gorm.Open(mysql.Open(cfg.Database.DSN))
		if err != nil {
			return nil, fmt.Errorf("app: open mysql: %w", err)
		}
		return repository.NewGormUserRepository(db)
	}
	return nil, fmt.Errorf("app: unsupported database driver %q", cfg.Database.Driver)
}
```

**因为 `service` 只依赖接口，业务代码、控制器、视图、测试全都不需要改动。** 这也是把仓储抽象单独放一层的价值所在。

**3. 校验（`pkg/valid` → `go-playground/validator`）**

如果想改用标签驱动校验，只需重写 `internal/dto` 里各 `Validate()` 方法的实现；`valid.Errors` 与 `dto.FieldError` 的字段结构（`field` / `message`）保持不变，响应契约就不会破坏。

---

## 安全考量

- **请求体上限**：`http.MaxBytesReader` + `API_MAX_BODY_BYTES`，HTML 表单另有 64 KiB 上限。
- **JSON 严格解析**：`DisallowUnknownFields` 拒绝拼错的字段，并校验尾部多余内容，防止一个请求体塞多个 JSON 文档。
- **排序字段白名单**：`sort_by` 只能取 `model.SortableUserFields` 中的值，从根本上杜绝 ORDER BY 注入。
- **模板自动转义**：`html/template` 上下文感知转义，用户数据不会造成 XSS（测试 `TestViewHTMLEscapesUserData` 覆盖）。
- **错误信息不外泄**：`httpx.Error` 把「对外消息」与「内部原因」分开，内部原因只进日志。
- **CORS 规范约束**：开启凭据时强制回显具体来源并附带 `Vary: Origin`，不使用 `*`。
- **安全响应头**：`X-Content-Type-Options`、`Referrer-Policy`、`COOP`、`CORP`、`X-Frame-Options`、严格的 CSP；不下发已被现代浏览器移除的 `X-XSS-Protection`。
- **请求 ID 清洗**：客户端传入的 `X-Request-ID` 超过 128 字节或含控制字符时一律丢弃并重新生成，防止日志注入。
- **超时全覆盖**：`ReadTimeout` / `ReadHeaderTimeout` / `WriteTimeout` / `IdleTimeout` 全部显式设置（net/http 默认是 0，即永不超时），缓解 Slowloris。
- **最小权限容器**：非 root 用户运行，`CGO_ENABLED=0` 静态二进制。

> `ClientIP` 会读取 `X-Forwarded-For` / `X-Real-IP`，这两个头可被客户端伪造。只有当服务确实部署在可信反向代理之后时才应信任它们；若直接暴露，请在代理处覆盖这些头。

---

## 常见问题

**`go test -race` 报 `cc1.exe: sorry, unimplemented: 64-bit mode not compiled in`？**
竞态检测依赖 cgo，需要一个 64 位的 C 工具链（如 MSYS2 的 `mingw-w64-x86_64-gcc`）。`scripts/check.ps1` 会自动探测并在不可用时降级为普通测试。

**Windows PowerShell 5.1 下测试全绿，却读不到 `coverage.out`？**
5.1 解析原生命令参数时会在 `=` 之后的第一个 `.` 处截断：`-coverprofile=coverage.out` 被拆成 `-coverprofile=coverage` 与 `.out` 两个参数，覆盖率被写进没有扩展名的 `coverage` 文件，而 `go test` 依旧返回 0。改用空格写法 `-coverprofile coverage.out` 即可，PowerShell 7+ 两种写法都正常。仓库里的 `scripts/*.ps1` 已统一使用空格写法。

**运行 `scripts/*.ps1` 报「字符串缺少终止符」或中文全是乱码？**
脚本被存成了不带 BOM 的 UTF-8。Windows PowerShell 5.1 会按系统 ANSI 代码页（中文机器是 GBK）解码无 BOM 文件，中文注释乱码，还会吞掉字符串的收尾引号导致解析失败。把脚本另存为「带 BOM 的 UTF-8」即可，`.editorconfig` 已用 `[*.ps1] charset = utf-8-bom` 固定这条约定；PowerShell 7+ 不受影响。

**端口被占用？**
用 `-addr 127.0.0.1:0` 或 `-port 9090` 换一个端口；`-addr` 传 `:0` 时由内核分配空闲端口。

**想从空数据开始？**
启动时加 `-no-seed`，或设置 `SEED_DEMO_DATA=false`。

**演示数据的 ID 是固定的吗？**
是。`internal/app/seed.go` 使用固定 UUID，这样文档里的 curl 示例可以开箱即用；重复启动会因为邮箱冲突被静默跳过，具备幂等性。

---

## 延伸阅读

- `docs/ARCHITECTURE.md`：分层职责、依赖方向、一次请求的完整时序。
- `docs/CODING_STANDARDS.md`：本项目遵循的 Go 编写规范与约束清单。
- `docs/openapi.yaml`：JSON API 的机器可读契约。
