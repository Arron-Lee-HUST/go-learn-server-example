# HTTP 服务与客户端：从第一个 Handler 到可关闭的服务

本课先使用标准库 net/http 建立 HTTP 心智模型，再把相同概念迁移到 Gin。学习目标是理解请求如何进入 Handler、如何校验和返回 JSON、如何测试、如何控制超时与关闭服务。

## 学习目标与先修知识
先掌握函数、结构体、接口、JSON 和 Context。完成后能写一个小型 HTTP API，解释请求生命周期、测试 Handler、设置超时并优雅关闭。

## 1. 一次 HTTP 请求包含什么
请求由方法、URL、Header 和可选 Body 组成；响应由状态码、Header 和可选 Body 组成。Go 分别用 http.Request 和 http.Response 表达。客户端可以是浏览器、curl、手机 App 或另一个服务。

## 2. 最小服务：先运行再修改
创建 main.go：

~~~go
package main

import (
    "fmt"
    "log"
    "net/http"
)

func main() {
    mux := http.NewServeMux()
    mux.HandleFunc("GET /hello", func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "text/plain; charset=utf-8")
        fmt.Fprintln(w, "Hello, HTTP!")
    })

    log.Println("listening on :8080")
    log.Fatal(http.ListenAndServe(":8080", mux))
}
~~~

运行 go run .，另开终端执行 curl -i `http://localhost:8080/hello`。然后把 GET 改成 POST，再用 GET 请求，观察路由不匹配的结果。

## 3. Handler、HandlerFunc 与 ServeMux
Handler 是拥有 ServeHTTP(ResponseWriter, *Request) 方法的接口。HandlerFunc 是适配器，可以把普通函数转成 Handler。ServeMux 根据方法和路径把请求分发给对应 Handler。Go 1.22 起标准路由支持 GET /users/{id} 和 r.PathValue("id")；项目应明确 Go 版本，不能假设旧版本支持这些语法。

## 4. 解析路径、查询和 JSON
路径参数标识某个资源，例如 /users/42；查询参数用于筛选分页，例如 ?page=2；JSON Body 常用于创建和更新。查询值都是字符串，必须转换并校验范围。

~~~go
type CreateUserRequest struct {
    Name string `json:"name"`
}

func createUser(w http.ResponseWriter, r *http.Request) {
    r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
    defer r.Body.Close()

    var req CreateUserRequest
    decoder := json.NewDecoder(r.Body)
    decoder.DisallowUnknownFields()
    if err := decoder.Decode(&req); err != nil {
        http.Error(w, "invalid JSON", http.StatusBadRequest)
        return
    }
    if strings.TrimSpace(req.Name) == "" {
        http.Error(w, "name is required", http.StatusUnprocessableEntity)
        return
    }
    w.WriteHeader(http.StatusCreated)
    _ = json.NewEncoder(w).Encode(map[string]string{"name": req.Name})
}
~~~

JSON 语法正确不等于业务合法。还要处理请求体大小、必填字段、长度和业务规则。

## 5. 响应状态码和写入顺序
先设置 Header，再 WriteHeader，最后写 Body。第一次写 Body 会隐式提交 200。状态码一旦提交，就不能再修改响应 Header。常见状态码：200 查询成功、201 创建成功、204 无响应体成功、400 请求格式错误、401 未认证、403 无权限、404 不存在、409 冲突、500 服务内部错误。

## 6. 客户端：超时、状态码与响应体
~~~go
client := &http.Client{Timeout: 5 * time.Second}
resp, err := client.Get("https://example.com")
if err != nil {
    return err
}
defer resp.Body.Close()

if resp.StatusCode < 200 || resp.StatusCode >= 300 {
    return fmt.Errorf("unexpected status: %s", resp.Status)
}
body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
if err != nil {
    return err
}
fmt.Println(string(body))
~~~

HTTP 404/500 通常不是 Client.Get 的 Go error；它们是已收到的 HTTP 响应，必须检查 StatusCode。复用 Client，关闭响应体，限制读取大小，并通过 NewRequestWithContext 传递取消信号。

## 7. 中间件：包装 Handler
中间件接收一个 Handler 并返回另一个 Handler：

~~~go
func logging(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        start := time.Now()
        next.ServeHTTP(w, r)
        log.Printf("%s %s took %s", r.Method, r.URL.Path, time.Since(start))
    })
}
~~~

常见用途是日志、request ID、认证、恢复、限流和 CORS。中间件不应承载订单、库存等业务规则。若要记录状态码，需要正确包装 ResponseWriter，不能只依赖简单示例。

## 8. 使用 http.Server 控制资源
~~~go
srv := &http.Server{
    Addr:              ":8080",
    Handler:           mux,
    ReadHeaderTimeout: 5 * time.Second,
    ReadTimeout:       15 * time.Second,
    WriteTimeout:      30 * time.Second,
    IdleTimeout:       60 * time.Second,
}
~~~

超时应根据请求体大小、长轮询和业务时延制定。收到 SIGINT/SIGTERM 后调用 Shutdown，让新请求停止进入，并给处理中请求一个完成窗口；数据库、消息消费者和后台 goroutine 也要按顺序停止。

## 9. 测试 Handler
使用 httptest.NewRequest 创建请求，httptest.NewRecorder 接收响应，直接调用 mux.ServeHTTP，无需真实监听端口。测试应断言状态码、响应 Header 和 JSON 字段，而不只是字符串中包含某个词。

~~~go
func TestHealth(t *testing.T) {
    mux := http.NewServeMux()
    mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusNoContent)
    })

    req := httptest.NewRequest(http.MethodGet, "/health", nil)
    rec := httptest.NewRecorder()
    mux.ServeHTTP(rec, req)

    if rec.Code != http.StatusNoContent {
        t.Fatalf("status = %d, want 204", rec.Code)
    }
}
~~~

## 10. 从标准库迁移到 Gin
Gin 只是路由、参数绑定、中间件等 HTTP 开发体验的封装，并不会替你设计业务架构。对应关系：
- http.Handler / ServeMux 对应 Gin 的 Handler 和 Router。
- r.URL.Query() 对应 c.Query() / c.DefaultQuery()。
- JSON Decoder 对应 c.ShouldBindJSON()。
- http.Error / JSON Encoder 对应 c.JSON()。
- 自定义 Handler 包装对应 gin.HandlerFunc 与 c.Next()。

推荐先理解标准库的 Request/Response、状态码和 Context，再使用 Gin。绑定成功不代表业务校验完成；统一错误响应时优先用 ShouldBindJSON，由 Handler 控制错误格式。不要把 *gin.Context 传进 Service，应传 c.Request.Context()。

## 11. 从一个 Handler 逐步扩展成 API
按以下顺序完成，每一步都运行 curl 并写测试：
1. GET /health：只返回 204。
2. GET /users/{id}：解析正整数 ID；非法 ID 返回 400；不存在返回 404。
3. POST /users：限制 Body 体积、解析 JSON、校验必填字段；成功返回 201。
4. 抽出 writeJSON 和统一错误结构，避免每个 Handler 重复编码。
5. 抽出 Service，让 Handler 不直接操作数据结构或数据库。
6. 定义 Repository 接口，先使用内存实现。
7. 增加日志、request ID 和认证中间件。
8. 配置 http.Server 超时和 Shutdown。
9. 使用 Gin 重写同样接口，对比两种实现。

## 12. 排错清单
- 404：检查路径、方法、路由注册和 Go 版本。
- 405：路径存在但方法不匹配。
- JSON 解析失败：检查 Content-Type、字段类型、Body 大小和多余内容。
- 客户端卡住：检查 Client.Timeout、Request Context 和服务端依赖。
- 连接不能复用：确认响应体关闭并按需读完。
- Header 无效：确认在 WriteHeader/Body 之前设置。
- 服务不能退出：检查 Shutdown deadline 和后台 goroutine。

## 验收
能解释 Handler/HandlerFunc/ServeMux；能解析路径、查询和 JSON；能说明状态码和 Header 写入顺序；能正确设置客户端超时、检查 HTTP 状态码、关闭响应体；能编写中间件、测试接口和优雅关闭服务。

---

## 13. HTTP Server 生命周期与超时配置

`http.Server` 的零值超时通常意味着不设相应时间限制。生产服务不能只依赖默认值，应结合业务请求大小、上传需求和下游调用时间预算明确配置：

```go
server := &http.Server{
    Addr:              ":8080",
    Handler:           mux,
    ReadHeaderTimeout: 5 * time.Second,
    ReadTimeout:       15 * time.Second,
    WriteTimeout:      30 * time.Second,
    IdleTimeout:       60 * time.Second,
    MaxHeaderBytes:    1 << 20,
}
```

这些参数含义不同：

- ReadHeaderTimeout：读取请求头允许的最长时间，防止慢速发送 Header。
- ReadTimeout：读取整个请求（包括 Body）的时间上限。
- WriteTimeout：响应写入的时间上限。
- IdleTimeout：Keep-Alive 空闲连接等待下一请求的时间。
- MaxHeaderBytes：请求头允许占用的最大字节数。

若接口允许较大的上传 Body，需要结合请求体大小限制、读取时间和反向代理配置一起设计，不能简单把所有超时设成极大值。

## 14. 优雅关闭的完整顺序

收到 SIGINT/SIGTERM 后，建议按以下顺序：

1. 停止接受新连接和新请求。
2. 在限定时间内等待正在处理的请求完成。
3. 停止后台 worker，并等待它们退出。
4. 关闭数据库连接池、消息消费者等外部资源。
5. 记录超时关闭或未完成任务。

`Server.Shutdown(ctx)` 会尝试优雅关闭 HTTP 服务，但不会自动停止你自己创建的 goroutine，也不会自动关闭数据库连接。每类资源都必须由创建它的生命周期管理者负责释放。

## 15. HTTP 客户端：超时、状态码与 Body 关闭

```go
client := &http.Client{Timeout: 5 * time.Second}
request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
if err != nil {
    return err
}
response, err := client.Do(request)
if err != nil {
    return fmt.Errorf("request upstream: %w", err)
}
defer response.Body.Close()

if response.StatusCode < 200 || response.StatusCode >= 300 {
    return fmt.Errorf("upstream returned status %d", response.StatusCode)
}
```

`Client.Do` 在 HTTP 4xx/5xx 时通常不会返回 Go error；它会返回 Response。调用方必须检查状态码。响应体必须关闭；若需要连接复用，通常还应读取并丢弃剩余 Body，但必须限制读取大小，避免无界消耗。

## 16. 中间件的执行顺序

中间件通常通过包装 Handler 实现。若 A 包裹 B，则请求先经过 A，再经过 B；响应返回时顺序相反。顺序会影响 request ID、日志和 panic 恢复：

```text
Request ID → Recovery → Access Log → Authentication → Router
```

Recovery 应能捕获下游 Handler 的 panic；日志中间件应记录最终状态码。若 ResponseWriter 被包装，还要考虑是否需要透传 Flusher、Hijacker、Pusher 等接口，否则 WebSocket 或流式响应可能被破坏。

## 17. 可运行验收路线

沿用本章的逐步 API 练习，并把以下场景做成测试：

- 错误 HTTP 方法返回 405，而不是 404。
- 非法 JSON、未知字段、超大 Body 返回明确 4xx。
- 客户端 Context 取消后，下游操作能感知取消。
- 上游返回 500 时，客户端代码不会把它当作网络连接错误。
- 服务收到 SIGTERM 后停止监听并在 deadline 内退出。
- 所有成功和失败路径都关闭 Response Body。

验收时提交 curl 命令、httptest 测试、服务关闭日志和一次超时实验记录。
