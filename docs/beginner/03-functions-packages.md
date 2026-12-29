# 函数、作用域与包

本课目标：把程序拆分为可复用的函数与包，理解多返回值、错误返回、defer 和 Go 的可见性规则。

## 1. 函数与多返回值

函数使用 func 声明。相邻参数类型相同时可以合并书写。Go 常用多返回值表达“结果 + 错误”：

```go
package main

import (
    "errors"
    "fmt"
)

func divide(a, b float64) (float64, error) {
    if b == 0 {
        return 0, errors.New("除数不能为 0")
    }
    return a / b, nil
}

func main() {
    result, err := divide(10, 2)
    if err != nil {
        fmt.Println("计算失败:", err)
        return
    }
    fmt.Println(result)
}
```

错误是普通值，调用方必须决定如何处理。不要用空白标识符随意丢弃重要错误。

## 2. 参数、返回值与函数值

- Go 采用值传递；传递 slice、map、指针时，复制的是其描述符或地址，可能仍共享底层数据。
- 函数可以作为值传递，也可以作为参数和返回值。
- 可变参数在函数内部表现为 slice。
- 闭包可以访问外层变量，注意循环闭包和并发访问共享变量的问题。

```go
func sum(nums ...int) int {
    total := 0
    for _, n := range nums { total += n }
    return total
}
```

## 3. 包与模块

module 是依赖管理和导入路径的边界；package 是源代码组织与命名空间的边界。同一目录下的 Go 源文件通常属于同一个 package。

建议：
- 一个目录聚焦一个职责，包名简短且有意义。
- 包名与目录名保持一致，避免 util、common 这种无边界的大杂烩。
- 小写标识符仅包内可见；大写标识符可被其他包引用。
- 避免包之间循环导入；通过接口或调整职责打破循环。

## 4. defer 的资源管理

defer 在当前函数返回前执行，多个 defer 后进先出。参数在 defer 语句执行时求值：

```go
func readFile(path string) error {
    f, err := os.Open(path)
    if err != nil { return err }
    defer f.Close()
    // 读取文件……
    return nil
}
```

defer 适合关闭文件、释放锁、记录耗时。不要在长生命周期循环中不断 defer 资源释放，否则资源会一直保留到外层函数返回。

## 练习

1. 创建 calculator 包，实现 Add、Subtract、Multiply、Divide。
2. Divide 对除数为零返回 error，不要 panic。
3. 在 cmd/main.go 中导入 calculator 并处理错误。
4. 写一个使用 defer 记录函数耗时的示例。

## 验收标准

能够解释 module 与 package 的区别、导出规则、值传递与共享底层数据的关系；所有错误路径都有明确处理，包之间不存在循环依赖。
