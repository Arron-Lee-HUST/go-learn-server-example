# HTTP 服务与客户端

> 本课从 Go 标准库 net/http 开始，不依赖 Gin。学完后，你将理解 HTTP Handler、路由、请求与响应、客户端超时、响应体关闭、中间件、服务端超时和优雅关闭。掌握标准库后，再学习 Gin 会容易得多。

## 1. HTTP 在后端开发中的位置

HTTP 是应用层请求—响应协议。客户端发出请求，服务端返回响应。浏览器、手机 App、其他后端服务和命令行工具都可以作为 HTTP 客户端。

一次请求包含方法、URL、请求头和可选请求体；响应包含状态码、响应头和可选响应体。Go 的 net/http 将这些概念映射为 `http.Request` 和 `http.Response`。

## 2. 第一个 HTTP 服务

创建 main.go：

```go
package main

import (
    "fmt"
    "log"
    "net/http"
)

func main() {
    http.HandleFunc("/hello", func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet {
            http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
            return
        }
        w.Header().Set("Content-Type", "text/plain; charset=utf-8")
        fmt.Fprintln(w, "Hello, HTTP!")
    })

    log.Println("listening on :8080")
    log.Fatal(http.ListenAndServe(":8080", nil))
}
```

运行 `go run .`，然后执行 `curl -i http://localhost:8080/hello`。

逐行理解：

- `http.HandleFunc` 注册一个处理函数。
- `http.ResponseWriter` 用于写响应头、状态码和响应体。
- `*http.Request` 包含客户端请求信息。
- `w.Header().Set` 设置响应头。
- `fmt.Fprintln` 将内容写入响应体。
- `http.ListenAndServe` 启动 HTTP 监听。

这里传入 nil 表示使用 DefaultServeMux（默认路由器）。真实项目通常显式创建自己的 ServeMux，避免全局默认路由器带来的隐式状态。

## 3. Handler 与 HandlerFunc

核心接口：

```go
type Handler interface {
    ServeHTTP(ResponseWriter, *Request)
}
```

任何实现了 ServeHTTP 方法的类型都能处理 HTTP 请求。

```go
type HelloHandler struct{}

func (HelloHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    fmt.Fprintln(w, "hello")
}
```

`http.HandlerFunc` 是一个适配器，可以把普通函数转换为 Handler：

```go
func hello(w http.ResponseWriter, r *http.Request) {
    fmt.Fprintln(w, "hello")
}

var handler http.Handler = http.HandlerFunc(hello)
```

理解 Handler 接口后，你就知道中间件为什么可以通过“接收一个 Handler，再返回一个 Handler”实现。

## 4. 使用 ServeMux 注册路由

Go 1.22 及以上版本的 ServeMux 支持更丰富的路由模式，例如方法和路径参数：

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /health", health)
mux.HandleFunc("GET /users/{id}", getUser)
```

读取路径参数：

```go
func getUser(w http.ResponseWriter, r *http.Request) {
    id := r.PathValue("id")
    fmt.Fprintf(w, "user id: %s", id)
}
```

若项目需要兼容更旧的 Go 版本，应按对应版本的路由能力设计，或选择成熟路由框架。不要把特定版本的 API 当成所有 Go 版本都存在。

## 5. 解析请求

### 5.1 方法与路径

```go
if r.Method != http.MethodPost {
    http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
    return
}
fmt.Println(r.URL.Path)
```

路由层应明确允许的方法。对于不支持的方法返回 405，而不是把它当作资源不存在。

### 5.2 查询参数

```go
page := r.URL.Query().Get("page")
keyword := r.URL.Query().Get("keyword")
```

查询参数都是字符串。需要数字时使用 strconv 转换，并处理转换错误和范围校验。

### 5.3 JSON 请求体

```go
type CreateUserRequest struct {
    Name string `json:"name"`
}

var req CreateUserRequest
decoder := json.NewDecoder(r.Body)
decoder.DisallowUnknownFields()
if err := decoder.Decode(&req); err != nil {
    http.Error(w, "invalid JSON", http.StatusBadRequest)
    return
}
```

读取请求体后应限制最大体积，避免客户端发送无限大的 Body：

```go
r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MiB
```

还可以检查是否存在第二个 JSON 值，防止请求体尾部包含额外内容。校验 JSON 语法成功不代表业务数据合法，还需要字段和业务规则校验。

## 6. 写出 JSON 响应

```go
func writeJSON(w http.ResponseWriter, status int, data any) {
    w.Header().Set("Content-Type", "application/json; charset=utf-8")
    w.WriteHeader(status)
    if err := json.NewEncoder(w).Encode(data); err != nil {
        // 状态码和部分响应可能已经写出，此时不能再假装能正常返回另一份响应。
        log.Printf("encode response: %v", err)
    }
}
```

重要规则：通常应先设置 Header，再调用 WriteHeader，最后写 Body。第一次写响应体也可能隐式提交 200；提交状态码后不能再修改响应头。

## 7. HTTP 客户端

最简单的 GET：

```go
client := &http.Client{Timeout: 5 * time.Second}
resp, err := client.Get("https://example.com")
if err != nil {
    return err
}
defer resp.Body.Close()

body, err := io.ReadAll(resp.Body)
if err != nil {
    return err
}
fmt.Println(resp.StatusCode, string(body))
```

关键点：

- 复用 http.Client，它内部管理连接复用。
- 设置 Timeout，避免请求无限等待。
- 检查请求错误。
- 一定关闭 resp.Body，否则连接可能无法及时复用或资源无法释放。
- HTTP 404/500 通常不会让 Client.Get 返回 error；它们是正常收到的 HTTP 响应，需要检查 StatusCode。
- 读取响应体时应根据业务限制大小，避免无限制读入内存。

### 7.1 使用 NewRequestWithContext

```go
ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
defer cancel()

req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
if err != nil { return err }

resp, err := client.Do(req)
if err != nil { return err }
defer resp.Body.Close()
```

context 可以让调用方取消请求或设置截止时间。调用结束后要执行 cancel，释放关联资源。

## 8. 中间件：包装 Handler

中间件通常定义为：

```go
type Middleware func(http.Handler) http.Handler
```

日志中间件：

```go
func logging(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        start := time.Now()
        next.ServeHTTP(w, r)
        log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
    })
}
```

注册：

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /health", health)
handler := logging(mux)
```

多个中间件可以嵌套，执行顺序取决于组合顺序。常见中间件包括 request ID、认证、日志、恢复、限流和 CORS。

注意：若要记录响应状态码，需要包装 ResponseWriter 并正确实现相关接口；不能简单假设所有 handler 都只使用 Write。

## 9. 使用自定义 http.Server

生产环境不要只依赖 ListenAndServe 的默认配置：

```go
srv := &http.Server{
    Addr:              ":8080",
    Handler:           mux,
    ReadHeaderTimeout: 5 * time.Second,
    ReadTimeout:       15 * time.Second,
    WriteTimeout:      30 * time.Second,
    IdleTimeout:       60 * time.Second,
}
```

- ReadHeaderTimeout：读取请求头的最长时间。
- ReadTimeout：读取整个请求（包括请求体）的时间预算。
- WriteTimeout：响应写入超时。
- IdleTimeout：Keep-Alive 空闲连接等待时间。

超时配置要根据上传文件大小、长请求和业务响应特点制定。过短会误伤正常请求，过长会让慢客户端长期占用资源。

## 10. 优雅关闭

部署系统通常会向进程发送 SIGTERM。优雅关闭的目标是停止接收新请求，并给正在处理的请求一个完成窗口。

```go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()

go func() {
    <-ctx.Done()
    shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()
    if err := srv.Shutdown(shutdownCtx); err != nil {
        log.Printf("graceful shutdown failed: %v", err)
    }
}()
```

服务关闭时还要考虑数据库连接池、消息消费者和后台 goroutine 的停止顺序。Shutdown 超时后可能需要调用 Close 强制关闭。

## 11. 测试 HTTP Handler

```go
func TestHealth(t *testing.T) {
    mux := http.NewServeMux()
    mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusNoContent)
    })

    req := httptest.NewRequest(http.MethodGet, "/health", nil)
    recorder := httptest.NewRecorder()
    mux.ServeHTTP(recorder, req)

    if recorder.Code != http.StatusNoContent {
        t.Fatalf("got %d, want 204", recorder.Code)
    }
}
```

httptest 可以在进程内模拟请求，不需要真实监听端口。测试客户端行为时可使用 httptest.NewServer 创建临时服务。

## 12. 常见错误排查

- **请求返回 404**：确认路由路径、方法、尾部斜杠和路由器版本。
- **请求返回 405**：路径可能存在，但方法不匹配。
- **JSON 解码失败**：检查 Content-Type、JSON 语法、字段类型和请求体大小。
- **客户端一直等待**：为 Client 和 Request Context 设置超时。
- **连接无法复用**：确认响应体已关闭，必要时读完响应体。
- **服务无法退出**：检查后台 goroutine、Shutdown context 和连接处理。
- **响应头没有生效**：Header 必须在 WriteHeader 或写 Body 之前设置。

## 13. 练习与验收

基础：
1. 使用 net/http 实现 GET /hello 和 GET /health。
2. 实现 GET /users/{id}，验证路径参数。
3. 实现 POST /users，解析 JSON 并校验必填字段。

进阶：
1. 编写 JSON 响应辅助函数和日志中间件。
2. 编写带超时的 HTTP 客户端，处理 404、500 和网络超时。
3. 使用 httptest 为成功、非法参数和未知路由编写测试。

工程：
1. 用 http.Server 启动服务，配置超时和优雅关闭。
2. 加入 request ID、请求体大小限制和结构化日志。
3. 对客户端请求传递 context，验证取消行为。

验收：
- [ ] 能解释 Handler、HandlerFunc、ServeMux 的关系。
- [ ] 能正确解析路径、查询参数和 JSON Body。
- [ ] 能说明状态码提交后为何不能随意修改 Header。
- [ ] 能复用 HTTP Client、设置超时并关闭响应体。
- [ ] 能编写中间件并解释执行顺序。
- [ ] 能配置服务端超时和优雅关闭。
- [ ] 能使用 httptest 测试接口。
