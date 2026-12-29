# 变量、类型与流程控制

本课目标：理解 Go 的静态类型与零值，能够声明变量、完成类型转换，并使用分支和循环表达业务逻辑。

## 1. 变量声明与类型推断

Go 变量声明后必须使用，否则编译失败。函数内部常用短变量声明，函数外只能使用 var 声明。

```go
package main

import "fmt"

func main() {
    var name string = "Gopher"
    age := 1
    var score float64
    const language = "Go"

    fmt.Printf("%s / %s / age=%d / score=%.1f\n", language, name, age, score)
}
```

短变量声明只能在函数内部使用；同一作用域内至少要声明一个新变量。注意 `:=` 可能在内层作用域创建同名新变量，形成 shadowing（变量遮蔽）。

## 2. 零值与类型

Go 不会让变量处于未初始化的随机状态。常见零值：

| 类型 | 零值 |
|---|---|
| bool | false |
| string | 空字符串 |
| int、float 等数值 | 0 |
| 指针、slice、map、channel、interface、func | nil |
| struct | 所有字段分别为零值 |

整数类型包括 int、int8、int16、int32、int64 及无符号类型；float32、float64 表示浮点数。不同数值类型之间不会自动隐式转换。

```go
var count int = 12
var ratio float64 = float64(count) / 5
fmt.Println(ratio)
```

字符串是不可变的字节序列。处理 Unicode 字符时要区分字节长度和 rune 数量：

```go
s := "Go语言"
fmt.Println(len(s))        // UTF-8 字节数
fmt.Println(len([]rune(s))) // Unicode code point 数
```

## 3. if、switch 与 for

Go 的 if 条件不需要括号，但必须是 bool。可以在条件前声明仅供该 if 使用的变量：

```go
if n := len(items); n == 0 {
    fmt.Println("empty")
} else {
    fmt.Println("count:", n)
}
```

switch 默认不会像 C 一样贯穿执行；需要贯穿时才显式使用 fallthrough。for 是 Go 唯一的循环关键字：

```go
for i := 0; i < 5; i++ { fmt.Println(i) }
for condition { /* 类似 while */ }
for { /* 无限循环，使用 break 退出 */ }
for index, value := range items { fmt.Println(index, value) }
```

range 遍历 map 时顺序不保证稳定；不要依赖它输出固定排序。

## 4. 常见错误

- 将不同数值类型直接相加：先明确转换的精度与溢出风险。
- 认为字符串 len 返回字符数：它返回字节数。
- 在循环中对 range 变量取地址并保存：需要理解迭代变量语义，避免意外共享。
- 忽略整数除法：两个整数相除仍得到整数结果。

## 练习

1. 编写成绩等级判断，输入 0–100，拒绝范围外分数。
2. 使用 for 计算 1 到 N 的和，处理 N 小于 1 的情况。
3. 用 switch 实现菜单，输入未知选项时显示帮助。
4. 输入一段中文字符串，分别输出字节数和 rune 数。

## 验收标准

你应该能解释零值、静态类型、显式类型转换、变量遮蔽、range 的行为，并能为每个练习补充至少两个边界测试。
