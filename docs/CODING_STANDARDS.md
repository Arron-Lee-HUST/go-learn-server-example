# Go 编写规范与约束

本文是 `go-mvc-server` 的编码约定。所有规则都能在仓库现有代码里找到对应实现——**规范不是纸面文档，而是可以从代码里反推出来的事实**。
新增代码必须遵循；如需破例，请在代码注释中写明理由。

---

## 1. 工具链与质量门禁

| 工具 | 命令 | 要求 |
| --- | --- | --- |
| 格式化 | `gofmt -l -w .` | 提交前 `gofmt -l .` 必须无输出 |
| 官方静态检查 | `go vet ./...` | 必须零告警 |
| 单元测试 | `go test ./... -count=1` | 必须全绿 |
| 竞态检测 | `go test ./... -race` | 涉及并发的包必须通过 |
| 覆盖率 | `go test ./... -cover` | 阈值 60%，实际各包 86%–100%，整体 95.4% |
| Lint | `golangci-lint run ./...` | 配置见 `.golangci.yml`（v2） |

一键执行：`./scripts/check.ps1 -Fix`（PowerShell）或 `make check`（类 Unix）。

编辑器约定见 `.editorconfig`：UTF-8、LF、末尾换行、去除行尾空白、Go 用 Tab 缩进。

`scripts/*.ps1` 必须同时兼容 Windows PowerShell 5.1 与 PowerShell 7+，因此有两条硬性约定：

- **保存为带 BOM 的 UTF-8**（`.editorconfig` 里的 `[*.ps1] charset = utf-8-bom`）。5.1 会把无 BOM 的脚本按系统 ANSI 代码页（中文机器是 GBK）解码，中文注释乱码，还会吞掉字符串的收尾引号，导致整个脚本在解析阶段就失败。
- **调用外部命令用 `-flag value` 的空格写法，不要用 `-flag=value`**。5.1 会在 `=` 之后的第一个 `.` 处截断参数：`-coverprofile=coverage.out` 被拆成 `-coverprofile=coverage` 与 `.out`，覆盖率被写进没有扩展名的 `coverage` 文件，而 `go test` 依旧返回 0——门禁会在“全绿”的假象下把覆盖率误判为 0。空格写法在 5.1 与 7+ 下行为一致，也不像 `--%` 停止解析符那样会吃掉后面的管道。

启用 `golangci-lint` 的检查器覆盖：`errcheck` `govet(enable-all)` `staticcheck` `unused` `revive` `gocritic` `gosec` `errorlint` `nilerr` `prealloc` `misspell` `unconvert` `unparam` `bodyclose` `copyloopvar` `usestdlibvars` 等。其中 `govet` 显式关闭了 `fieldalignment`（结构体字段按可读性排序，不为省几个字节牺牲清晰度）。

---

## 2. 项目布局

- `cmd/<binary>/main.go`：进程入口，`package main` 里只放 flag 解析、信号处理与退出码。
- `internal/`：本服务私有实现，编译器强制阻止外部导入。按**分层**而非按功能切分子包。
- `pkg/`：可跨项目复用的通用能力，**不得包含业务语义**。判断标准：把这段代码复制到另一个项目里是否依然成立。
- `configs/`、`scripts/`、`docs/`：配置样例、脚本、文档。
- 一个包只做一件事；包名是**小写单数名词**，不用下划线、不用复数（`httpx` `logx` `valid` `uuid`）。

`main` 包必须保持可测试：`cmd/server/main.go` 把真正的逻辑放在 `run(ctx, args, stdout, stderr) error` 里，所有输入输出通过参数注入，`main()` 只剩下 5 行。

---

## 3. 命名

| 对象 | 约定 | 示例 |
| --- | --- | --- |
| 包名 | 小写、简短、无下划线 | `httpx` `dto` `view` |
| 导出标识符 | MixedCaps，不用下划线 | `NewUserService` `UserListFilter` |
| 接口 | 单方法接口用 `-er` 结尾；行为接口用名词 | `Registrar` `UserService` |
| 构造函数 | `New<T>`；有可选配置时返回 `(T, error)` | `NewUserController(...) (*UserController, error)` |
| 错误变量 | `Err` 前缀 | `ErrUserNotFound` `ErrMissingRepository` |
| 错误类型 | `Error` 后缀 | `httpx.Error` `valid.FieldError` |
| 测试 | `Test<对象><行为>` | `TestUserServiceCreateRejectsDuplicateEmail` |
| 常量 | 按语义分组声明，不用 `ALL_CAPS` | `DefaultSortField` `maxRequestIDLen` |

其它：

- **不使用单字母变量**，除了 `for` 循环下标 `i` / `j`、接收者、以及 `w` / `r` 这两个 HTTP 惯例名。
- 接收者名短而一致，同一个类型的所有方法用同一个接收者名（`func (c *UserController)`、`func (v *View)`、`func (s *userService)`）。
- 避免 `Stutter`：包 `view` 里的类型叫 `View` 是可以的（`view.View` 读起来自然），但不要写 `view.ViewRenderer`。
- getter 不加 `Get` 前缀：`Prefix()` 而不是 `GetPrefix()`。

---

## 4. 注释与文档

- **每个导出的包、类型、函数、常量都必须有文档注释**，以标识符名开头，用中文完整句子，句末加句号。
- 包注释写在其中一个文件顶部（通常是与包同名的文件），说明**职责边界**与**依赖约束**，而不只是「这个包做什么」。例如 `internal/service` 的包注释明确写出了 Controller / Service / Repository 三者的分工。
- 注释解释**为什么**，代码说明**做什么**。凡是「看起来多此一举」的实现，必须写清理由，例如：

  ```go
  // 预检只为给出精确错误；最终一致性仍由仓储在写锁内保证。
  exists, err := s.repo.ExistsByEmail(ctx, user.Email)
  ```

  ```go
  // 存活探针刻意保持「无依赖」——存活探针失败会导致容器被重启，
  // 若把外部依赖纳入判断，依赖抖动就会引发无意义的重启风暴。
  ```

- 行内注释只在必要时使用，且与被注释代码之间空一格。
- `TODO` 必须带上负责人或上下文，不写孤零零的 `TODO`。

---

## 5. 错误处理

### 5.1 定义

- 哨兵错误用 `errors.New` / `fmt.Errorf` 定义在**它所属语义的最低层**：领域错误在 `model`，传输错误在 `httpx`，校验错误在 `valid`。
- 具体错误包装通用错误，使 `errors.Is` 在两个粒度上都成立：

  ```go
  var (
      ErrNotFound        = errors.New("model: not found")
      ErrUserNotFound    = fmt.Errorf("user: %w", ErrNotFound)
  )
  ```

- 错误消息**小写开头、不带标点**，并带上包名前缀：`"service: create user: ..."`。
- 需要携带结构化信息时定义错误类型并实现 `Unwrap()`，例如 `httpx.Error` 把「对外消息」与「内部原因」分成 `Message` 与 `Err` 两个字段。

### 5.2 传播

- **只用 `%w` 包装，不用 `%v`**（`errorlint` 会拦），保证错误链可被 `errors.Is` / `errors.As` 穿透。
- 每跨一层补一次上下文：`fmt.Errorf("service: load user for update: %w", err)`。
- **判定用 `errors.Is` / `errors.As`，绝不用字符串比较**。
- 不要用 `err.Error()` 做控制流。
- 不吞错误：`_ = err` 与空 `catch` 一律禁止。确实要忽略时必须写成 `_, _ = w.Write(b)` 并能在评审中说明为何可忽略。

### 5.3 返回

- 出错时返回**零值**，不返回半成品：`return model.Page[model.User]{}, err`。
- `(nil, nil)` 是禁止的组合。资源不存在必须返回包装 `ErrNotFound` 的错误，这条要求写在了 `repository.UserRepository` 的接口注释里。
- 校验类错误**累积后一次返回**，不要遇到第一个就返回（见 `pkg/valid`），这样前端能一次性提示全部问题。
- 构造函数遇到必填依赖缺失时返回错误（`ErrMissingRepository`）而不是 panic；只有「装配期程序员错误」才允许 panic，例如 `NewHealthController(nil, ...)` 会在启动瞬间 panic 以暴露问题。

### 5.4 `errcheck` 例外

只有以下调用允许忽略返回值，且必须显式写 `_, _ =`：

- `(http.ResponseWriter).Write` —— 客户端断连时无计可施；
- `(io.Closer).Close` —— 已通过 `defer` 且无后续逻辑依赖；
- `fmt.Fprintf` / `fmt.Fprintln` —— 写向 `bytes.Buffer` 或 stdout 的展示逻辑。

---

## 6. 并发

- **共享状态必须有明确的所有者**：`MemoryUserRepository` 的三份状态（`byID` / `byEmail` / `order`）由同一把 `sync.RWMutex` 保护，绝不允许只更新其中一份。
- 读多写少用 `RWMutex`；临界区尽量短——`List` 在读锁内完成过滤与克隆，释放锁后再排序分页。
- **不变式检查必须与写操作在同一个临界区内**：邮箱唯一性预检如果放在锁外，并发创建就会产生重复账号。
- 构造完成后只读的对象（`View`）可以无锁共享，并在注释中写明这一契约。
- `context.Context` 是**第一个参数**，命名 `ctx`，不存进结构体、不传 `nil`（无 ctx 时用 `context.Background()`）。
- 所有可能阻塞的入口（仓储方法、就绪检查）在开头检查 `ctx.Err()`，正确传播取消与超时。
- 派生超时用 `context.WithTimeout` 并 `defer cancel()`。
- 已取消的 ctx 不能再用来派生关闭超时——`app.Run` 用 `context.WithoutCancel(ctx)` 剥离取消信号后再加超时。
- goroutine 必须有明确的退出路径；向 channel 发送前先确认缓冲区容量（`serveErr := make(chan error, 1)`）。
- `time.Now()` 与 ID 生成通过 `WithClock` / `WithIDGenerator` 注入，**不要在业务代码里直接调用**，否则测试无法复现。

---

## 7. HTTP 层约定

- 路由模式使用 Go 1.22+ 的增强语法：`"GET /api/v1/users/{id}"`，路径参数用 `r.PathValue("id")` 读取。仅匹配根路径用 `"GET /{$}"`。
- 每个 handler 遵循**四段式**：解码 → 校验 → 调用 service → 渲染。段与段之间失败即 `return`，不嵌套 `if`。
- handler **不返回 error**，总是自己写出完整响应；错误统一走 `fail` / `failPage`。
- 请求体一律经 `httpx.DecodeJSON`：`MaxBytesReader` 限流、`DisallowUnknownFields` 拒绝未知字段、检查尾部多余内容。
- 查询参数一律经 `httpx.DecodeQuery` 绑定到带 `query:"..."` 标签的结构体，再 `Normalize()` → `Validate()`。**不直接在 handler 里读 `r.URL.Query()`。**
- 排序字段、状态取值一律走**白名单**（`model.SortableUserFields` / `UserStatusNames()`），绝不把用户输入拼进查询。
- 响应一律经 `view`：`Success` / `Created` / `NoContent` / `Failure` / `JSON` / `HTML` / `ErrorPage`。**handler 里不出现 `json.Marshal` 与 `w.Write`。**
- 序列化**先于**写响应头：`httpx.WriteJSON` 先 `Marshal` 再 `WriteHeader`，避免「已发 200 但响应体为空」的半成品响应。
- 所有超时显式设置：`ReadTimeout` `ReadHeaderTimeout` `WriteTimeout` `IdleTimeout` `MaxHeaderBytes`。net/http 的默认值是 0（永不超时），生产环境等于自杀。
- 客户端 IP 从 `X-Forwarded-For` / `X-Real-IP` 读取时必须意识到它们**可被伪造**，只有部署在可信代理之后才可信。

---

## 8. 测试规范

- 测试文件与被测文件同目录、同包，命名 `<source>_test.go`；需要访问未导出成员时就用同包测试，不额外造 `export_test.go`。
- **表驱动优先**，子测试名用中文描述场景（`t.Run("邮箱已存在", ...)`），失败输出一眼可读。
- 断言消息统一 `"got = %v, want %v"` 风格，并且**包含足够上下文**（哪个字段、哪个查询串）。
- 用 `t.Helper()` 标记辅助函数，让失败行号指向真正的测试位置。
- 用 `t.Fatalf` 中止后续无意义的断言，用 `t.Errorf` 让同一用例暴露多个问题。
- **确定性**：注入固定时钟（`WithClock`）、确定性 ID 生成器（`WithIDGenerator`）、内存仓储。测试里不出现 `time.Sleep` 与真实时间比较。
- **不绑定端口**：HTTP 层测试用 `httptest.NewRecorder` 直接驱动 handler。只有 `internal/app` 与 `cmd/server` 的集成测试会向内核申请一个空闲端口，用于验证真实监听与优雅关闭；申请失败时 `t.Skipf` 而不是失败。
- 测试替身要**编译期断言**满足接口：`var _ repository.UserRepository = failingRepository{}`。
- 覆盖四类路径：正常路径、边界值（空、零、上限、越界）、错误路径（每种领域错误各一条）、并发/取消路径。
- 不修改全局状态，除非显式保存并 `defer` 恢复（`slog.SetDefault`）。
- 不使用 `t.Parallel()`，除非确认没有共享状态；本项目测试足够快，串行更易排查。

---

## 9. 性能与内存

- 已知容量时用 `make([]T, 0, n)` 预分配（`prealloc` 会检查）。
- 用 `slices` / `maps` / `cmp` 等标准库泛型工具，不手写排序与查找。
- 排序必须**稳定**且有兜底比较键（`sortUsers` 在同值时比较 ID），否则分页结果不可复现。
- 用 `min` / `max` 内建函数，不写三元模拟。
- 字符串拼接用 `strings.Builder` 或直接 `+`（小规模）；循环内避免 `fmt.Sprintf`。
- 只需要总数时不要加载明细：`Statistics` 用 `Size: 1` 只取 `Total`。
- 避免不必要的分配：`User.Clone()` 是值拷贝（全部字段都是值类型），成本远低于一次堆分配加锁。
- 不用 `interface{}` / `any` 承载可以静态描述的数据；`any` 只出现在真正多态的位置（`Envelope.Data`、模板数据）。

---

## 10. 安全

- **对外消息与内部原因分离**：`httpx.Error.Message` 给客户端，`.Err` 只进日志。未识别的错误一律 500 + 固定文案。
- 日志**不得输出**密码、令牌、完整 DSN（`config.LogValue` 对 DSN 做脱敏）、以及完整请求体。
- 解析错误信息要**截断**：`sanitizeDecodeError` 限制在 160 字节，避免把整个请求体回显给客户端。
- 模板渲染依赖 `html/template` 的上下文感知自动转义，**不使用 `template.HTML` 绕过转义**。
- 客户端提供的标识符（如 `X-Request-ID`）必须清洗：限长 + 拒绝控制字符，防止日志注入。
- 最小权限：容器以非 root 用户运行，`CGO_ENABLED=0` 静态编译，`-trimpath` 去除本地路径。
- 依赖治理：`go.mod` 保持零第三方依赖；引入新依赖前必须回答「标准库为什么不够」。

---

## 11. Git 与提交

- 提交信息用祈使句，首行 ≤ 72 字符，说明**做了什么与为什么**，不写「修改了一些文件」。
- 一个提交只做一件事；重构与行为变更分开提交。
- 提交前本地跑通 `./scripts/check.ps1`（或 `make check`）。
- 不提交生成物：`bin/`、`coverage.out`、`coverage.html` 已在 `.gitignore` 中。

---

## 12. 禁止清单

| 禁止 | 原因 | 替代做法 |
| --- | --- | --- |
| 包级 `init()` 做业务装配 | 隐式依赖、无法测试、顺序不可控 | 在 `internal/app` 显式构造注入 |
| 全局变量持有 service / repo | 破坏可测试性与并发安全 | 构造函数注入 |
| `panic` 作为常规错误传播 | 越过错误处理契约 | 返回 `error`；只在装配期程序员错误时 panic |
| `recover` 在非中间件位置 | 掩盖 bug | 统一由 `middleware.Recovery` 兜底 |
| 用 `%v` 包装错误 | 断掉错误链 | 用 `%w` |
| 字符串比较判断错误类型 | 脆弱、易受文案变更影响 | `errors.Is` / `errors.As` |
| handler 里手写 JSON / HTML | 绕过统一包体与转义 | 交给 `view` |
| 在 `model` 里导入 `net/http` | 领域层被协议污染 | 状态码映射放 `controller` |
| 把 `context` 存进结构体 | 生命周期错配 | 作为第一个参数逐层传递 |
| 直接拼 SQL / 排序字段 | 注入风险 | 白名单 + 参数化 |
| 忽略 `gofmt` / `go vet` 输出 | 门禁失效 | 提交前跑 `check` |

---

## 13. 评审清单

提交前逐条自查：

- [ ] `gofmt -l .` 无输出，`go vet ./...` 无告警
- [ ] `go test ./... -count=1` 全绿，新增代码有对应测试
- [ ] 导出标识符都有以名字开头的中文文档注释
- [ ] 错误用 `%w` 包装并带层级前缀，出错时返回零值
- [ ] 没有 `(nil, nil)` 返回组合
- [ ] handler 保持四段式，业务规则没有渗进 controller
- [ ] 依赖方向没有反向导入（`model` 不碰 HTTP，`middleware` 不碰业务）
- [ ] 用户输入经过 `Normalize` → `Validate`，枚举值走白名单
- [ ] 新增配置项同时更新了 `internal/config`、`configs/app.env.example` 与 README 表格
- [ ] 新增接口同时更新了 `docs/openapi.yaml` 与首页接口清单
- [ ] 对外错误消息不含内部实现细节
- [ ] 没有引入新的第三方依赖（或已在评审中说明必要性）
