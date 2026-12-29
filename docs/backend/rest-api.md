# REST API 与分层设计

> 本课目标：从“浏览器发出一个请求”开始，理解后端服务如何接收请求、解析参数、执行业务、访问数据并返回 JSON。完成本课后，你应该能够使用 Go 和 Gin 编写一个结构清晰、可测试、可维护的 REST API，而不是只会把所有代码写在一个 main.go 里。

## 1. 先理解后端服务在做什么

假设你正在开发一个用户管理系统。前端页面需要展示用户列表、创建用户、修改用户资料和删除用户。前端不会直接操作服务器内存或数据库，而是通过网络向后端发送请求。

一次典型交互如下：

1. 用户在页面点击“创建用户”。
2. 浏览器向后端发送 HTTP 请求，请求中包含方法、URL、请求头和 JSON 请求体。
3. 后端找到负责该 URL 的路由。
4. 对应的处理函数读取并校验请求参数。
5. 业务层检查用户名是否重复、邮箱是否合法等规则。
6. 数据访问层将数据写入数据库。
7. 后端将处理结果编码成 JSON，并设置 HTTP 状态码返回。
8. 浏览器根据响应更新页面。

这就是 Web 后端最核心的工作：**接收请求、执行业务、读写数据、返回响应**。

### 1.1 客户端、服务端和 API

- 客户端（Client）：发起请求的一方，例如浏览器、手机 App、命令行程序。
- 服务端（Server）：接收请求并提供服务的程序。
- API（Application Programming Interface）：双方约定的调用规则。Web API 通常通过 HTTP 暴露。
- Endpoint：一个具体的 API 地址，例如 `GET /api/v1/users`。

API 不只是一个 URL。它还包含 HTTP 方法、参数格式、响应结构、状态码、认证要求和错误语义。前后端必须遵守同一份约定。

## 2. HTTP 基础：看懂每一个请求

HTTP 是一种请求—响应协议。客户端发送 Request，服务端返回 Response。一次请求通常包含：

```http
POST /api/v1/users HTTP/1.1
Host: localhost:8080
Content-Type: application/json
Accept: application/json

{
  "name": "Alice",
  "email": "alice@example.com"
}
```

逐项理解：

- `POST`：请求方法，表示希望创建资源。
- `/api/v1/users`：请求路径，表示用户资源集合。
- `HTTP/1.1`：协议版本。
- `Host`：目标主机。
- `Content-Type`：请求体采用什么格式，这里是 JSON。
- `Accept`：客户端希望接收什么格式。
- 空行之后是请求体（Body）。

服务端可能返回：

```http
HTTP/1.1 201 Created
Content-Type: application/json

{
  "code": 0,
  "message": "created",
  "data": {
    "id": 101,
    "name": "Alice",
    "email": "alice@example.com"
  }
}
```

### 2.1 常见 HTTP 方法

| 方法 | 常见用途 | 是否通常携带请求体 |
|---|---|---|
| GET | 查询资源 | 否 |
| POST | 创建资源、提交操作 | 是 |
| PUT | 整体替换资源 | 是 |
| PATCH | 部分更新资源 | 是 |
| DELETE | 删除资源 | 通常否 |

不要把方法理解成绝对限制：真实 API 仍需结合业务约定。但应尽量保持语义一致。

### 2.2 URL 的组成与参数

`GET /api/v1/users/101?include=profile&page=1` 中：

- `/api/v1/users/101` 是路径。
- `101` 是路径参数，表示某个具体用户。
- `include=profile`、`page=1` 是查询参数，常用于筛选、排序和分页。

请求体通常用于创建或更新资源。请求头通常携带内容类型、认证凭证、请求追踪 ID 等元信息。

### 2.3 必须理解的状态码

| 状态码 | 含义 | 常见场景 |
|---|---|---|
| 200 OK | 请求成功 | 查询、更新成功 |
| 201 Created | 创建成功 | 新用户已创建 |
| 204 No Content | 成功但没有响应体 | 删除成功 |
| 400 Bad Request | 请求格式或参数错误 | JSON 无法解析、参数不合法 |
| 401 Unauthorized | 尚未通过身份认证 | 未登录或令牌无效 |
| 403 Forbidden | 已识别身份，但无权操作 | 普通用户访问管理员资源 |
| 404 Not Found | 资源或路由不存在 | 用户 ID 不存在 |
| 409 Conflict | 与当前资源状态冲突 | 用户名重复 |
| 422 Unprocessable Entity | 语法正确但业务语义不合法 | 字段组合不满足规则 |
| 500 Internal Server Error | 服务端未预期错误 | 数据库故障、程序异常 |

注意：401 和 403 不一样；404 也不应该被随意替换成 500。状态码是 API 契约的一部分。

## 3. REST 是什么，怎样设计资源

REST 是一种面向资源的架构风格。入门时可以先掌握三个原则：

1. 用名词表示资源，而不是把动作全部写进 URL。
2. 用 HTTP 方法表达对资源的操作。
3. 通过统一的表示形式（例如 JSON）交换资源状态。

推荐：

```text
GET    /api/v1/users       查询用户列表
GET    /api/v1/users/101   查询一个用户
POST   /api/v1/users       创建用户
PUT    /api/v1/users/101   整体更新用户
PATCH  /api/v1/users/101   部分更新用户
DELETE /api/v1/users/101   删除用户
```

不推荐把所有操作都设计成：

```text
/getUser
/createUser
/updateUser
/deleteUser
```

### 3.1 资源命名建议

- 资源路径使用名词，集合通常使用复数形式：`users`、`orders`。
- 路径层级表达从属关系：`/users/101/orders`。
- 版本可以放在路径中：`/api/v1`。
- 过滤、排序、分页通常放在查询参数中：`?status=active&page=1&page_size=20`。
- 不要把可变业务数据塞进路径名称中。

### 3.2 分页接口示例

请求：

```http
GET /api/v1/users?page=2&page_size=20&keyword=alice
```

响应：

```json
{
  "code": 0,
  "message": "ok",
  "data": {
    "items": [],
    "page": 2,
    "page_size": 20,
    "total": 135,
    "total_pages": 7
  }
}
```

服务端需要校验页码和每页数量，例如 page 小于 1 时设为 1，page_size 不允许无限大。数据库查询还需要使用稳定的排序，避免翻页时记录顺序不确定。

## 4. 为什么要分层

初学者很容易把路由、参数解析、业务规则和数据库操作全部放在一个函数里。代码少的时候似乎很方便，但当功能增加后会出现：

- 一个函数几百行，很难定位问题。
- HTTP 参数解析和业务规则混在一起，无法脱离 HTTP 单独测试。
- 数据库更换时，需要修改大量业务代码。
- 多个接口重复实现同一条业务规则。
- 测试必须启动完整服务和数据库，成本很高。

分层就是让不同类型的工作各自有位置。常见结构：

```text
客户端
  |
  v
Router（路由：URL + HTTP 方法映射）
  |
  v
Handler / Controller（处理 HTTP：取参数、校验、组织响应）
  |
  v
Service（业务逻辑：规则、流程、事务边界）
  |
  v
Repository（数据访问：查询、插入、更新、删除）
  |
  v
Database（MySQL / PostgreSQL 等）
```

### 4.1 每一层具体负责什么

| 层 | 应该做什么 | 不应该做什么 |
|---|---|---|
| Router | 注册路由、绑定中间件 | 编写业务规则 |
| Handler | 读取路径/查询/请求体参数，调用 Service，转换 HTTP 响应 | 直接拼复杂 SQL |
| Service | 实现业务规则、协调多个 Repository、控制事务 | 依赖 Gin 的 Context |
| Repository | 封装数据持久化细节 | 决定 HTTP 状态码 |
| Model | 表达领域实体和业务数据 | 直接作为所有 API 的响应结构 |
| DTO | 定义请求和响应的数据形状 | 承担复杂业务流程 |

**为什么 Service 不应该直接接收 `*gin.Context`？** 因为 Gin Context 属于 HTTP 框架。Service 应该能被 HTTP Handler、定时任务、消息消费者等不同入口复用。Service 接收普通 Go 类型和 `context.Context`，更容易测试，也更少依赖框架。

### 4.2 DTO、Model、Entity 有什么区别

以用户为例：

- Request DTO：客户端允许提交哪些字段。
- Domain Model：业务内部真正使用的用户对象。
- Database Model：数据库表字段映射（有些项目会与 Domain Model 合并）。
- Response DTO：允许返回给客户端的字段。

不要直接把数据库记录原样返回。数据库可能有 password_hash、内部备注、软删除标记等字段，这些内容不应该泄漏给客户端。

示例：

```go
// CreateUserRequest 是客户端创建用户时提交的数据。
type CreateUserRequest struct {
    Name  string `json:"name" binding:"required,min=2,max=50"`
    Email string `json:"email" binding:"required,email"`
}

// User 是业务层使用的领域对象。
type User struct {
    ID    int64
    Name  string
    Email string
}

// UserResponse 是 API 允许返回给客户端的数据。
type UserResponse struct {
    ID    int64  `json:"id"`
    Name  string `json:"name"`
    Email string `json:"email"`
}
```

这里的 struct tag（结构体标签）用于告诉 JSON 编码器字段名，也可被 Gin 的校验机制读取。它不是 Go 语法关键字，而是反射可以读取的元数据。

## 5. Gin 入门：从空项目创建 HTTP API

Gin 是 Go 生态中常用的 HTTP Web 框架。它在标准库 `net/http` 之上提供路由、参数绑定、中间件、校验和错误处理等便利能力。**学习 Gin 之前仍要理解 HTTP**，因为 Gin 不会替你决定 API 设计和业务边界。

### 5.1 创建项目

确认 Go 已安装：

```bash
go version
```

创建目录并初始化模块：

```bash
mkdir gin-user-api
cd gin-user-api
go mod init example.com/gin-user-api
go get github.com/gin-gonic/gin
```

创建 `main.go`：

```go
package main

import (
    "net/http"

    "github.com/gin-gonic/gin"
)

func main() {
    // Default 会创建带有 Logger 和 Recovery 中间件的 Engine。
    router := gin.Default()

    // 注册一个 GET 路由。
    router.GET("/ping", func(c *gin.Context) {
        c.JSON(http.StatusOK, gin.H{
            "message": "pong",
        })
    })

    // 启动 HTTP 服务。默认监听 0.0.0.0:8080。
    if err := router.Run(":8080"); err != nil {
        panic(err)
    }
}
```

运行：

```bash
go run .
```

另开一个终端：

```bash
curl -i http://localhost:8080/ping
```

预期响应包含 `HTTP/1.1 200 OK` 和 JSON：`{"message":"pong"}`。

逐行理解：

- `gin.Default()` 创建路由引擎，并安装常用日志和 panic 恢复中间件。
- `router.GET` 将 HTTP 方法和路径绑定到处理函数。
- `*gin.Context` 是 Gin 为一次请求提供的上下文对象，包含请求、响应和参数操作能力。
- `c.JSON` 设置 JSON 响应并写出状态码。
- `router.Run` 启动监听。真实生产服务通常进一步使用 `http.Server` 配置超时和优雅关闭。

### 5.2 路由参数、查询参数和请求体

```go
package main

import (
    "net/http"

    "github.com/gin-gonic/gin"
)

type CreateUserRequest struct {
    Name  string `json:"name" binding:"required,min=2,max=50"`
    Email string `json:"email" binding:"required,email"`
}

func main() {
    r := gin.Default()

    // 路径参数：/users/42
    r.GET("/users/:id", func(c *gin.Context) {
        id := c.Param("id")
        c.JSON(http.StatusOK, gin.H{"id": id})
    })

    // 查询参数：/users?page=2&page_size=10
    r.GET("/users", func(c *gin.Context) {
        page := c.DefaultQuery("page", "1")
        pageSize := c.DefaultQuery("page_size", "10")
        c.JSON(http.StatusOK, gin.H{
            "page": page,
            "page_size": pageSize,
        })
    })

    // JSON 请求体：POST /users
    r.POST("/users", func(c *gin.Context) {
        var req CreateUserRequest
        if err := c.ShouldBindJSON(&req); err != nil {
            c.JSON(http.StatusBadRequest, gin.H{
                "code": 40001,
                "message": "invalid request body",
            })
            return
        }

        c.JSON(http.StatusCreated, gin.H{
            "name": req.Name,
            "email": req.Email,
        })
    })

    _ = r.Run(":8080")
}
```

注意：上面的例子用于学习参数读取，page 仍是字符串。真实业务要用 `strconv.Atoi` 转成整数，并校验范围；路径 ID 也要校验是否为合法数字。不要认为绑定成功就代表业务一定合法。

### 5.3 ShouldBindJSON 与 BindJSON

- `ShouldBindJSON`：解析失败时把错误返回给你，由 Handler 决定响应格式。
- `BindJSON`：绑定失败时 Gin 会尝试写入 400 响应。

项目通常更希望统一错误响应，所以常使用 `ShouldBindJSON`，自行处理错误。不要对绑定错误直接返回 `err.Error()` 给客户端，因为底层错误信息可能暴露实现细节。

### 5.4 Gin 分组与版本管理

```go
api := r.Group("/api")
v1 := api.Group("/v1")
{
    v1.GET("/users", listUsers)
    v1.POST("/users", createUser)
    v1.GET("/users/:id", getUser)
}
```

分组可以统一添加认证、日志、限流等中间件。版本化的意义是允许服务在不破坏旧客户端的前提下演进接口。不要为了每个小改动都创建新版本，只有兼容性边界发生变化时才需要认真考虑版本升级。

## 6. 把 Gin Handler 和业务逻辑分开

下面用内存 Repository 演示分层。内存实现便于初学者运行，不代表生产环境应把数据存在内存中。

建议目录：

```text
gin-user-api/
├── cmd/
│   └── server/
│       └── main.go
├── internal/
│   ├── handler/
│   │   └── user.go
│   ├── service/
│   │   └── user.go
│   ├── repository/
│   │   └── user.go
│   └── model/
│       └── user.go
├── go.mod
└── go.sum
```

先定义领域模型和 Repository 接口：

```go
// internal/model/user.go
package model

type User struct {
    ID    int64
    Name  string
    Email string
}
```

```go
// internal/repository/user.go
package repository

import (
    "context"
    "errors"

    "example.com/gin-user-api/internal/model"
)

var ErrNotFound = errors.New("user not found")
var ErrEmailExists = errors.New("email already exists")

type UserRepository interface {
    Create(ctx context.Context, user model.User) (model.User, error)
    GetByID(ctx context.Context, id int64) (model.User, error)
}
```

Service 负责业务规则：

```go
// internal/service/user.go
package service

import (
    "context"
    "errors"
    "strings"

    "example.com/gin-user-api/internal/model"
    "example.com/gin-user-api/internal/repository"
)

var ErrInvalidUser = errors.New("invalid user")

type UserService struct {
    repo repository.UserRepository
}

func NewUserService(repo repository.UserRepository) *UserService {
    return &UserService{repo: repo}
}

func (s *UserService) Create(ctx context.Context, name, email string) (model.User, error) {
    name = strings.TrimSpace(name)
    email = strings.TrimSpace(strings.ToLower(email))

    if len(name) < 2 {
        return model.User{}, ErrInvalidUser
    }
    if !strings.Contains(email, "@") {
        return model.User{}, ErrInvalidUser
    }

    return s.repo.Create(ctx, model.User{
        Name: name,
        Email: email,
    })
}

func (s *UserService) Get(ctx context.Context, id int64) (model.User, error) {
    if id <= 0 {
        return model.User{}, ErrInvalidUser
    }
    return s.repo.GetByID(ctx, id)
}
```

这里展示几个关键点：

- 构造函数 `NewUserService` 通过参数接收 Repository，称为依赖注入。
- Service 不关心底层数据来自 MySQL 还是内存，只依赖接口。
- 业务校验放在 Service，避免多个入口绕过规则。
- `context.Context` 用于传递取消、超时和请求范围的元信息。
- 错误使用可识别的变量，Handler 可以通过 `errors.Is` 判断错误类型。

Handler 只负责 HTTP 适配：

```go
// internal/handler/user.go
package handler

import (
    "errors"
    "net/http"
    "strconv"

    "github.com/gin-gonic/gin"
    "example.com/gin-user-api/internal/repository"
    "example.com/gin-user-api/internal/service"
)

type UserHandler struct {
    service *service.UserService
}

func NewUserHandler(s *service.UserService) *UserHandler {
    return &UserHandler{service: s}
}

type createUserRequest struct {
    Name  string `json:"name" binding:"required"`
    Email string `json:"email" binding:"required"`
}

func (h *UserHandler) Create(c *gin.Context) {
    var req createUserRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        c.JSON(http.StatusBadRequest, gin.H{
            "code": "INVALID_REQUEST",
            "message": "name and email are required",
        })
        return
    }

    user, err := h.service.Create(c.Request.Context(), req.Name, req.Email)
    if err != nil {
        c.JSON(http.StatusUnprocessableEntity, gin.H{
            "code": "INVALID_USER",
            "message": "user data is invalid",
        })
        return
    }

    c.JSON(http.StatusCreated, gin.H{
        "data": gin.H{
            "id": user.ID,
            "name": user.Name,
            "email": user.Email,
        },
    })
}

func (h *UserHandler) Get(c *gin.Context) {
    id, err := strconv.ParseInt(c.Param("id"), 10, 64)
    if err != nil || id <= 0 {
        c.JSON(http.StatusBadRequest, gin.H{
            "code": "INVALID_ID",
            "message": "id must be a positive integer",
        })
        return
    }

    user, err := h.service.Get(c.Request.Context(), id)
    if errors.Is(err, repository.ErrNotFound) {
        c.JSON(http.StatusNotFound, gin.H{
            "code": "USER_NOT_FOUND",
            "message": "user not found",
        })
        return
    }
    if err != nil {
        c.JSON(http.StatusInternalServerError, gin.H{
            "code": "INTERNAL_ERROR",
            "message": "internal server error",
        })
        return
    }

    c.JSON(http.StatusOK, gin.H{
        "data": gin.H{
            "id": user.ID,
            "name": user.Name,
            "email": user.Email,
        },
    })
}
```

这是教学用的核心片段。要让它完整运行，还需要提供一个实现 `UserRepository` 接口的内存或数据库对象，并在 main 中组装依赖。真实项目应把重复的响应结构抽成 DTO，并统一错误处理，避免每个 Handler 手写相同 JSON。

## 7. 中间件：请求进入 Handler 之前和之后

中间件（Middleware）是包裹请求处理过程的函数。常见用途：

- 记录请求方法、路径、状态码和耗时。
- 恢复 panic，避免单个请求导致进程异常退出。
- 校验登录令牌。
- 设置跨域响应头（CORS）。
- 限流和请求 ID 生成。

Gin 中间件示例：

```go
func RequestID() gin.HandlerFunc {
    return func(c *gin.Context) {
        requestID := c.GetHeader("X-Request-ID")
        if requestID == "" {
            requestID = "generated-request-id" // 示例占位；生产环境应生成唯一 ID
        }

        c.Set("request_id", requestID)
        c.Header("X-Request-ID", requestID)

        c.Next() // 执行后续中间件和 Handler
    }
}
```

注册：

```go
r := gin.New()
r.Use(gin.Logger())
r.Use(gin.Recovery())
r.Use(RequestID())
```

`c.Next()` 会继续执行后续处理链；如果中间件在调用它之前直接返回，就可以阻止请求继续执行，例如认证失败时返回 401。

不要把所有逻辑都塞进中间件。中间件适合横切关注点（日志、认证、追踪），订单计算、库存扣减等业务逻辑应放在 Service。

## 8. 统一响应与错误处理

API 应尽量保持响应结构一致，例如：

成功：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "id": 101,
    "name": "Alice"
  },
  "request_id": "req-abc123"
}
```

失败：

```json
{
  "code": "USER_NOT_FOUND",
  "message": "user not found",
  "request_id": "req-abc123"
}
```

设计时注意：

1. HTTP 状态码表达协议层结果。
2. 业务错误码表达更具体的业务原因。
3. 面向用户的 message 应清晰、稳定，不暴露 SQL、文件路径、堆栈或密钥。
4. 日志中记录详细错误和 request_id，方便排查。
5. 不要把所有失败都返回 200，也不要把所有错误都返回 500。

可以定义统一 DTO：

```go
type APIResponse[T any] struct {
    Code      string `json:"code"`
    Message   string `json:"message"`
    Data      T      `json:"data,omitempty"`
    RequestID string `json:"request_id,omitempty"`
}
```

这是 Go 泛型的一个实际用途。若项目暂时不熟悉泛型，也可以先使用普通 struct 或 `any`，再逐步改进。

## 9. 参数校验与安全边界

校验分为不同层次：

- 格式校验：是否为合法 JSON、邮箱格式、数字格式。
- 字段校验：必填、长度、范围、枚举值。
- 业务校验：用户是否存在、状态是否允许修改、余额是否足够。
- 权限校验：当前用户是否有权操作目标资源。

不要只依赖前端校验。客户端输入永远是不可信的。

安全实践：

- 密码必须使用专门的密码哈希算法存储，不能明文保存，也不能使用普通 SHA256 代替密码哈希方案。
- SQL 使用参数化查询，避免字符串拼接造成 SQL 注入。
- 设置请求体大小限制和合理超时。
- 认证令牌不要放在 URL 查询参数中。
- 日志不要记录密码、完整令牌、密钥和敏感个人信息。
- 对跨域、Cookie、CSRF 等问题要根据认证方式正确配置，不能简单地对所有来源开放凭证。

## 10. 超时、取消与优雅关闭

HTTP 请求可能因为客户端断开、网路故障或上游超时而失去意义。应将 `c.Request.Context()` 传递到 Service 和 Repository，并让数据库调用支持取消。

生产服务不建议只调用 `router.Run`，可以用标准库 `http.Server`：

```go
srv := &http.Server{
    Addr:              ":8080",
    Handler:           router,
    ReadHeaderTimeout: 5 * time.Second,
    ReadTimeout:       10 * time.Second,
    WriteTimeout:      15 * time.Second,
    IdleTimeout:       60 * time.Second,
}
```

进程收到 SIGINT 或 SIGTERM 时，调用 `srv.Shutdown(ctx)`，让正在处理的请求有机会完成。超时配置应结合实际业务和请求体大小设置，不要盲目复制数字。

## 11. 如何测试 API

测试不应该依赖手动打开浏览器。Gin 可以配合 Go 标准库 `net/http/httptest`：

```go
func TestPing(t *testing.T) {
    gin.SetMode(gin.TestMode)
    r := gin.New()
    r.GET("/ping", func(c *gin.Context) {
        c.JSON(http.StatusOK, gin.H{"message": "pong"})
    })

    req := httptest.NewRequest(http.MethodGet, "/ping", nil)
    recorder := httptest.NewRecorder()
    r.ServeHTTP(recorder, req)

    if recorder.Code != http.StatusOK {
        t.Fatalf("want status %d, got %d", http.StatusOK, recorder.Code)
    }
    if !strings.Contains(recorder.Body.String(), "pong") {
        t.Fatalf("unexpected body: %s", recorder.Body.String())
    }
}
```

还需要补充以下测试：

| 场景 | 预期结果 |
|---|---|
| 创建请求缺少 name | 400 |
| 创建请求 JSON 格式错误 | 400 |
| 邮箱格式不合法 | 422（按项目约定） |
| 查询 ID 不是数字 | 400 |
| 查询不存在的用户 | 404 |
| 创建成功 | 201 |
| Repository 返回未知错误 | 500，响应不泄露内部信息 |

分层测试建议：

- Handler 测试：验证 HTTP 状态码、请求绑定和响应 JSON。
- Service 测试：验证业务规则，使用 fake/mock Repository。
- Repository 测试：验证 SQL 和数据库行为，可使用测试数据库或专门的集成测试环境。

## 12. 从开发到运行：完整操作清单

```bash
# 格式化代码
gofmt -w .

# 下载并整理依赖
go mod tidy

# 运行所有测试
go test ./...

# 查看测试覆盖率
go test ./... -cover

# 静态检查
go vet ./...

# 启动服务
go run ./cmd/server
```

使用 curl 验证：

```bash
# 健康检查
curl -i http://localhost:8080/health

# 创建用户
curl -i -X POST http://localhost:8080/api/v1/users \
  -H "Content-Type: application/json" \
  -d '{"name":"Alice","email":"alice@example.com"}'

# 查询用户
curl -i http://localhost:8080/api/v1/users/1
```

如果请求失败，按顺序检查：服务是否启动、端口是否正确、路由是否注册、HTTP 方法是否匹配、JSON 是否合法、Content-Type 是否正确、参数是否通过校验、日志中是否存在服务端错误。

## 13. 常见误区与排错

**误区一：所有代码都写在 Handler 中。**  
Handler 应尽量薄。它负责 HTTP 输入输出，不应该同时处理复杂业务和 SQL。

**误区二：把 Gin Context 传到所有层。**  
这样会让业务层与 Web 框架绑定。向下传递标准库的 `context.Context` 和明确的业务参数即可。

**误区三：所有错误都返回 200。**  
调用方无法正确判断请求是否成功，也会破坏监控和重试逻辑。

**误区四：把数据库 Model 直接返回。**  
可能泄露内部字段，也会让数据库结构变化直接影响 API 契约。

**误区五：认为有了 Gin 就自动安全。**  
框架只提供工具，认证、授权、输入校验、限流、超时和数据保护仍需要开发者设计。

**误区六：Service 里直接写 HTTP 状态码。**  
Service 不应知道 404 或 500。它返回可识别的业务错误，由 Handler 映射成 HTTP 状态码。

## 14. 本课练习：实现用户管理 REST API

请独立实现以下接口：

| 方法 | 路径 | 功能 |
|---|---|---|
| GET | /api/v1/health | 健康检查 |
| POST | /api/v1/users | 创建用户 |
| GET | /api/v1/users | 分页查询用户 |
| GET | /api/v1/users/:id | 查询用户详情 |
| PATCH | /api/v1/users/:id | 修改用户资料 |
| DELETE | /api/v1/users/:id | 删除用户 |

### 练习分级

**基础级**

- 使用 Gin 建立服务。
- 完成创建和查询接口。
- 使用 JSON 请求体和响应。
- 对缺少字段、非法 ID 返回正确状态码。

**进阶级**

- 按 Router、Handler、Service、Repository 分层。
- 为 Repository 编写内存实现。
- 增加分页、关键字搜索和邮箱唯一性校验。
- 定义统一响应 DTO 和业务错误码。

**工程级**

- Repository 改为 MySQL 实现。
- 使用数据库事务处理多步业务操作。
- 加入 request_id、结构化日志、认证中间件和优雅关闭。
- 为 Handler、Service、Repository 编写单元测试和集成测试。
- 提供 OpenAPI 文档，并通过自动化测试验证接口契约。

### 验收标准

完成后应满足：

- [ ] 能解释一次 HTTP 请求从路由到数据库再返回的完整过程。
- [ ] 能区分路径参数、查询参数、请求头和请求体。
- [ ] 能解释 GET、POST、PUT、PATCH、DELETE 的用途。
- [ ] 能说明 200、201、204、400、401、403、404、409、500 的差异。
- [ ] Handler 不直接操作数据库。
- [ ] Service 不依赖 Gin Context。
- [ ] Repository 通过接口隔离数据访问实现。
- [ ] 请求参数有格式校验和业务校验。
- [ ] 错误响应不暴露内部敏感信息。
- [ ] `go test ./...` 和 `go vet ./...` 通过。
- [ ] 能使用 curl 或 Postman 独立验证所有 API。

## 15. 推荐学习顺序

如果你是第一次接触 Go Web，不要一口气背完所有内容。建议按下面顺序动手：

1. 先用 curl 访问 `/ping`，理解请求和响应。
2. 使用 Gin 完成一个 GET 接口。
3. 完成 POST JSON 绑定，理解 struct tag 和校验错误。
4. 增加路径参数和查询参数。
5. 将 Handler 中的业务逻辑提取到 Service。
6. 定义 Repository 接口并实现内存存储。
7. 为接口补充测试。
8. 最后再接入 MySQL、认证和生产级中间件。

**学习重点不是记住 Gin 的 API 名称，而是理解 HTTP、业务边界、依赖关系和错误处理。** 框架会变化，这些基本功不会轻易过时。


---

## 16. 从课程片段到真正能运行：完整用户 API

前面的代码分别展示了 DTO、Repository、Service 和 Handler。现在把它们串起来，先做一个单文件版本，确保读者可以复制运行，再拆成多文件。这样不会一开始就被目录和 import 绊住。

### 16.1 创建工程

~~~bash
mkdir gin-user-api
cd gin-user-api
go mod init example.com/gin-user-api
go get github.com/gin-gonic/gin
~~~

创建 main.go。此版本使用内存保存数据，重启后数据会丢失；目的是先验证 HTTP、分层和依赖注入的工作方式。

~~~go
package main

import (
    "errors"
    "net/http"
    "strconv"
    "strings"
    "sync"

    "github.com/gin-gonic/gin"
)

var (
    ErrNotFound  = errors.New("user not found")
    ErrDuplicate = errors.New("email already exists")
    ErrInvalid   = errors.New("invalid user")
)

type User struct {
    ID    int64  `json:"id"`
    Name  string `json:"name"`
    Email string `json:"email"`
}

type UserRepository interface {
    Create(user User) (User, error)
    GetByID(id int64) (User, error)
    List() []User
}

type MemoryUserRepository struct {
    mu     sync.RWMutex
    nextID int64
    users  map[int64]User
    emails map[string]int64
}

func NewMemoryUserRepository() *MemoryUserRepository {
    return &MemoryUserRepository{
        nextID: 1,
        users:  make(map[int64]User),
        emails: make(map[string]int64),
    }
}

func (r *MemoryUserRepository) Create(user User) (User, error) {
    r.mu.Lock()
    defer r.mu.Unlock()

    if _, exists := r.emails[user.Email]; exists {
        return User{}, ErrDuplicate
    }
    user.ID = r.nextID
    r.nextID++
    r.users[user.ID] = user
    r.emails[user.Email] = user.ID
    return user, nil
}

func (r *MemoryUserRepository) GetByID(id int64) (User, error) {
    r.mu.RLock()
    defer r.mu.RUnlock()

    user, ok := r.users[id]
    if !ok {
        return User{}, ErrNotFound
    }
    return user, nil
}

func (r *MemoryUserRepository) List() []User {
    r.mu.RLock()
    defer r.mu.RUnlock()

    result := make([]User, 0, len(r.users))
    for _, user := range r.users {
        result = append(result, user)
    }
    return result
}

type UserService struct {
    repo UserRepository
}

func NewUserService(repo UserRepository) *UserService {
    return &UserService{repo: repo}
}

func (s *UserService) Create(name, email string) (User, error) {
    name = strings.TrimSpace(name)
    email = strings.ToLower(strings.TrimSpace(email))
    if len(name) < 2 || !strings.Contains(email, "@") {
        return User{}, ErrInvalid
    }
    return s.repo.Create(User{Name: name, Email: email})
}

func (s *UserService) Get(id int64) (User, error) {
    if id <= 0 {
        return User{}, ErrInvalid
    }
    return s.repo.GetByID(id)
}

func (s *UserService) List() []User {
    return s.repo.List()
}

type UserHandler struct {
    service *UserService
}

func NewUserHandler(service *UserService) *UserHandler {
    return &UserHandler{service: service}
}

type CreateUserRequest struct {
    Name  string `json:"name"`
    Email string `json:"email"`
}

func (h *UserHandler) RegisterRoutes(r *gin.Engine) {
    api := r.Group("/api/v1")
    api.POST("/users", h.Create)
    api.GET("/users", h.List)
    api.GET("/users/:id", h.Get)
}

func (h *UserHandler) Create(c *gin.Context) {
    c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)

    var req CreateUserRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"code": "INVALID_JSON", "message": "invalid request body"})
        return
    }

    user, err := h.service.Create(req.Name, req.Email)
    switch {
    case errors.Is(err, ErrInvalid):
        c.JSON(http.StatusUnprocessableEntity, gin.H{"code": "INVALID_USER", "message": "name or email is invalid"})
    case errors.Is(err, ErrDuplicate):
        c.JSON(http.StatusConflict, gin.H{"code": "EMAIL_EXISTS", "message": "email already exists"})
    case err != nil:
        c.JSON(http.StatusInternalServerError, gin.H{"code": "INTERNAL_ERROR", "message": "internal server error"})
    default:
        c.JSON(http.StatusCreated, gin.H{"data": user})
    }
}

func (h *UserHandler) Get(c *gin.Context) {
    id, err := strconv.ParseInt(c.Param("id"), 10, 64)
    if err != nil || id <= 0 {
        c.JSON(http.StatusBadRequest, gin.H{"code": "INVALID_ID", "message": "id must be positive"})
        return
    }

    user, err := h.service.Get(id)
    switch {
    case errors.Is(err, ErrNotFound):
        c.JSON(http.StatusNotFound, gin.H{"code": "USER_NOT_FOUND", "message": "user not found"})
    case err != nil:
        c.JSON(http.StatusInternalServerError, gin.H{"code": "INTERNAL_ERROR", "message": "internal server error"})
    default:
        c.JSON(http.StatusOK, gin.H{"data": user})
    }
}

func (h *UserHandler) List(c *gin.Context) {
    c.JSON(http.StatusOK, gin.H{"data": h.service.List()})
}

func main() {
    repo := NewMemoryUserRepository()
    service := NewUserService(repo)
    handler := NewUserHandler(service)

    router := gin.New()
    router.Use(gin.Logger(), gin.Recovery())
    handler.RegisterRoutes(router)

    if err := router.Run(":8080"); err != nil {
        panic(err)
    }
}
~~~

### 16.2 运行并验证

~~~bash
go run .
~~~

另开终端：

~~~bash
curl -i http://localhost:8080/api/v1/users
curl -i -X POST http://localhost:8080/api/v1/users -H "Content-Type: application/json" -d '{"name":"Alice","email":"alice@example.com"}'
curl -i http://localhost:8080/api/v1/users/1
curl -i -X POST http://localhost:8080/api/v1/users -H "Content-Type: application/json" -d '{"name":"Alice 2","email":"alice@example.com"}'
curl -i http://localhost:8080/api/v1/users/999
~~~

逐个观察：创建成功应为 201；重复邮箱为 409；非法 ID 为 400；不存在的用户为 404。服务端未知错误只返回通用信息，不能把内部异常直接暴露给客户端。

### 16.3 代码调用链复盘

一次 POST 请求经过以下路径：

1. Gin Router 根据 POST 和路径选择 Create。
2. Handler 限制请求体大小并解析 JSON。
3. Handler 调用 UserService.Create。
4. Service 规范化姓名和邮箱，并执行业务校验。
5. Service 调用 UserRepository 接口。
6. MemoryUserRepository 加锁、检查唯一邮箱并分配 ID。
7. Handler 把结果转换为 JSON 和 201 状态码。

关键是 Service 依赖接口，而不是具体 MemoryUserRepository。替换成 MySQL 实现时，Handler 和 Service 的业务规则不需要知道数据库细节。

### 16.4 把单文件拆成多文件

确认单文件版本运行后，再按下面顺序移动代码，每移动一个类型就运行 go test ./...：

- internal/domain/user.go：只放 User 领域模型。
- internal/repository/user.go：放 UserRepository 接口和 ErrNotFound 等存储错误。
- internal/repository/memory/user.go：放带锁的内存实现。
- internal/service/user.go：放 UserService 和业务错误。
- internal/handler/user.go：放 Gin Handler、请求 DTO 和响应 DTO。
- cmd/server/main.go：创建依赖并启动 HTTP Server。

移动时遵循依赖方向：handler 可以依赖 service；service 依赖 repository 接口；repository 的具体实现不应反向依赖 handler。若出现循环 import，先检查职责边界，而不是通过移动文件名掩盖问题。

### 16.5 这一版还缺什么

这是教学版，不应直接当成生产服务。继续升级时按顺序完成：

1. 把 Service 方法改为接收 context.Context，并从 Handler 传入 c.Request.Context()。
2. 为 Repository 接口增加上下文参数。
3. 为内存实现补充并发测试，执行 go test -race ./...。
4. 把 List 改成分页查询，限制 page_size 最大值，并使用稳定排序。
5. 使用 MySQL 实现 Repository，增加唯一索引和参数化 SQL。
6. 增加请求 DTO 与响应 DTO，避免直接返回数据库对象。
7. 配置 http.Server 的超时和优雅关闭，不再直接使用 router.Run。
8. 为 Handler 使用 httptest，为 Service 使用 fake Repository。
9. 增加认证与资源归属检查，再讨论 JWT。
10. 为 API 维护 OpenAPI 契约，并在 CI 中执行测试。

### 16.6 本课独立编码任务

不看上面的完整实现，从空目录重写用户 API。要求：
- 支持创建、列表和按 ID 查询。
- 邮箱唯一，姓名长度至少 2。
- ID 必须为正整数。
- 错误响应统一包含 code 和 message。
- Handler 不直接访问 map。
- Service 不引用 gin 包。
- Repository 使用接口，先实现内存版本。
- 对重复邮箱、非法输入、未知 ID 和并发创建写测试。

验收时请展示 curl 命令、测试结果、目录结构和一张调用链图。只有能解释每一层为何存在，并能在不看答案时重写核心流程，才算真正掌握。


---

## 17. 从教学单文件迁移到真正的多层工程

前面的单文件版本用于理解请求链路；真实项目需要把变化原因不同的代码分开。推荐先按职责拆分，而不是一开始就复制大型企业模板。

```text
user-api/
├── go.mod
├── cmd/server/main.go
├── internal/
│   ├── domain/user.go
│   ├── repository/user.go
│   ├── repository/mysql/user.go
│   ├── service/user.go
│   ├── handler/user.go
│   └── config/config.go
├── migrations/
│   └── 001_create_users.sql
├── Dockerfile
├── compose.yaml
└── README.md
```

依赖方向应当是：

```text
HTTP Handler → UserService → UserRepository（接口）
                                  ▲
                                  │ 实现
                             MySQLRepository
```

领域层不应该 import Gin、MySQL 驱动或 HTTP 状态码。Service 不应该知道请求 JSON 的字段名；Handler 不应该拼 SQL 或直接操作 map。

### 17.1 让 Context 从 HTTP 边界贯穿到数据库

接口定义：

```go
type UserRepository interface {
    Create(ctx context.Context, user User) (User, error)
    FindByID(ctx context.Context, id int64) (User, error)
    List(ctx context.Context, limit, offset int) ([]User, error)
}
```

Service 同样接收 Context：

```go
func (s *UserService) Create(ctx context.Context, input CreateUserInput) (User, error) {
    normalized := normalizeUser(input)
    if err := validateUser(normalized); err != nil {
        return User{}, err
    }
    return s.users.Create(ctx, normalized)
}
```

Handler 传入 `r.Context()`。Repository 将它传给 `QueryContext`、`ExecContext` 或 `BeginTx`。这样客户端断开或请求 deadline 到达时，数据库调用才有机会停止等待。

### 17.2 MySQL Repository 的基本实现

```go
func (r *MySQLUserRepository) Create(ctx context.Context, user User) (User, error) {
    result, err := r.db.ExecContext(ctx,
        `INSERT INTO users (name, email) VALUES (?, ?)`,
        user.Name, user.Email,
    )
    if err != nil {
        return User{}, fmt.Errorf("insert user: %w", err)
    }

    id, err := result.LastInsertId()
    if err != nil {
        return User{}, fmt.Errorf("read inserted user id: %w", err)
    }
    user.ID = id
    return user, nil
}
```

问号占位符由 MySQL 驱动绑定参数，不能把用户输入拼接进 SQL。动态排序字段不能作为普通参数绑定，应通过白名单把客户端可选值映射为固定 SQL 列名。

### 17.3 sql.DB 是连接池句柄，不是一条连接

`sql.DB` 是并发安全的连接池管理对象。启动时创建一次并复用；不要每个请求调用 `sql.Open`。配置最大打开连接数、最大空闲连接数、连接最大生命周期和空闲时间，并结合数据库服务端连接上限与实例副本数计算。

启动后调用 `PingContext` 验证连接。关闭时调用 `db.Close()` 释放池中资源。连接池参数没有适用于所有系统的固定答案，应通过数据库容量、请求并发和连接等待指标调整。

### 17.4 优雅关闭：不要只调用 router.Run

```go
server := &http.Server{
    Addr:              cfg.HTTPAddr,
    Handler:           router,
    ReadHeaderTimeout: 5 * time.Second,
    ReadTimeout:       15 * time.Second,
    WriteTimeout:      30 * time.Second,
    IdleTimeout:       60 * time.Second,
}

serveErr := make(chan error, 1)
go func() {
    serveErr <- server.ListenAndServe()
}()

select {
case err := <-serveErr:
    if err != nil && !errors.Is(err, http.ErrServerClosed) {
        return fmt.Errorf("serve HTTP: %w", err)
    }
case <-ctx.Done():
    shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()
    if err := server.Shutdown(shutdownCtx); err != nil {
        _ = server.Close()
        return fmt.Errorf("shutdown HTTP: %w", err)
    }
}
```

这里的 `ctx` 应来自 `signal.NotifyContext`。真实项目还要在 HTTP 停止接收请求后停止后台 worker，最后关闭数据库连接。若 Shutdown 超时，必须定义剩余任务的处理策略，而不是无限等待。

## 18. 测试分层：每层验证不同的风险

| 测试类型 | 依赖 | 应验证什么 |
|---|---|---|
| Domain 单元测试 | 无外部依赖 | 不变量、状态转换、错误语义 |
| Service 单元测试 | Fake Repository | 用例编排、冲突处理、错误传播 |
| Handler 测试 | Fake Service + httptest | 状态码、请求解析、响应契约 |
| Repository 集成测试 | 真实 MySQL | SQL、唯一约束、事务、分页 |
| 进程集成测试 | 临时端口 + MySQL | 启动、健康检查、SIGTERM、资源释放 |

不要用 mock 代替所有数据库测试。唯一索引冲突、事务隔离和驱动行为必须通过真实 MySQL 验证。集成测试使用专用数据库，测试前迁移、测试后清理；绝不能指向生产数据库。

## 19. 本课最终工程验收

从空目录完成一个用户 API，至少满足：

- 创建、查询、列表分页三个接口。
- Email 唯一性由数据库唯一索引兜底。
- Handler、Service、Repository 分层，Service 不依赖 Gin。
- 所有数据库操作支持 Context。
- SQL 参数化，列表排序字段走白名单。
- Repository 有 MySQL 集成测试；Service 和 Handler 有独立测试。
- HTTP Server 设置超时并响应 SIGTERM。
- 关闭顺序为停止 HTTP 接入、等待请求和 worker、关闭数据库。
- README 能让另一位开发者从零启动 MySQL、执行迁移、运行测试和启动服务。

完成后再增加认证、Redis 和消息队列。不要在基础 API 尚未稳定时一次性引入所有中间件。


## 15. 完整多文件工程：Gin + MySQL 用户 API

前面的章节逐步解释了 HTTP、Gin 和分层职责。现在运行完整项目：[examples/13-user-api](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/13-user-api)。它是独立 Go Module，包含进程入口、配置、领域实体、Gin Handler、Service、Repository、MySQL 迁移和测试。

### 15.1 从空环境启动

需要 Go 1.24+ 和 Docker Compose：

```bash
cd examples/13-user-api
docker compose up -d mysql
export MYSQL_DSN='user_api:local-user-password@tcp(127.0.0.1:3307)/user_api?parseTime=true&charset=utf8mb4'
go mod tidy
go run ./cmd/server
```

服务启动时会检查数据库连通性、设置连接池并应用初始化表结构。生产部署应将迁移作为单独发布步骤，并使用有版本记录的迁移工具，避免多个副本同时竞争执行迁移。

### 15.2 API 验收路径

```bash
curl -i http://localhost:8080/health/live
curl -i http://localhost:8080/health/ready
curl -i -X POST http://localhost:8080/api/v1/users \
  -H 'Content-Type: application/json' \
  -d '{"name":"Alice","email":"alice@example.com"}'
curl -i 'http://localhost:8080/api/v1/users?page=1&page_size=10'
curl -i http://localhost:8080/api/v1/users/1
curl -i -X PUT http://localhost:8080/api/v1/users/1 \
  -H 'Content-Type: application/json' \
  -d '{"name":"Alice Updated","email":"alice@example.com"}'
curl -i -X DELETE http://localhost:8080/api/v1/users/1
```

### 15.3 请求链路与依赖方向

- Handler 只依赖 Service，并把 HTTP 输入输出转换成普通 Go 值。
- Service 定义它需要的 Repository 接口，并负责字段规范化、业务校验和分页边界。
- MySQL Repository 实现接口，使用 `ExecContext`、`QueryContext`、`QueryRowContext` 和 SQL 参数占位符。
- `domain.User` 不需要知道 Gin 或 MySQL 驱动。
- 入口 `main` 负责组装数据库连接、Repository、Service、Handler，并管理 HTTP Server 生命周期。

### 15.4 测试分层

```bash
# 无需数据库：Service 与 Handler 测试
go test ./...
go test -race ./...
go vet ./...

# 真实 MySQL 集成测试
docker compose up -d mysql
MYSQL_TEST_DSN='user_api:local-user-password@tcp(127.0.0.1:3307)/user_api?parseTime=true&charset=utf8mb4' \
  go test ./internal/repository/mysql -run Integration -count=1
```

没有设置 `MYSQL_TEST_DSN` 时，数据库集成测试会明确 Skip，而不是假装完成数据库验证。CI 会启动 MySQL 8.4 并执行真实集成测试。

### 15.5 独立扩展与验收

1. 为列表增加 email 过滤和稳定排序；动态排序字段必须来自白名单，不能拼接任意用户输入。
2. 增加分页参数越界测试，并为空列表定义一致响应。
3. 增加更新时邮箱冲突的集成测试，验证数据库唯一约束是并发下的最终保护。
4. 把初始化 SQL 改成带版本记录的迁移流程，并设计升级与回滚策略。
5. 为 Repository 注入数据库故障，验证错误链正确且 Handler 不泄漏 SQL 细节。
6. 增加请求体大小限制、request ID 和结构化日志。
7. 增加用户身份与资源归属检查；不能把“知道用户 ID”当成授权。

**验收门槛：** 能从空环境启动 MySQL 和 API；能通过 curl 完成创建、列表、详情、更新、删除；能解释一次请求的完整调用链；能独立增加一个字段并同步修改领域对象、迁移、Repository、Service、Handler 和测试；能区分单元测试与真实数据库集成测试。

---
## 20. 从零实现具备认证能力的用户 API：迁移、密码与 JWT

本节按实现顺序学习，不要只阅读最终代码。完整参考工程位于 [examples/13-user-api](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/13-user-api)。

### 20.1 账号数据模型与密码存储

用户表新增 password_hash 字段。数据库只保存 bcrypt 哈希，不保存明文密码。哈希不是加密，没有解密过程；bcrypt 会自动生成并保存 salt，应用不需要自己拼接 salt。密码应设置合理长度边界，避免过短密码和超出 bcrypt 输入上限的密码。

注册流程：规范化姓名和邮箱、校验字段、生成 bcrypt 哈希、插入数据库、返回不含 password_hash 的 User DTO。不能把密码哈希字段直接序列化给客户端。

### 20.2 版本化数据库迁移

迁移目录按版本组织：

~~~text
migrations/
  001_create_users.up.sql
  001_create_users.down.sql
  002_add_password_hash.up.sql
  002_add_password_hash.down.sql
~~~

迁移器创建 schema_migrations 表，按版本排序，跳过已经登记的版本，执行 up SQL 后登记版本。重复启动不能重复应用已登记的迁移。

**MySQL DDL 的事务边界必须理解清楚。** CREATE TABLE、ALTER TABLE、DROP TABLE 等 DDL 通常会隐式提交。不能把 DDL 放进 sql.Tx 后就声称整个迁移可以事务回滚。如果 DDL 成功而版本登记失败，schema 可能已经改变，必须先检查真实结构再处理。down migration 可能删除数据，只能在隔离测试库演练；生产环境应优先设计备份和向前修复策略。

练习：迁移执行两次，版本记录数量不变；rollback 一次，password_hash 列消失；再次 migrate，列重新出现。

### 20.3 并发唯一约束

先查询邮箱是否存在，再插入，不能保证唯一。两个并发请求可能同时查询到“不存在”。最终约束必须由数据库 UNIQUE KEY 保证，应用层把唯一键冲突转换成稳定的业务错误。

练习：对同一邮箱并发发起 8 次注册，验收必须恰好一次成功，其余请求收到重复邮箱错误。

### 20.4 登录与账号枚举防护

登录查询账号并验证 bcrypt 哈希。邮箱不存在和密码错误必须返回相同的 HTTP 401 与相同的错误消息，避免攻击者通过响应差异枚举有效邮箱。日志不能记录密码、密码哈希、Authorization 请求头或请求体。

### 20.5 JWT 的组成与验证

JWT 常见形式为 header.payload.signature。本项目使用 HS256。验证时不能只解码 payload，必须验证签名、算法、issuer、audience、iat 和 exp。密钥从环境变量读取，至少 32 字节，不得硬编码到源码、Dockerfile 或提交到 Git。Access Token 采用短有效期；生产系统还需要 refresh token、密钥轮换和撤销策略。

### 20.6 认证与资源授权

认证回答“你是谁”，授权回答“你能操作什么”。JWT 验证成功不代表用户可以访问任意用户 ID。本项目要求 token subject 与路径用户 ID 一致。无 token、伪造 token、过期 token 返回 401；访问他人资源返回 404，减少资源枚举信息。

练习：创建 Alice 和 Bob 两个账号。Alice 的 token 访问 Alice 资料应成功，访问 Bob 资料必须失败。不能只测试缺少 token，还要测试合法 token 访问不属于自己的资源。

### 20.7 Request ID、日志和请求体上限

每个请求都应有 Request ID。服务端可以接收长度受限的上游 ID，也可以生成随机 ID，并在响应头返回。结构化访问日志记录 method、path、status、duration 和 request_id。请求体大小限制必须在 JSON 解析前设置，超限返回 413；不要把注册和登录请求体写入日志。

### 20.8 独立验收清单

- [ ] 空数据库首次迁移成功，重复迁移不会重复执行。
- [ ] 隔离测试库可以验证 down migration；理解 MySQL DDL 的事务边界。
- [ ] 数据库保存 bcrypt 哈希，不保存明文密码。
- [ ] 重复邮箱并发注册只允许一个成功。
- [ ] 不存在账号和错误密码返回相同认证错误。
- [ ] JWT 签名、issuer、audience、过期时间均经过验证。
- [ ] 无 token、伪造 token、过期 token 均返回 401。
- [ ] 合法 token 不能访问其他用户资源。
- [ ] 请求体超过 1 MiB 返回 413。
- [ ] 日志包含 Request ID，但不包含密码、token 和请求体。
- [ ] 缺少配置、端口越界、非正 timeout 和弱 JWT secret 会在启动时失败。

完成这些练习后，再继续研究 refresh token、RBAC、审计日志、限流和多因素认证。不要把本教学项目描述为已经具备完整生产级身份安全能力。
