# 变量、类型与流程控制

> 本课目标：从零理解 Go 如何保存数据、如何描述数据类型，以及程序如何根据条件选择执行路径和重复执行任务。完成本课后，你应该能独立编写简单的计算、判断和循环程序，并读懂常见编译错误。

## 1. 变量：给数据一个名字

变量（variable）用于保存程序运行期间可能变化的数据。声明变量时，Go 需要知道变量的类型。

```go
var name string
var age int
var active bool
```

如果没有显式赋值，变量会得到类型的零值：

| 类型 | 零值 |
|---|---|
| int、int64 等整数 | 0 |
| float32、float64 | 0 |
| bool | false |
| string | 空字符串 "" |
| 指针、slice、map、channel、函数、接口 | nil |

Go 不允许变量处于未初始化的随机状态。理解零值很重要，因为很多类型可以直接使用零值，例如空 slice 可以 append，nil map 可以读取但不能写入。

## 2. 声明变量的方式

### 2.1 var 声明

```go
var username string = "Alice"
var age int = 20
var score = 99.5 // 根据初始值推断类型
```

当类型明显时，可以省略类型；当希望明确表达类型或需要零值初始化时，可以保留类型。

### 2.2 短变量声明 :=

```go
name := "Go"
count := 3
```

短变量声明只能在函数内部使用。它会声明变量并根据右侧表达式推断类型。

注意：`:=` 是声明，不是普通赋值。已经存在的变量要使用 `=`：

```go
count := 1
count = 2
```

在同一个作用域中，短变量声明至少需要声明一个新变量，否则会编译失败。

### 2.3 多变量声明

```go
var (
    host = "127.0.0.1"
    port = 8080
    debug = false
)

x, y := 10, 20
x, y = y, x
```

Go 支持多重赋值，可以方便地交换变量。

## 3. 常量 const

常量在编译时确定，运行时不能重新赋值：

```go
const AppName = "Go Demo"
const MaxRetries = 3
```

常量可以分组声明。Go 还有 iota，可用于定义递增枚举值：

```go
type Status int

const (
    StatusPending Status = iota
    StatusRunning
    StatusDone
)
```

iota 在 const 声明块中从 0 开始，每遇到一行常量声明递增。枚举值应使用有意义的名称，不要在业务代码里到处写 0、1、2。

## 4. Go 的基本类型

### 4.1 整数

- int / uint：位宽与目标平台有关。
- int8、int16、int32、int64：明确位宽的整数。
- uint8、uint16、uint32、uint64：无符号整数。
- byte 是 uint8 的别名。
- rune 是 int32 的别名，常用于表示 Unicode 码点。

需要固定范围或跨平台数据格式时，优先使用明确位宽的类型。

### 4.2 浮点数

float32 和 float64 用于近似表示实数。浮点数不能精确表示所有十进制小数：

```go
fmt.Println(0.1 + 0.2)
```

结果可能不是你直觉中的精确 0.3。财务金额不要直接用 float64 做精确计算，通常使用整数最小货币单位或 decimal 类型。

### 4.3 布尔与字符串

bool 只有 true 和 false。Go 的 if 条件必须是 bool，不允许把整数当作真假值。

string 是不可变的字节序列，通常保存 UTF-8 编码文本。字符串长度 `len(s)` 返回字节数，不一定是字符数量。

```go
s := "Go语言"
fmt.Println(len(s)) // UTF-8 字节数
fmt.Println(utf8.RuneCountInString(s)) // Unicode 码点数量
```

遍历字符串时：
- `for i := 0; i < len(s); i++` 按字节遍历。
- `for index, r := range s` 按 UTF-8 解码后的 rune 遍历。

Unicode 字符、码点和用户看到的字素簇并非完全相同，复杂文本处理要使用专门库。

## 5. 类型转换

Go 不会自动把 int 转成 int64，也不会自动把整数转成字符串：

```go
var a int = 10
var b int64 = int64(a)
var f float64 = float64(a)
```

转换可能导致精度丢失或溢出，尤其是浮点转整数、较宽整数转较窄整数时。转换成功不代表业务值一定在目标范围内。

把整数转字符串要使用 strconv：

```go
text := strconv.Itoa(123)
number, err := strconv.Atoi("456")
if err != nil {
    return err
}
```

不要用 `string(123)` 期待得到 "123"；它表示把整数作为 Unicode 码点转换成字符串。

## 6. 运算符

算术：`+`、`-`、`*`、`/`、`%`。  
比较：`==`、`!=`、`<`、`<=`、`>`、`>=`。  
逻辑：`&&`、`||`、`!`。  
赋值：`=`、`+=`、`-=` 等。

逻辑运算符支持短路求值：

```go
if user != nil && user.Enabled {
    // 只有 user != nil 为 true，才会继续访问 Enabled
}
```

这是防止 nil 指针访问的常见写法。

## 7. if：条件分支

```go
score := 85

if score >= 90 {
    fmt.Println("优秀")
} else if score >= 60 {
    fmt.Println("通过")
} else {
    fmt.Println("未通过")
}
```

Go 的 if 条件不需要括号，但花括号必须使用。可以在 if 中声明短作用域变量：

```go
if value, err := strconv.Atoi("123"); err == nil {
    fmt.Println(value)
} else {
    fmt.Println("转换失败:", err)
}
```

value 和 err 的作用域只在 if/else 语句中。

## 8. switch：多分支选择

```go
switch status {
case "pending":
    fmt.Println("等待中")
case "running":
    fmt.Println("运行中")
case "done", "success":
    fmt.Println("已完成")
default:
    fmt.Println("未知状态")
}
```

Go 的 switch 默认不会像某些语言一样自动贯穿到下一个 case。需要贯穿时必须显式使用 fallthrough（通常不建议滥用）。

也可以不写表达式，把 switch 当作更清晰的多分支 if：

```go
switch {
case score >= 90:
    ...
case score >= 60:
    ...
default:
    ...
}
```

## 9. for：Go 唯一的循环关键字

传统循环：

```go
for i := 0; i < 5; i++ {
    fmt.Println(i)
}
```

类似 while：

```go
count := 0
for count < 3 {
    count++
}
```

无限循环：

```go
for {
    // 必须设计退出条件或响应取消信号
    break
}
```

break 结束当前循环；continue 跳过本轮剩余语句，进入下一轮。

## 10. range：遍历集合

```go
names := []string{"Alice", "Bob"}
for index, name := range names {
    fmt.Println(index, name)
}
```

range 可以遍历数组、slice、string、map 和 channel。每种类型返回的值不同：
- slice/array：索引和值。
- string：字节索引和 rune。
- map：key 和 value。
- channel：接收的元素，直到 channel 关闭。

如果不需要某个返回值，用空白标识符 `_` 忽略。

## 11. break、continue 与标签

break 默认只结束最内层循环。嵌套循环中需要结束外层循环时，可以使用标签：

```go
outer:
for i := 0; i < 3; i++ {
    for j := 0; j < 3; j++ {
        if i == 1 && j == 1 {
            break outer
        }
    }
}
```

标签适合少数需要跳出多层控制结构的场景，不应让代码控制流变得难以阅读。

## 12. 常见错误与排查

- **变量声明后未使用**：删除无用变量，或真正使用它。
- **把 := 当赋值**：确认变量是否已经声明以及当前作用域。
- **类型不匹配**：显式转换，并检查转换范围。
- **整数转字符串结果异常**：使用 strconv.Itoa 或 FormatInt。
- **字符串长度与字符数不一致**：区分字节、rune 和字素簇。
- **if 条件写成整数**：Go 条件必须是 bool。
- **循环没有退出条件**：检查 break、return、channel 关闭和 context 取消。

## 13. 综合练习：成绩统计器

编写命令行程序：
1. 准备一组学生成绩。
2. 计算平均分、最高分和最低分。
3. 根据分数输出等级。
4. 统计及格人数和不及格人数。
5. 空数据时给出合理提示。
6. 将计算逻辑拆成函数，避免所有代码写在 main 中。

进阶：从命令行参数读取分数，使用 strconv 转换并处理非法输入。

## 14. 本课验收

- [ ] 能使用 var、:= 和 const 声明变量与常量。
- [ ] 能解释常见类型及其零值。
- [ ] 能区分 int、int64、byte、rune。
- [ ] 能正确进行类型转换并处理转换错误。
- [ ] 能解释字符串 len 返回字节数的原因。
- [ ] 能使用 if、switch 和 for 表达控制逻辑。
- [ ] 能使用 range 遍历 slice、map 和 string。
- [ ] 能排查未使用变量、类型不匹配和死循环。

## 15. 下一课预习

下一课学习函数、作用域、包和模块。重点理解 Go 如何组织代码，以及为什么一个函数通常同时返回结果和 error。
