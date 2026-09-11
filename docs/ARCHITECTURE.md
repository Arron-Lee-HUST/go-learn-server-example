# 架构说明

本文解释 `go-mvc-server` 的分层方式、依赖约束、请求处理时序，以及若干关键设计决策的取舍理由。
编码层面的规范见 `CODING_STANDARDS.md`。

---

## 1. 设计目标

1. **可测试**：每一层都能脱离 HTTP、脱离数据库单独测试；HTTP 层测试不绑定真实端口。
2. **可替换**：把内存仓储换成 MySQL、把 `ServeMux` 换成 Gin，改动都应局限在一两个文件里。
3. **可读**：一个 handler 从上到下就是「解码 → 校验 → 调用 → 渲染」四段，不需要跳转就能读懂。
4. **快速失败**：配置非法、模板解析失败、依赖缺失，全部在启动期暴露，而不是在第一个请求上崩溃。
5. **零外部依赖**：只用标准库，`go build` 不需要联网。

---

## 2. 分层职责

| 层 | 包 | 职责 | 明确不做的事 |
| --- | --- | --- | --- |
| 入口 | `cmd/server` | flag 解析、信号监听、退出码 | 不写业务逻辑、不直接构造依赖 |
| 组装根 | `internal/app` | 按序装配全部依赖、HTTP 服务生命周期、优雅关闭、种子数据 | 不处理单个请求 |
| 路由 | `internal/router` | 注册路由、编排中间件链、404 兜底 | 不含业务逻辑 |
| **C** 控制器 | `internal/controller` | 协议转换：解析请求 → 校验入参 → 调用 service → 选择 view 渲染 | 不写业务规则、不访问 repository、不手拼 JSON/HTML |
| 业务 | `internal/service` | 用例编排：唯一性、状态流转、分页收敛、审计日志 | 不感知 HTTP、不知道状态码 |
| 数据 | `internal/repository` | 数据访问抽象与实现 | 不含业务判断 |
| **M** 模型 | `internal/model` | 领域实体、值对象、状态机、不变量、领域错误 | 不导入 `net/http`、不感知 JSON 字段名 |
| **V** 视图 | `internal/view` | 统一 JSON 响应包体、`html/template` 渲染、错误兜底 | 不做业务判断、不访问数据 |
| 契约 | `internal/dto` | HTTP 边界的数据结构与视图模型、请求校验 | 不依赖 service / controller |
| 横切 | `internal/middleware` | 请求 ID、访问日志、panic 恢复、CORS、安全头 | 不依赖任何业务包 |
| 通用 | `pkg/*` | 可跨项目复用的能力：`httpx` `valid` `logx` `uuid` `buildinfo` | 不含业务语义 |

MVC 的映射关系：**M** = `model` + `repository`（领域与持久化），**V** = `view`（JSON 包体与 HTML 模板），**C** = `controller`。`service` 是 MVC 之外的应用服务层，用来避免业务规则渗进 Controller；`dto` 是边界契约层，用来避免领域模型被对外协议绑架。

---

## 3. 依赖方向

```text
cmd/server ──► internal/app ──► internal/router ──► internal/controller
                                                          │
                              ┌───────────────────────────┼──────────────────┐
                              ▼                           ▼                  ▼
                       internal/service            internal/view       internal/dto
                              │                           │                  │
                              ▼                           └────────┬─────────┘
                     internal/repository                           │
                              │                                    │
                              └────────────► internal/model ◄──────┘
                                                  │
                                                  ▼
                                          pkg/* (httpx valid logx uuid)
```

强制约束：

- **只能自上而下导入**，任何反向依赖都视为架构缺陷。
- `middleware` 只依赖 `pkg/*` 与标准库。它需要写业务响应体时（例如 panic 恢复后的 500），通过 `ErrorHandler` 回调由上层注入实现：

  ```go
  // internal/middleware/middleware.go
  type ErrorHandler func(w http.ResponseWriter, r *http.Request, err *httpx.Error)

  // internal/view/view.go —— 签名完全一致，可直接注入
  func (v *View) Failure(w http.ResponseWriter, r *http.Request, err *httpx.Error)

  // internal/router/router.go
  middleware.Recovery(log, deps.View.Failure)
  ```

  这样 `middleware` 无需知道 `view` 的存在，也就不会出现 `middleware → view → middleware` 的环。
- `model` 是唯一的公共下游，因此排序字段白名单（`SortableUserFields`）这类「三层都要用」的常量定义在 `model` 而不是 `dto`。
- 跨层装配**只发生在** `internal/app`：构造函数显式注入，没有全局变量，没有包级 `init`。

---

## 4. 一次请求的时序

### 4.1 JSON API：`POST /api/v1/users`

```text
Client
  │
  ▼
middleware.Chain（由外到内）
  │  RequestID      复用或生成 X-Request-ID，写入 ctx 与响应头
  │  Recovery       包裹 recorder，捕获 panic → view.Failure(500)
  │  Logging        记录 method/path/status/bytes/latency/request_id
  │  CORS           回显来源、直接应答预检请求
  │  SecurityHeaders 补齐安全响应头
  ▼
withNotFoundFallback ── pattern 为空且非 405 ──► PageController.NotFound（按路径返回 JSON 或 HTML）
  │
  ▼
http.ServeMux  匹配 "POST /api/v1/users"
  │
  ▼
UserController.handleCreate
  │  1. httpx.DecodeJSON   限流 + 严格解析（拒绝未知字段、拒绝多文档）
  │  2. dto.Normalize      去空白、统一大小写
  │  3. dto.Validate       累积式字段校验，一次返回全部问题
  │  4. service.Create     领域校验 → 唯一性预检 → 落库 → 审计日志
  │  5. view.Created       写 201 + 统一包体；controller 另设 Location 头
  ▼
Client ◄── 201 { code:0, message:"created", data:{...}, request_id, timestamp }
```

失败路径统一收敛到 `UserController.fail`：先用 `toHTTPError` 把领域错误翻译成 `httpx.Error`，按 4xx=WARN / 5xx=ERROR 记日志，再交给 `view.Failure` 渲染。**Controller 不返回 error**——它总是负责写出一个完整响应，这让调用链上不存在「谁来写响应」的歧义。

### 4.2 HTML 页面：`POST /users`（表单）

与 JSON 路径的唯一区别是第 5 步：校验或业务失败时走 `failPage`，渲染 `templates/error.html`；成功时按 **POST-Redirect-GET** 返回 303 跳转到 `/users?created=1`，列表页据此展示一次性提示条，用户刷新页面不会重复提交。

---

## 5. 错误处理

错误分三层，每层只关心自己的语义：

```text
① 领域层    model.ErrUserNotFound / ErrUserEmailExists / ErrInvalid / ErrIllegalTransition
            └─ 用 fmt.Errorf("%w") 包装，errors.Is 可穿透；不含任何 HTTP 概念

② 传输层    httpx.Error{ Status, Code, Message, Err }
            └─ Message 面向客户端，绝不包含内部细节
            └─ Err 保存内部原因，只进服务端日志

③ 表现层    dto.Envelope{ code, message, errors, request_id, timestamp }
            └─ 字段级校验失败时填充 errors 数组，data 省略
```

翻译发生在**唯一一处**：`internal/controller/controller.go` 的 `toHTTPError`。判定顺序刻意从具体到宽泛——`ErrUserEmailExists` 包装了 `ErrConflict`，必须先判前者。新增领域错误时只需在这里补一个 `case`，`model` 与 `service` 都不用改。

未被识别的错误一律按 500 处理，内部原因只记日志。这条兜底规则保证了「任何异常都不会把实现细节泄露给客户端」。

---

## 6. 关键设计决策

### 6.1 为什么分页策略只放在 service

分页的默认值与上限是**业务策略**，不是协议细节。它曾经同时存在于 `UserController` 与 `userService` 两处，但 controller 的那份从未被读取——真正的收敛发生在 `model.NormalizePaging`，由 service 调用。冗余配置会让读者误以为改 controller 就能改行为，因此已删除 controller 侧的 `WithUserPaging`，只保留 `service.WithPaging`，由 `app.New` 从配置注入一次。

**原则：同一个策略只能有一个所有者。**

### 6.2 为什么 404 兜底要「预判」而不是「改写」

`net/http` 的默认 404 是纯文本，与我们的 JSON / HTML 表示都不一致。难点在于：一旦 `ServeMux` 写出了默认响应，状态码就无法再改。

解法是用 `mux.Handler(r)` 在写出任何字节之前预判是否命中路由。但 `pattern == ""` 有**两种**含义：路径完全未注册（404），以及路径已注册但方法不匹配（405）。二者无法只靠 `pattern` 区分，因此 `withNotFoundFallback` 会先用一个「丢弃式 ResponseWriter」问一次 `ServeMux` 的真实意图：若它打算写 405，就把请求交回 `ServeMux`，从而保留 `Allow` 头与正确的状态码。

### 6.3 为什么 `View.HTML` 先渲染到缓冲区

模板执行可能在写到一半时失败。直接对着 `ResponseWriter` 渲染会产生「已发送 200 + 半截 HTML」的破损响应，浏览器只能显示一个残缺页面。先渲染进 `bytes.Buffer`，成功后再一次性写出，失败则退化为纯文本 500 —— 状态码诚实，响应体完整。

### 6.4 为什么 DTO 与领域模型分离

- 领域模型可以自由演进（改字段名、加内部状态）而不破坏对外契约；
- 出参按需裁剪，避免内部字段意外泄露；
- 请求校验集中在 DTO 的 `Validate()`，Controller 因此保持轻薄；
- `dto.FieldError` 直接复用 `valid.FieldError` 的类型别名，避免定义两个语义完全相同的结构。

`UpdateUserRequest` 用**指针字段**区分「未提供」与「显式置空」，这是 PATCH 语义的关键：`{"name":null}` 与 `{}` 的行为必须不同。

### 6.5 为什么仓储返回副本

`MemoryUserRepository` 的每个读方法都返回 `user.Clone()`，写方法也在入口处克隆。这样调用方拿到的是值拷贝，修改它不会污染存储内部状态，也就避免了「service 改了实体但没调 Update 却生效了」这类隐蔽 bug。`User` 全部由值类型组成，浅拷贝即深拷贝，成本极低。

### 6.6 为什么用函数式选项

`NewUserService(repo, opts...)`、`view.New(log, opts...)`、`NewUserController(users, v, log, opts...)` 都采用这个模式：必填依赖用位置参数（缺失即返回错误），可选配置用选项（新增选项不破坏既有调用方）。所有选项都对 nil 与非正值保持防御性——注入 nil 不会清空已有配置。

### 6.7 为什么存活探针不检查依赖

`/healthz` 失败会导致容器被**重启**。如果把数据库、缓存纳入判断，依赖抖动就会引发整个集群的重启风暴。因此存活探针只回答「进程还能处理请求吗」，依赖健康度交给 `/readyz` —— 它失败只会把实例从流量池摘除，不会重启。

---

## 7. 并发模型

- `View` 构造完成后即为只读（模板已解析、`slog.Logger` 与时间源并发安全），可被任意数量请求共享。
- `MemoryUserRepository` 用一把 `sync.RWMutex` 保护三份互相依赖的状态：`byID`（主存储）、`byEmail`（唯一性索引）、`order`（插入顺序）。**邮箱唯一性校验在持有写锁的临界区内完成**，因此并发创建不会产生重复账号。
- `List` 在读锁内完成过滤与克隆，释放锁后再排序与分页，尽量缩短临界区。
- `middleware.responseRecorder` 通过 `Unwrap()` 暴露底层 writer，使 `http.ResponseController` 仍能访问 `Flush` / `Hijack` / `SetReadDeadline`。

---

## 8. 如何扩展

### 8.1 新增一个资源（例如 Order）

1. `internal/model/order.go`：实体、不变量、领域错误（包装 `ErrNotFound` / `ErrConflict` / `ErrInvalid`）。
2. `internal/repository/order.go`：`OrderRepository` 接口 + `memory_order.go` 实现，并写测试。
3. `internal/service/order_service.go`：用例编排，函数式选项注入日志/时钟/ID 生成器。
4. `internal/dto/order.go`：请求体、查询参数、出参，各带 `Normalize()` 与 `Validate()`。
5. `internal/controller/order_controller.go`：实现 `Registrar`，复用 `toHTTPError` 与 `fail` 的四段式结构。
6. `internal/app/app.go`：装配 repo → service，并把控制器加入 `router.Deps`。
7. `internal/router/router.go`：在 registrar 列表中追加一行。

### 8.2 新增一个数据源驱动

只需实现 `repository.UserRepository`，然后在 `app.newRepository` 的 `switch` 里补一个 `case`，并在 `config` 的 `DB_DRIVER` 白名单中加入新值。**其余各层零改动。**

### 8.3 新增一个中间件

在 `internal/middleware` 增加一个返回 `Middleware`（即 `func(http.Handler) http.Handler`）的构造函数，然后在 `router.New` 的 `middleware.Chain` 调用中插入到合适位置。推荐顺序：

```text
RequestID → Recovery → Logging → CORS → SecurityHeaders → 路由
```

`Recovery` 位于 `Logging` 之外，因此它写出的 500 仍会被访问日志如实记录。

---

## 9. 装配顺序

`app.New` 严格按依赖拓扑排序，任何一步失败立即返回错误：

```text
config.Validate          非法配置直接失败
   ▼
view.New                 解析内嵌模板（编译期已嵌入，无需外部文件）
   ▼
newRepository            按 DB_DRIVER 选择实现
   ▼
service.NewUserService   注入 logger / paging
   ▼
seedDemoData             可选，幂等（邮箱冲突静默跳过）
   ▼
router.New               注册控制器 → 404 兜底 → 中间件链
   ▼
warnRiskySettings        生产环境下对高风险配置发出告警
```
