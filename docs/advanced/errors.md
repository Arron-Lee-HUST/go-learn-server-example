# 错误处理、defer 与 panic

> 本课目标：理解 Go 为什么把错误作为普通值返回，学会检查、包装、比较和分类错误；掌握 defer 的执行规则；理解 panic/recover 的适用边界，能够写出可诊断、可测试的错误处理代码。

## 1. Go 的错误处理思想

很多语言使用异常机制表示失败。Go 的常见方式是让函数显式返回一个 error：

```go
value, err := doSomething()
if err != nil {
    // 处理错误
    return err
}
```

这意味着调用者可以直接看到哪些操作可能失败，并决定如何处理。错误不是需要忽略的噪声，而是函数契约的一部分。

## 2. error 是什么

标准库定义的 error 是一个接口：

```go
type error interface {
    Error() string
}
```

任何实现了 Error() string 方法的类型都可以作为 error 返回。

```go
func divide(a, b float64) (float64, error) {
    if b == 0 {
        return 0, errors.New("除数不能为零")
    }
    return a / b, nil
}
```

调用：

```go
result, err := divide(10, 0)
if err != nil {
    fmt.Println("计算失败:", err)
    return
}
fmt.Println(result)
```

约定上，成功时返回 nil error；失败时返回非 nil error。不要在失败时返回 nil，也不要在成功时返回一个包装了 nil 指针的非 nil error。

## 3. 创建错误的方式

### 3.1 errors.New

适合固定错误：

```go
var ErrNotFound = errors.New("record not found")
```

如果错误需要被调用方识别，通常定义成包级变量，并以 Err 开头命名。

### 3.2 fmt.Errorf

适合添加上下文信息：

```go
if err != nil {
    return fmt.Errorf("读取配置文件: %w", err)
}
```

这里的 `%w` 表示包装原始错误，保留错误链。若只使用 `%v`，文本仍会显示，但 errors.Is / errors.As 无法沿着该包装链识别原错误。

## 4. errors.Is：判断错误语义

```go
data, err := os.ReadFile("config.json")
if err != nil {
    if errors.Is(err, os.ErrNotExist) {
        return fmt.Errorf("配置文件不存在: %w", err)
    }
    return fmt.Errorf("读取配置失败: %w", err)
}
_ = data
```

不要通过字符串比较判断错误：

```go
// 不推荐：错误文案可能变化，也可能被本地化。
if err.Error() == "file not found" { ... }
```

应该使用 errors.Is 判断是否属于某个错误类别。

## 5. errors.As：提取具体错误类型

有些错误包含额外字段，例如网络错误的超时信息。errors.As 可以沿错误链查找指定类型：

```go
var netErr net.Error
if errors.As(err, &netErr) && netErr.Timeout() {
    // 处理超时
}
```

区别：

- Is：判断错误链中是否存在某个目标错误。
- As：判断错误链中是否存在某种类型，并将其赋给目标变量。

## 6. 自定义错误类型

当错误需要携带结构化信息时，可以定义类型：

```go
type ValidationError struct {
    Field   string
    Problem string
}

func (e *ValidationError) Error() string {
    return e.Field + ": " + e.Problem
}
```

调用方：

```go
var validationErr *ValidationError
if errors.As(err, &validationErr) {
    fmt.Println("字段校验失败:", validationErr.Field)
}
```

自定义错误适合表达稳定的错误类别和上下文数据，不要为了每一种错误文案都创建一个新类型。

## 7. 错误应该在哪一层处理

以 Web 服务为例：

- Repository：返回数据库或存储层错误，并在必要时补充操作上下文。
- Service：识别业务规则失败，例如余额不足、用户不存在。
- Handler：把业务错误映射为 HTTP 状态码和对外错误码。
- 最外层：记录不可预期错误，避免敏感细节泄漏给客户端。

不要在每一层重复打印同一个错误日志，否则一次失败可能产生多条重复日志。通常在能够做出最终处理决策的边界记录日志，并携带请求 ID 等上下文。

## 8. defer：延迟执行清理操作

defer 常用于释放资源：

```go
file, err := os.Open("data.txt")
if err != nil {
    return err
}
defer file.Close()
```

函数返回前会执行已注册的 defer，适合关闭文件、释放锁、关闭响应体等。

### 8.1 defer 的执行顺序：后进先出

```go
func demo() {
    defer fmt.Println("first")
    defer fmt.Println("second")
    defer fmt.Println("third")
}
```

输出顺序是 third、second、first。多个 defer 类似栈结构，最后注册的先执行。

### 8.2 defer 参数何时求值

```go
x := 10
defer fmt.Println(x)
x = 20
```

输出 10，因为调用 defer 时参数已经求值。

若 defer 调用的是闭包，闭包读取变量的时间则可能是函数返回时：

```go
x := 10
defer func() {
    fmt.Println(x)
}()
x = 20
```

输出 20。理解这一区别可以避免闭包和循环变量相关问题。

### 8.3 defer 与命名返回值

defer 可以修改命名返回值：

```go
func example() (err error) {
    defer func() {
        if err != nil {
            err = fmt.Errorf("example failed: %w", err)
        }
    }()
    return errors.New("original")
}
```

这种技巧有用，但会增加控制流理解成本。只有在确实需要时才使用。

### 8.4 defer 与锁

```go
mu.Lock()
defer mu.Unlock()
```

这是常见且安全的写法。注意不要在长时间运行或可能阻塞的操作期间持有锁，除非业务确实要求。

## 9. panic：程序无法按正常路径继续

panic 表示当前 goroutine 进入异常控制流。它会停止当前函数的正常执行，逐层执行 defer，然后继续向上展开调用栈；若未被 recover，最终可能导致进程崩溃。

常见场景：
- 访问 nil 指针或数组切片越界触发运行时 panic。
- 程序初始化时遇到无法继续的配置错误（少数场景）。
- 明确违反程序内部不变量。

普通业务失败，例如用户不存在、参数不合法、数据库暂时不可用，应该返回 error，而不是 panic。

## 10. recover：恢复 panic 的边界

recover 只有在 deferred 函数中调用时才有效，并且只能捕获当前 goroutine 的 panic。

```go
func protect() {
    defer func() {
        if r := recover(); r != nil {
            log.Printf("recovered panic: %v", r)
        }
    }()

    panic("unexpected")
}
```

recover 不是跨 goroutine 的。主 goroutine 的 recover 无法捕获另一个 goroutine 的 panic；每个可能需要隔离恢复的 goroutine 都必须在自己的调用栈中设置 defer。

在 HTTP 服务中，框架 Recovery 中间件可以防止某个请求处理过程的 panic 直接终止整个服务，但仍应记录堆栈和请求信息，修复根因，而不是把 panic 当作正常控制流。

## 11. 一个完整练习：包装文件错误

```go
package config

import (
    "errors"
    "fmt"
    "os"
)

func Load(path string) ([]byte, error) {
    data, err := os.ReadFile(path)
    if err != nil {
        return nil, fmt.Errorf("load config %q: %w", path, err)
    }
    if len(data) == 0 {
        return nil, errors.New("config file is empty")
    }
    return data, nil
}
```

调用者：

```go
data, err := config.Load("missing.json")
if errors.Is(err, os.ErrNotExist) {
    fmt.Println("配置文件不存在")
} else if err != nil {
    fmt.Println("加载失败:", err)
} else {
    fmt.Println(string(data))
}
```

## 12. 常见误区

- **忽略错误**：使用 `_ , _` 丢弃关键操作错误，会让故障延迟暴露。
- **只比较错误字符串**：不稳定，应使用 Is/As。
- **用 %v 包装却期待 errors.Is 生效**：需要 %w。
- **每层都打印日志**：容易重复，选择合适边界记录。
- **用 panic 表示业务错误**：会破坏正常错误处理路径。
- **认为 recover 能捕获所有 goroutine 的 panic**：recover 只作用于当前 goroutine。
- **defer 太早持有资源**：如果资源获取失败，不要注册无效清理；先检查 err 再 defer Close。

## 13. 练习与验收

基础：
1. 编写除法函数，分别处理正常输入和除数为零。
2. 使用 fmt.Errorf 的 %w 包装文件读取错误。
3. 使用 errors.Is 判断 os.ErrNotExist。

进阶：
1. 定义 ValidationError，携带字段名和失败原因。
2. 编写函数返回多层包装错误，验证 errors.Is 仍可识别根因。
3. 写三个 defer，观察执行顺序与参数求值时机。

工程：
1. 为一个 Service 定义 ErrNotFound、ErrConflict 等业务错误。
2. Handler 使用 errors.Is 将业务错误映射成 404、409 等状态码。
3. 为一个 goroutine 边界编写 panic recovery，并记录堆栈；解释为何不能用它替代错误返回。

验收清单：
- [ ] 能解释 error 接口和 nil error 约定。
- [ ] 能使用 errors.New、fmt.Errorf 和 %w。
- [ ] 能区分 errors.Is 与 errors.As。
- [ ] 能定义并识别自定义错误类型。
- [ ] 能解释 defer 的执行顺序和参数求值时间。
- [ ] 能说明 panic 与普通 error 的边界。
- [ ] 能说明 recover 只能恢复当前 goroutine 的 panic。
