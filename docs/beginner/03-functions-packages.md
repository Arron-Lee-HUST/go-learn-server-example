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