# 泛型、反射与 Context：从可复用函数到可取消任务

本课分成三个独立主题。建议先学泛型，再学反射，最后学习 Context。泛型解决编译期类型复用；反射解决运行时动态检查；Context 管理一次操作的生命周期。

## 学习目标与先修知识
需要理解函数、slice、map、指针、接口和 goroutine。完成后能写泛型函数与类型、选择接口或泛型、谨慎使用反射，并让后台任务响应取消和超时。

## 1. 为什么需要泛型
假设要返回切片第一个元素。如果分别为 int、string、float64 写函数，算法重复；若使用 any，调用者又必须做类型断言。泛型允许类型作为参数，同时保留静态类型检查。

~~~go
func First[T any](items []T) (T, bool) {
    if len(items) == 0 {
        var zero T
        return zero, false
    }
    return items[0], true
}
~~~

T 是类型参数；any 表示不限制类型；[]T 表示元素类型与 T 一致。空切片返回 T 的零值和 false，避免把“没有元素”误认为某个有效值。

## 2. 类型推断与约束
~~~go
first, ok := First([]string{"go", "rust"})
numbers, exists := First([]int{10, 20})
~~~

编译器通常能从实参推断 T。若推断不了，可显式写出类型参数 `First[MyType]`。

如果函数要比较大小，any 太宽泛，因为任意类型不一定支持 <。可以定义约束：

~~~go
type Ordered interface {
    ~int | ~int64 | ~float64 | ~string
}

func Min[T Ordered](a, b T) T {
    if a < b {
        return a
    }
    return b
}
~~~

| 表示类型集合的并集；~int 表示底层类型为 int 的类型集合，因此自定义 type UserID int 也满足。约束规定类型参数允许使用哪些操作。

## 3. 泛型类型：实现 Stack
~~~go
type Stack[T any] struct {
    items []T
}

func (s *Stack[T]) Push(value T) {
    s.items = append(s.items, value)
}

func (s *Stack[T]) Pop() (T, bool) {
    if len(s.items) == 0 {
        var zero T
        return zero, false
    }
    last := len(s.items) - 1
    value := s.items[last]
    s.items = s.items[:last]
    return value, true
}
~~~

练习时先实现 Len，再写测试：空栈 Pop、Push 一个元素后 Pop、连续 Push/Pop、不同类型实例。Stack[int] 与 Stack[string] 是不同实例化类型。

## 4. 泛型、接口与 any 如何选择
- 需要调用某个对象的行为，例如 Save、Read、Close：优先考虑小接口。
- 需要对多种类型执行相同算法，例如切片过滤、排序、栈：考虑泛型。
- 需要真正接收任意动态值，例如通用 JSON 数据：才考虑 any。
- 不要为只服务一种类型的简单函数增加泛型复杂度。

## 5. 反射是什么
reflect 允许程序运行时检查类型和值。JSON、ORM、测试框架会用它读取字段标签、构造对象或映射数据。业务代码优先使用静态类型、接口和泛型，因为反射会把部分错误从编译期推迟到运行时。

~~~go
type User struct {
    Name string
    Age  int
}

func main() {
    t := reflect.TypeOf(User{})
    v := reflect.ValueOf(User{Name: "Alice", Age: 20})
    for i := 0; i < t.NumField(); i++ {
        field := t.Field(i)
        fmt.Println(field.Name, field.Type, v.Field(i).Interface())
    }
}
~~~

Type 描述类型，Value 描述具体运行时值，Kind 描述底层类别。动态设置字段时通常要传指针并调用 Elem，然后检查 IsValid 和 CanSet；未导出字段不可随意通过反射修改。

## 6. Context 管理操作生命周期
Context 用来传递取消信号、deadline 和少量请求范围元信息。它不是普通配置容器。函数通常把 ctx 放在第一个参数，并向下游传递：

~~~go
func FindUser(ctx context.Context, id int64) (User, error) {
    return repo.Find(ctx, id)
}
~~~

不要把 ctx 存在长期存活的 struct 字段，不要用 nil，也不要在下游重新创建 Background 覆盖上游取消信号。

## 7. WithCancel：让 goroutine 能退出
~~~go
func worker(ctx context.Context, jobs <-chan int) {
    for {
        select {
        case <-ctx.Done():
            fmt.Println("worker stopped:", ctx.Err())
            return
        case job, ok := <-jobs:
            if !ok {
                return
            }
            fmt.Println("processing", job)
        }
    }
}
~~~

调用方通过 context.WithCancel(parent) 创建上下文；任务完成或用户取消时调用 cancel。worker 必须主动监听 Done，否则取消信号不会自动杀死 goroutine。

## 8. WithTimeout 与 WithDeadline
~~~go
ctx, cancel := context.WithTimeout(parent, 2*time.Second)
defer cancel()

req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
if err != nil {
    return err
}
resp, err := client.Do(req)
~~~

WithTimeout 表示从现在开始的时间预算；WithDeadline 使用绝对时间点。子 Context 的截止时间不会晚于父 Context。即使操作提前成功，也要调用 cancel 释放计时器等资源。

## 9. WithValue 的适用边界
WithValue 适合 request ID、trace ID 等跨 API 的请求范围元信息，不适合普通参数和可选配置。使用自定义 key 类型避免冲突。不要把密码、密钥或大型用户对象随意塞进 Context。

## 10. 完整实验：可取消的并发 URL 检查
第一步：写一个 check(ctx, url) 函数，创建带 ctx 的 HTTP 请求，并设置客户端超时。
第二步：启动固定数量 worker，通过 jobs channel 接收 URL。
第三步：每次网络请求都传递同一个父 Context 的派生上下文。
第四步：按 Ctrl+C 触发 signal.NotifyContext，停止派发新任务。
第五步：worker 监听 ctx.Done 并退出；main 等待全部 worker 结束。
第六步：测试正常响应、请求超时、父 Context 取消和 worker 退出。

## 常见误区
- 泛型不是 any 的语法糖，类型约束决定可用操作。
- ~T 不是“近似类型”，而是底层类型集合。
- 反射操作前检查 IsValid、CanSet，避免 panic。
- WithTimeout 后忘记 cancel。
- 下游忽略 ctx，取消无法传播。
- 用 WithValue 传普通业务参数。
- 认为 cancel 会强制终止 goroutine；它只是发出协作式信号。

## 分级练习与验收
基础：First[T]、Stack[T]，支持两种内置类型和一种自定义类型。

进阶：实现 Ordered 约束的 Min；用 reflect 读取结构体字段；对不可设置字段安全跳过。

独立编码：完成可取消 URL worker pool，设置单次请求超时、总任务 deadline、优雅退出和测试。

验收：能说明泛型/接口/any 的区别、类型约束、反射风险、Context 传播规则；能证明取消后所有 worker 都退出。

---

## 9. 泛型、接口与 any 的边界练习

这三个概念解决的问题不同：

| 能力 | 核心问题 | 典型用途 |
|---|---|---|
| 接口 | 一个值能执行哪些行为？ | Repository、Notifier |
| 泛型 | 一段算法如何适用于多种类型？ | Stack、Map、排序和转换 |
| any | 运行时接收任意类型的值 | 动态解码、通用边界 |

不要把所有函数都泛型化。若逻辑依赖某种行为，接口通常更合适；若算法只依赖类型集合或类型参数，泛型更自然；若必须运行时检查未知类型，才考虑 any 和类型断言。

## 10. Context 传播的时间预算

Context 取消是协作式机制，不会强行杀死 goroutine。一个请求的父 Context 被取消后，所有正确监听它的子任务都应尽快结束。

```go
ctx, cancel := context.WithTimeout(parent, 2*time.Second)
defer cancel()

request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
if err != nil {
    return err
}
response, err := client.Do(request)
if err != nil {
    return err
}
defer response.Body.Close()
```

这里的 2 秒是该请求的总预算之一部分，不应在每个下游调用中重新获得完整 2 秒。若父 Context 只剩 300ms，子 Context 最多也只能剩下这 300ms。

## 11. 仓库实验：观察取消而不是猜测

运行 [examples/06-concurrency-lab](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/06-concurrency-lab)：

```bash
go run ./examples/06-concurrency-lab -mode cancel
go test -race ./examples/06-concurrency-lab/...
```

观察取消信号发出后 worker 的日志、退出时机以及主 goroutine 如何等待完成。再把 worker 中的 `ctx.Done()` 分支注释掉，分析为什么程序可能无法按预期停止。

进阶任务：写一个 URL 探测 worker pool，固定 worker 数量、每个请求有 deadline、Ctrl+C 触发父 Context 取消。测试必须覆盖正常响应、超时、父 Context 取消和 worker 全部退出。禁止使用 Sleep 作为同步证明。
