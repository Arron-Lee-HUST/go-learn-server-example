# 错误处理、defer 与 panic：写出可诊断的程序

本课不是背几个 errors API，而是练习把“哪里失败、为什么失败、谁负责处理”设计清楚。建议按顺序运行示例、修改输入、观察错误链，再完成最后的文件配置实验。

## 学习目标与先修知识
先掌握函数、多返回值、接口和包。完成后应能定义错误、包装错误、识别错误类别、使用 defer 清理资源，并知道 panic/recover 的边界。

## 1. 为什么 Go 把错误作为返回值
函数调用不仅可能成功，也可能失败。Go 把失败显式放在返回值中，调用者必须决定继续、重试、转换还是返回：

~~~go
value, err := load()
if err != nil {
    return fmt.Errorf("load profile: %w", err)
}
use(value)
~~~

这比隐藏控制流更容易阅读。成功通常返回 nil error；失败返回非 nil error。不要为了省略判断而忽略关键错误。

## 2. 从最小可运行例子理解 error
新建目录 error-lab，运行 go mod init example.com/error-lab，创建 main.go：

~~~go
package main

import (
    "errors"
    "fmt"
)

func divide(a, b int) (int, error) {
    if b == 0 {
        return 0, errors.New("除数不能为零")
    }
    return a / b, nil
}

func main() {
    result, err := divide(10, 0)
    if err != nil {
        fmt.Println("计算失败：", err)
        return
    }
    fmt.Println("结果：", result)
}
~~~

运行 go run .，再把除数改成 2。观察成功和失败路径。error 本身是一个接口，任何实现 Error() string 的类型都能作为错误返回。

## 3. 创建稳定的错误类别
固定错误可用 errors.New 声明为包级变量：

~~~go
var ErrNotFound = errors.New("record not found")
var ErrConflict = errors.New("record conflict")
~~~

调用方可以判断错误语义，而不是依赖文案。不要用 err.Error() == "..."，文案可能变化或被包装。

## 4. 包装错误：%w、Is 与 As
当底层错误需要保留时，用 %w：

~~~go
data, err := os.ReadFile("settings.json")
if err != nil {
    return fmt.Errorf("read settings.json: %w", err)
}
~~~

errors.Is(err, os.ErrNotExist) 沿错误链判断是否包含某个错误值。errors.As(err, &target) 沿错误链查找某个错误类型，并把匹配值写入 target。

~~~go
if errors.Is(err, os.ErrNotExist) {
    fmt.Println("配置文件不存在，可以创建默认配置")
}

var pathErr *os.PathError
if errors.As(err, &pathErr) {
    fmt.Println("失败路径：", pathErr.Path)
}
~~~

%v 只格式化文本，不建立可供 Is/As 遍历的包装关系；需要保留根因时使用 %w。

## 5. 自定义错误：让错误携带结构化信息
~~~go
type ValidationError struct {
    Field string
    Rule  string
}

func (e *ValidationError) Error() string {
    return e.Field + " 不满足规则：" + e.Rule
}
~~~

返回时可创建 &ValidationError{Field:"email", Rule:"不能为空"}。调用方使用 errors.As 取出 Field 和 Rule。只有当调用方确实需要根据错误类型采取不同动作时，才值得定义自定义错误类型。

## 6. 错误在哪一层处理
以 Web 服务为例：
- Repository 负责把数据库错误返回给上层，必要时添加“查询用户”等上下文。
- Service 负责业务规则，例如用户不存在、邮箱冲突。
- Handler 将业务错误映射成 404、409 等 HTTP 状态码。
- 应用边界记录一次完整日志，并带上 request ID。

不要每层都打印同一个错误；也不要把 SQL、堆栈、密钥直接返回给客户端。错误应向上返回，直到某一层有能力做出处理决策。

## 7. defer：资源清理与执行顺序
~~~go
func readFile(path string) error {
    file, err := os.Open(path)
    if err != nil {
        return err
    }
    defer file.Close()

    scanner := bufio.NewScanner(file)
    for scanner.Scan() {
        fmt.Println(scanner.Text())
    }
    return scanner.Err()
}
~~~

资源成功获取后再 defer Close。多个 defer 后进先出；defer 语句执行时会先计算普通参数：

~~~go
func demo() {
    n := 1
    defer fmt.Println("参数已保存：", n)
    defer func() { fmt.Println("闭包读取：", n) }()
    n = 2
}
~~~

输出顺序是闭包先打印 2，再打印参数先前保存的 1。循环里反复 defer 可能让资源直到整个函数返回才释放，应将每次迭代的资源处理放进独立函数。

## 8. panic 与 recover 的边界
panic 用于程序无法沿正常路径继续的情况，例如内部不变量被破坏或运行时错误。普通业务失败应返回 error，不要用 panic 表示“用户不存在”。

recover 只有在 deferred 函数中调用才有效，并且只能恢复当前 goroutine 的 panic。HTTP Recovery 中间件可以隔离单次请求中的 panic，但不能替代修复 bug，也不能捕获另一个 goroutine 的 panic。

## 9. 综合实验：可靠的配置加载器
创建 config.go，实现 Load(path string) (Config, error)：
1. 用 os.ReadFile 读取文件。
2. 文件不存在时保留 os.ErrNotExist 错误链。
3. 空文件返回 ErrEmptyConfig。
4. 用 encoding/json 解码为结构体。
5. 校验必填字段和端口范围。
6. 为每个阶段增加上下文，但不要重复打印日志。

测试至少覆盖：文件不存在、空文件、JSON 格式错误、字段缺失、端口越界和合法配置。测试文件使用 t.TempDir，避免依赖本机固定路径。

## 常见错误
- 用字符串比较错误；应使用 Is/As。
- 使用 %v 包装却期待 Is 生效；应使用 %w。
- 成功时返回一个装有 nil 指针的非 nil error。
- 用 panic 表达正常业务失败。
- 在资源打开失败前就 defer Close。
- 在每一层重复记录同一个错误。
- 以为主 goroutine 的 recover 能捕获所有后台 goroutine。

## 分级练习与验收
基础：实现除法函数、文件读取函数，处理零除数和文件不存在。

进阶：定义 ValidationError，写多层包装，验证 errors.Is/errors.As。

独立编码：实现配置加载器及表驱动测试，并让一个 HTTP Handler 将 ErrNotFound 映射为 404、ErrConflict 映射为 409。

验收：能解释 error 接口、错误链、Is/As、defer 求值时机、panic 与 error 的边界；能从零写出上述配置加载器并测试全部失败路径。

---

## 9. 用错误链把故障原因逐层传递

假设文件读取失败，底层得到 `os.ErrNotExist`。配置加载器希望增加“读取配置文件”上下文，但又不应该丢掉底层错误类型：

```go
data, err := os.ReadFile(path)
if err != nil {
    return Config{}, fmt.Errorf("read config %q: %w", path, err)
}
```

调用方可以使用：

```go
if errors.Is(err, os.ErrNotExist) {
    // 文件不存在：提示用户创建配置
}
```

`%w` 会把原始错误放进错误链；`%v` 只格式化文本，不保留可供 Is/As 检查的包装关系。错误链的价值是同时保留“发生在哪一层”和“底层到底是什么”。

## 10. Is 与 As 的选择

- `errors.Is(err, target)`：判断错误链中是否包含某个已知错误值。
- `errors.As(err, &target)`：判断错误链中是否存在某种错误类型，并取出该值。

业务层可以定义稳定的哨兵错误，例如 `ErrNotFound`、`ErrConflict`；需要附带字段、资源 ID 或校验详情时，定义具体错误类型并实现 Error 方法。

不要让 HTTP 状态码渗入领域包。领域层只表达“未找到”或“冲突”，HTTP Handler 再把它们映射为 404/409。

## 11. 错误处理与资源生命周期

`defer` 常用于资源释放，但必须在资源创建成功后再注册：

```go
file, err := os.Open(path)
if err != nil {
    return err
}
defer file.Close()
```

不要写成先 defer 再检查 err，否则 file 可能为 nil。也不要在每一层都打印同一错误：通常在错误最终被处理的位置记录一次日志，在中间层用 `%w` 增加上下文并返回。

## 12. 可运行练习与验收

使用 [calculator 实验](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/09-functions-packages)观察哨兵错误：

```bash
go test ./examples/09-functions-packages/...
go run ./examples/09-functions-packages/cmd/demo div 10 0
```

扩展任务：实现配置加载器，覆盖文件不存在、空文件、JSON 格式错误、必填字段缺失和端口越界。每一层增加上下文，最终由命令行入口决定错误展示和退出码。验收必须使用 `errors.Is` / `errors.As`，不能通过字符串相等判断错误类型。
