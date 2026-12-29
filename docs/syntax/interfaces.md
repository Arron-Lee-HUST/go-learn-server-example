# 接口与组合

## 1. 接口表达行为

接口描述一组方法。类型只要实现接口要求的方法，就自动满足接口，不需要显式声明 implements。

```go
type Notifier interface {
    Send(message string) error
}

type ConsoleNotifier struct{}

func (ConsoleNotifier) Send(message string) error {
    fmt.Println(message)
    return nil
}
```

接口应该小而聚焦。通常由使用接口的一方定义，而不是为了“抽象”提前创建大量接口。

## 2. 依赖抽象与测试替身

```go
func NotifyAll(n Notifier, messages []string) error {
    for _, message := range messages {
        if err := n.Send(message); err != nil { return err }
    }
    return nil
}
```

业务逻辑依赖 Notifier，而不是 ConsoleNotifier。测试时可以传入内存实现，验证调用次数和错误处理，不必真的发出通知。

## 3. 接口值与 nil 陷阱

接口值可以理解为动态类型与动态值的组合。只有动态类型和值都为空时，接口才等于 nil。

```go
var p *ConsoleNotifier = nil
var n Notifier = p
fmt.Println(n == nil) // false：接口里已经有动态类型
```

因此，返回接口时要小心把 nil 指针装入接口。能返回具体类型和 error 时，不要为了统一而随意返回接口。

## 4. 类型断言与类型选择

类型断言用于取出接口中的具体动态类型；带 comma-ok 的形式不会在断言失败时 panic。类型 switch 适合少数需要按动态类型分支的边界代码，但不应替代正常的多态设计。

## 5. 组合优于继承

Go 通过结构体嵌入和接口组合复用行为。嵌入字段会提升部分字段和方法访问，但不会自动获得传统面向对象语言的子类关系。

## 练习

定义 Storage 接口，实现内存存储和文件存储；Service 只依赖 Storage。测试时使用内存实现，验证新增、查询和不存在记录的行为。

## 验收标准

能解释隐式接口实现、接口值的 nil 陷阱、接口应该由谁定义，并能设计一个小接口隔离外部依赖。
