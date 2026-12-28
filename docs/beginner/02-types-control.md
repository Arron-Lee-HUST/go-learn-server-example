# 变量、类型与流程控制

## 变量与常量
使用 `var` 声明变量，`:=` 在函数内声明并推断类型；`const` 声明编译期常量。Go 是静态类型语言。

```go
package main

import "fmt"

func main() {
    name := "Gopher"
    age := 1
    const language = "Go"
    fmt.Printf("%s: %s, age=%d\n", language, name, age)
}
```

## 基础类型
常见类型包括 `bool`、`string`、整数、浮点数、复数，以及由它们组合的复合类型。零值分别是 false、空字符串、0 等。

## 流程控制
Go 使用 `if`、`for`、`switch`；没有 `while`。`for range` 可遍历数组、切片、字符串、Map 和 channel。

## 练习与验收
1. 编写成绩等级判断程序，覆盖边界分数。
2. 使用 `for` 计算 1 到 100 的和。
3. 用 `switch` 实现简单菜单。
4. 解释变量零值与短变量声明的作用域。