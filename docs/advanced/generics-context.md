# 泛型、反射与 Context

> 本课目标：理解 Go 泛型解决了什么问题、类型参数和约束如何工作；知道反射的能力与代价；掌握 context 的取消、超时和请求范围值传递。它们是编写通用库、框架和后端服务时的重要工具。

## 1. 泛型出现之前的问题

假设我们要写一个函数，返回切片第一个元素。没有泛型时，可能为每种类型写一个版本：

```go
func FirstInt(items []int) (int, bool) { ... }
func FirstString(items []string) (string, bool) { ... }
```

逻辑重复，类型越多函数越多。使用 any 虽然可以接收任意值，但调用方需要类型断言，失去编译期类型安全。

泛型允许把类型作为参数传入，让一份代码适用于多种类型，同时保留静态类型检查。

## 2. 第一个泛型函数

```go
func First[T any](items []T) (T, bool) {
    if len(items) == 0 {
        var zero T
        return zero, false
    }
    return items[0], true
}
```

解释：
- `[T any]` 声明类型参数 T。
- `any` 是 interface{} 的别名，表示 T 可以是任意类型。
- `[]T` 表示参数是 T 类型元素的切片。
- 返回值中的 T 与输入元素类型一致。
- 空切片时返回 T 的零值，并用 bool 表示是否取到元素。

调用：

```go
first, ok := First([]string{"go", "rust"})
number, exists := First([]int{10, 20})
```

编译器通常可以根据实参推断类型参数，也可以显式写出类型参数。

## 3. 类型约束 Constraint

并非所有操作都适用于任意类型。例如 any 类型不能直接比较大小：

```go
// T 为 any 时，a < b 无法编译。
func Min[T any](a, b T) T { ... }
```

如果要比较大小，需要约束 T 的能力。可以定义接口约束：

```go
type Ordered interface {
    ~int | ~int64 | ~float64 | ~string
}

func Min[T Ordered](a, b T) T {
    if a < b { return a }
    return b
}
```

- `| ` 表示类型集合的并集。
- `~int` 表示底层类型为 int 的类型集合，包括自定义类型。
- 约束描述类型参数允许具备的类型集合或方法集。

实际项目可以使用标准库 slices、maps、cmp 等包中的泛型工具，减少重复实现。

## 4. 泛型类型

泛型不仅能用于函数，也能定义类型：

```go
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
```

Stack[int] 和 Stack[string] 是不同的实例化类型。泛型类型适合容器、算法和通用数据处理，不意味着业务代码中每个 struct 都应该泛型化。

## 5. 泛型、接口与 any 的区别

- 接口值用于运行时多态：不同类型可以通过同一行为接口使用。
- 泛型用于编译期参数化：一份算法或数据结构适用于多种类型。
- any 是空接口别名，可以保存任意类型，但使用时通常需要类型断言或类型 switch。

经验：
- 需要调用对象行为时，优先考虑小接口。
- 需要对多种类型执行相同算法时，考虑泛型。
- 需要真正接受任意动态值时才使用 any。
- 不要为了炫技而给只服务一种类型的函数增加泛型。

## 6. 反射是什么

反射（reflect）允许程序在运行时检查类型和值，并在满足条件时动态读取或设置字段、调用方法。

常见用途：
- JSON、ORM 等序列化和映射框架。
- 依赖注入容器。
- 通用调试和诊断工具。
- 测试辅助工具。

反射灵活，但会增加运行时复杂度，错误可能从编译期推迟到运行时。业务代码中优先使用明确类型、接口和泛型。

## 7. reflect.Type 与 reflect.Value

```go
t := reflect.TypeOf(value)
v := reflect.ValueOf(value)
fmt.Println(t.Kind(), t.Name())
fmt.Println(v.Kind(), v.Interface())
```

- Type 描述类型信息。
- Value 描述运行时值。
- Kind 表示底层类别，例如 struct、slice、map、ptr。
- Name 对命名类型有意义，匿名组合类型的 Name 可能为空。

### 7.1 指针与 CanSet

```go
type User struct { Name string }

user := User{Name: "Alice"}
v := reflect.ValueOf(&user).Elem()
field := v.FieldByName("Name")
if field.IsValid() && field.CanSet() {
    field.SetString("Bob")
}
```

要通过反射修改变量，通常需要传入指针并 Elem 获取可设置的值。还必须检查 IsValid 和 CanSet，否则可能 panic。

未导出的字段受到反射访问限制。不要尝试绕过语言安全边界。

## 8. Context：跨调用传递取消信号

Context 不是普通配置对象，而是用于协调一次操作生命周期的机制。典型场景：
- HTTP 客户端取消请求。
- 用户断开连接后停止数据库查询。
- 父任务失败后取消子任务。
- 为 RPC 设置 deadline。

约定：context 通常作为函数第一个参数，并向下传递。

```go
func FindUser(ctx context.Context, id int64) (User, error) {
    return repo.Find(ctx, id)
}
```

不要将 context 存入长期存活的 struct，也不要传 nil。

## 9. WithCancel：主动取消

```go
ctx, cancel := context.WithCancel(context.Background())
defer cancel()

go func() {
    select {
    case <-ctx.Done():
        fmt.Println("worker stopped:", ctx.Err())
        return
    }
}()
cancel()
```

Done 返回的 channel 在 context 取消或 deadline 到达时关闭。调用方应监听 Done，并尽快结束工作。

## 10. WithTimeout 与 WithDeadline

```go
ctx, cancel := context.WithTimeout(parent, 2*time.Second)
defer cancel()

result, err := client.Do(request.WithContext(ctx))
```

WithTimeout 根据当前时间计算截止时间；WithDeadline 使用明确时间点。子 context 的 deadline 不会晚于父 context 的 deadline。

即使操作提前完成，也应调用 cancel 释放计时器和关联资源。

## 11. WithValue：请求范围元信息

WithValue 适合传递 request ID、trace ID 等跨 API 的请求范围元信息，不适合传递普通函数参数或可选配置。

推荐使用私有 key 类型，避免不同包之间 key 冲突：

```go
type contextKey string
const requestIDKey contextKey = "request_id"

ctx := context.WithValue(parent, requestIDKey, "req-123")
requestID, _ := ctx.Value(requestIDKey).(string)
```

不要把密码、整个用户对象或业务参数随意塞入 Context。身份信息应来自可信认证流程，并清楚定义其生命周期和使用边界。

## 12. Context 常见错误

- 创建 WithTimeout 后忘记 cancel。
- 下游函数忽略 ctx，导致取消无法传播。
- 将 context 放进 struct 长期保存。
- 用 Background 覆盖上游传入的 ctx，丢失取消信号。
- 用 WithValue 传递所有参数。
- 把 context.Done 关闭理解成业务成功；它只表示取消或 deadline 结束。

## 13. 练习与验收

基础：
1. 编写 First[T]，支持 int、string 和自定义类型。
2. 编写 Stack[T]，实现 Push、Pop、Len。
3. 使用 reflect.TypeOf 检查结构体字段类型。

进阶：
1. 定义 Ordered 约束，实现 Min、Max。
2. 使用反射读取结构体的 json tag，遇到未导出字段时安全跳过。
3. 编写一个工作函数，接收 Context 并在取消时退出。

工程：
1. 为 HTTP 请求设置总 deadline，并传递到数据库访问层。
2. 编写父任务控制多个子 goroutine 的取消示例。
3. 对比接口、泛型和 any 在一个数据处理场景中的可读性。

验收：
- [ ] 能解释类型参数、类型推断和类型约束。
- [ ] 能说明 ~T、| 和方法集约束的用途。
- [ ] 能区分接口多态与泛型参数化。
- [ ] 能解释 reflect.Type、Value、Kind、CanSet。
- [ ] 能说明反射的风险和适用场景。
- [ ] 能正确使用 WithCancel、WithTimeout 和 WithValue。
- [ ] 能解释为什么 context 应作为函数参数向下传递。
