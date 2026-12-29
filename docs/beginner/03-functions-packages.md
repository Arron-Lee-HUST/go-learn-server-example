# 函数、作用域与包

本课目标：从写出单个函数，走到能够拆分一个小程序、管理错误并组织成可复用的包。请先运行示例，再尝试修改，不要只阅读。

## 学习目标
- 声明函数，理解参数、返回值、多返回值、可变参数。
- 理解 Go 的值传递，以及 slice、map 可能共享底层数据的原因。
- 使用函数值和闭包表达可复用行为。
- 使用 defer 管理资源。
- 区分 package 与 module，创建可导入的包。

## 1. 为什么要有函数
当所有逻辑都堆在 main 中，程序会变得难以阅读、复用和测试。函数把一件明确的工作封装起来，并通过参数和返回值定义边界。

~~~go
func greet(name string) string {
    return "你好，" + name
}

func main() {
    message := greet("小明")
    fmt.Println(message)
}
~~~

func 声明函数；参数列表描述输入；最后的 string 描述返回值类型；return 把结果交给调用方。声明函数不会自动执行，只有调用时才执行。

## 2. 多返回值与错误处理
Go 常用结果和 error 两个返回值表达操作可能失败。error 是普通值，nil 表示没有错误。

~~~go
func divide(a, b float64) (float64, error) {
    if b == 0 {
        return 0, errors.New("除数不能为 0")
    }
    return a / b, nil
}

func main() {
    result, err := divide(10, 2)
    if err != nil {
        fmt.Println("计算失败：", err)
        return
    }
    fmt.Println(result)
}
~~~

把除数改为 0，观察程序如何进入错误分支。函数负责报告失败，调用方决定提示用户、重试或向上返回。不要随意忽略重要 error。

多个返回值也可表达“值是否存在”，例如 map 查询和类型断言中的 comma-ok 惯用法。

## 3. 参数传递：Go 使用值传递
调用函数时，实参的值会复制给形参。传入 int 时复制数字；传入结构体时通常复制字段；传入指针时复制地址；传入 slice 时复制 slice 描述符，但描述符仍可能指向同一个底层数组。

~~~go
func changeNumber(n int) { n = 99 }
func changeFirst(items []int) { items[0] = 99 }

func main() {
    n := 10
    changeNumber(n)
    fmt.Println(n) // 10

    items := []int{1, 2, 3}
    changeFirst(items)
    fmt.Println(items) // [99 2 3]
}
~~~

特别注意 append：容量足够时可能复用原数组；容量不足时会分配新数组。函数内部 append 后，若调用方需要新的长度，通常必须接收函数返回的 slice。

## 4. 可变参数、函数值与闭包
可变参数在函数内部表现为 slice：

~~~go
func sum(nums ...int) int {
    total := 0
    for _, n := range nums { total += n }
    return total
}
~~~

函数也可以作为参数传递，例如把排序规则或计算策略交给调用方。闭包则是函数值与它引用的外部变量环境的组合：

~~~go
func makeCounter() func() int {
    count := 0
    return func() int {
        count++
        return count
    }
}
~~~

counter 连续调用会得到 1、2、3，因为返回的函数仍然引用 count。闭包不会自动保证并发安全；多个 goroutine 同时修改同一变量仍可能产生数据竞争。

## 5. defer 与资源管理
defer 将调用安排在当前函数返回前执行。多个 defer 后进先出；defer 调用的参数在 defer 语句执行时求值。

~~~go
func demo() {
    defer fmt.Println("最后执行")
    defer fmt.Println("倒数第二执行")
    fmt.Println("函数主体")
}
~~~

常见用途：关闭文件、关闭响应体、释放锁。资源创建成功后尽早 defer Close，可以减少遗漏。不要在长生命周期循环中不断 defer，否则资源可能一直保留到外层函数返回。

## 6. package 与 module
package 是源文件组织和命名空间边界；module 是依赖管理和版本边界，由 go.mod 声明。同一目录中的 Go 源文件通常属于同一个 package。首字母大写的标识符可被其他包访问，小写标识符仅包内可见。

初始化模块：go mod init example.com/learning。整理依赖：go mod tidy。

建议结构：
~~~text
learning/
  go.mod
  cmd/app/main.go
  internal/calculator/calculator.go
~~~

cmd 放可执行程序入口；internal 下的包有导入范围限制。不要为了显得复杂而创建大量空目录。

## 7. 动手：从零完成 calculator 包
第一步：创建模块和 calculator 包，实现 Add、Subtract、Multiply、Divide。Divide 除数为零时返回 error。
第二步：创建 main 程序，导入 calculator，调用函数并处理错误。
第三步：为四个函数写测试，覆盖正数、负数、零和除数为零。
第四步：再把固定输入替换成命令行参数，错误时输出用法提示。

运行 go test ./... 和 go run ./cmd/app。

## 常见错误
- 调用返回 error 的函数却忽略错误。
- 误以为 Go 是引用传递。
- 混淆 package 与 module。
- 误以为 defer 在每次循环迭代结束时执行。
- 为了导出函数，把所有内部细节都改成大写。

## 分级练习与验收
入门：写摄氏度和华氏度转换函数。
进阶：写统计函数，接收整数 slice，返回最小值、最大值、平均值；空 slice 返回明确错误。
独立编码：创建 calculator 包、命令行入口、测试和 README。

验收时能够解释函数输入输出、错误路径、slice 共享底层数据的行为，以及 package/module 区别；并能不看教程重新实现核心功能。

---

## 8. 从调用到返回：读懂函数的完整执行过程

先把函数看作一个有明确边界的小合同：

- 输入：调用方必须提供什么数据？
- 前置条件：哪些输入允许，哪些输入不允许？
- 输出：成功时返回什么？
- 失败：失败如何表达，调用方应该怎样处理？
- 副作用：函数是否修改外部状态、写文件、发网络请求或打印内容？

例如 `Divide(10, 0)` 不应该悄悄返回一个看似正常的数字。它应该返回一个可识别的错误，让调用者决定如何呈现。把这些内容写在函数设计之前，比先写代码再猜行为更可靠。

### 8.1 参数、返回值与命名结果

普通返回值适合绝大多数函数：

```go
func RectangleArea(width, height float64) (float64, error) {
    if width <= 0 || height <= 0 {
        return 0, errors.New("宽和高必须大于 0")
    }
    return width * height, nil
}
```

命名返回值允许在函数签名中声明返回变量，但它并不意味着应该大量使用裸 `return`。对初学者而言，显式返回值通常更容易读懂：

```go
func ParsePositiveID(raw string) (int, error) {
    id, err := strconv.Atoi(raw)
    if err != nil {
        return 0, fmt.Errorf("解析 ID: %w", err)
    }
    if id <= 0 {
        return 0, errors.New("ID 必须大于 0")
    }
    return id, nil
}
```

请留意错误包装使用 `%w`。调用方可以通过 `errors.Is` / `errors.As` 检查错误语义，而不必依赖错误字符串。

### 8.2 值传递、slice 与 append 的实验

Go 的参数传递始终是值传递。slice 本身是一个包含指针、长度和容量的描述符。复制描述符不等于复制底层数组：

```go
func replaceFirst(values []int) {
    values[0] = 99 // 修改共享底层数组
}

func appendOne(values []int) []int {
    values = append(values, 4)
    return values // 调用方需要接收新的 slice 描述符
}
```

练习时请分别构造容量足够和容量不足的 slice，打印 `len`、`cap`，并在 append 前后观察原 slice。不要依赖“append 一定修改原数组”或“一定分配新数组”这样的绝对结论，实际行为取决于容量。

### 8.3 defer 的求值时机

下面的代码输出什么？

```go
func main() {
    value := 1
    defer fmt.Println("defer:", value)
    value = 2
    fmt.Println("body:", value)
}
```

先自己预测，再运行。原因是 defer 语句执行时，函数和参数表达式已经求值；被延迟的是调用动作，不是参数表达式的求值。若需要在函数返回时读取变量的最终值，可以使用闭包：

```go
defer func() {
    fmt.Println("return-time value:", value)
}()
```

两种写法语义不同，应该根据意图选择，而不是机械套用。

## 9. 包边界：从文件组织到依赖方向

一个目录通常对应一个 package。package 名称是源代码中的标识符；import path 是模块路径加目录路径，两者并不要求完全相同。一个 package 可以由多个文件组成，但同一目录下的普通 Go 源文件必须使用一致的 package 声明（测试文件可以使用同包名或 `_test` 外部测试包）。

- `cmd/<name>`：可执行程序入口，负责解析参数和装配依赖。
- `internal/<name>`：模块内部实现，Go 工具链会限制外部模块导入。
- 普通业务包：通过清晰的导出 API 提供能力。
- `go.mod`：定义 module path、Go 版本和依赖版本。

不要按“一个类型一个目录”拆包。判断是否拆包时问：这个目录是否有独立职责？它是否有清晰的输入输出？是否能被独立测试？是否会形成循环依赖？

## 10. 配套代码：亲自运行 calculator 包

本课配套项目在 [examples/09-functions-packages](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/09-functions-packages)。

```bash
go test ./examples/09-functions-packages/...
go run ./examples/09-functions-packages/cmd/demo add 12 5
go run ./examples/09-functions-packages/cmd/demo div 10 0
```

预期：加法输出 `17`；除零命令返回错误并以非零状态退出。阅读 `calculator/calculator.go`、对应测试和 `cmd/demo/main.go`，沿着“参数解析 → 包函数 → 错误返回 → 终端输出”追踪调用链。

## 11. 练习：由模仿过渡到独立实现

**第一轮：预测。** 不运行程序，预测 defer 参数求值、slice append 和多返回值的结果，再执行验证。

**第二轮：修改。** 为 calculator 增加取模函数，明确浮点数和整数取模的差异；处理除数为零。

**第三轮：补缺。** 给命令行程序增加参数个数校验、非法数字和未知命令的测试。

**第四轮：改变需求。** 实现一个统计包：输入整数 slice，返回 count、sum、min、max 和 average。空 slice 必须返回明确错误；不要在包内打印结果。

**第五轮：独立重做。** 关闭本页，从空目录创建模块、业务包、命令行入口和测试。完成后再与配套示例比较。

验收不是“代码能运行”这么简单：必须能解释包的公开 API、错误契约、slice 的共享行为，并能在没有参考代码时重新实现。
