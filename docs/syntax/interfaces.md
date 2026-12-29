# 接口与组合：让代码依赖行为，而不是具体实现

接口是 Go 解耦代码的重要工具。本课从“业务代码不应该绑定某个供应商”开始理解接口，而不是只背定义。

## 1. 没有接口时的问题
如果通知业务直接创建 ConsoleNotifier，未来接入邮件或短信就必须修改业务函数。接口描述调用方需要的行为：

~~~go
type Notifier interface {
    Send(message string) error
}
~~~

任何拥有同样方法签名的类型都会自动满足接口，不需要显式声明 implements。

## 2. 实现接口并调用
~~~go
type ConsoleNotifier struct{}

func (ConsoleNotifier) Send(message string) error {
    fmt.Println("通知：", message)
    return nil
}

func NotifyWelcome(n Notifier, user string) error {
    return n.Send("欢迎你，" + user)
}
~~~

NotifyWelcome 不关心消息最终写到控制台、邮件系统还是测试记录器，只依赖 Send 行为。

## 3. 接口由谁定义
通常由使用方定义接口，只声明自己真正需要的方法。不要把一个大型实现类型的所有方法搬进接口，也不要为每个结构体都创建同名接口。小接口更容易实现，也更容易测试。标准库 io.Reader 只要求 Read 方法，是典型例子。

## 4. 使用测试替身隔离依赖
~~~go
type FakeNotifier struct {
    Messages []string
    Err error
}

func (f *FakeNotifier) Send(message string) error {
    f.Messages = append(f.Messages, message)
    return f.Err
}
~~~

测试时传入 FakeNotifier，可以检查消息内容，也可以模拟依赖失败。Fake 是可工作的简化实现；Stub 返回预设结果；Mock 通常还会验证交互行为。优先使用简单 fake，不要为了 mock 把代码切成大量无意义接口。

## 5. 接口值与 nil 陷阱
接口值可以理解为动态类型和动态值的组合。只有两部分都为空时，接口才等于 nil：

~~~go
var p *ConsoleNotifier = nil
var n Notifier = p
fmt.Println(n == nil) // false
~~~

n 已经携带动态类型 *ConsoleNotifier，因此不等于 nil。常见错误是函数返回 nil 具体指针，再隐式转换为 error 接口，导致调用方判断 err != nil 得到 true。通常应直接返回真正的 nil，而不是把 nil 指针装入接口。

## 6. 类型断言与类型 switch
~~~go
var value any = "hello"
text, ok := value.(string)
if ok {
    fmt.Println(strings.ToUpper(text))
}
~~~

comma-ok 形式在断言失败时不会 panic。类型 switch 适合少数确实需要区分动态类型的边界代码。如果业务逻辑大量依赖断言，说明接口边界或数据模型可能需要重新设计。

## 7. 接口组合与结构体嵌入
~~~go
type Reader interface { Read([]byte) (int, error) }
type Closer interface { Close() error }
type ReadCloser interface {
    Reader
    Closer
}
~~~

接口组合描述需要哪些行为；结构体组合描述由哪些数据或组件构成。二者不要混为一谈。

## 8. 实战：Storage 抽象
1. 定义 Storage 接口，提供 Save(key, value) 和 Load(key)。
2. 实现 MemoryStorage，使用 map 保存数据。
3. 实现 Service，构造函数接收 Storage。
4. 使用内存实现测试新增、查询、覆盖写入和键不存在。
5. 再实现 FileStorage，处理文件不存在、JSON 损坏和权限错误。
6. 不修改 Service，替换底层实现并重新运行测试。

## 常见误区
- 接口不需要显式声明实现关系。
- nil interface 与装有 nil 指针的 interface 不相等。
- 接口值不是具体对象本身，而是动态类型和值。
- 不要把类型断言当作常规业务分支工具。

## 验收
能定义一个小接口，编写两个不同实现，让业务代码只依赖接口；能解释 nil 陷阱，并使用测试替身覆盖成功与失败场景。