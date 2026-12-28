# 泛型、反射与 Context

## 泛型
类型参数让函数和类型支持多种类型，同时保留编译期类型检查。约束用于限定类型集合或要求方法集。

```go
func First[T any](items []T) (T, bool) {
    if len(items) == 0 { var zero T; return zero, false }
    return items[0], true
}
```

## 反射
`reflect` 在运行时检查类型和值。反射灵活但可读性和安全性较差，优先考虑接口或泛型。

## Context
`context.Context` 用于跨 API 传递取消信号、截止时间和请求范围数据。不要把它存进结构体；将其作为函数第一个参数传递。

## 练习与验收
编写一个可通过 Context 取消的耗时任务；为泛型 First 函数编写空切片和非空切片测试。