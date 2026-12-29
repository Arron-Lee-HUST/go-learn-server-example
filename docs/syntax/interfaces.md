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

## 9. 跟做实验：从具体实现改成接口

先创建一个最小的通知程序。第一版只支持控制台输出：

~~~go
type ConsoleNotifier struct{}

func (ConsoleNotifier) Send(message string) error {
    fmt.Println(message)
    return nil
}

func Welcome(n ConsoleNotifier, name string) error {
    return n.Send("欢迎 " + name)
}
~~~

运行成功后，思考：如果下一周要接入邮件通知，是否必须修改 Welcome？把 Welcome 的参数改成 Notifier：

~~~go
func Welcome(n Notifier, name string) error {
    return n.Send("欢迎 " + name)
}
~~~

然后实现 EmailNotifier。只要它实现 Send(string) error，就能传入 Welcome，不需要写 implements。

## 10. 编写 fake 测试依赖
~~~go
type FakeNotifier struct {
    Sent []string
    Err  error
}

func (f *FakeNotifier) Send(message string) error {
    f.Sent = append(f.Sent, message)
    return f.Err
}

func TestWelcome(t *testing.T) {
    fake := &FakeNotifier{}
    if err := Welcome(fake, "小明"); err != nil {
        t.Fatal(err)
    }
    if len(fake.Sent) != 1 || fake.Sent[0] != "欢迎 小明" {
        t.Fatalf("unexpected messages: %#v", fake.Sent)
    }
}
~~~

如果测试需要模拟失败，创建 FakeNotifier{Err: errors.New("offline")}，验证 Welcome 会把错误返回。这样不需要真的连接邮件服务器。

## 11. 接口设计检查表
设计接口前先回答：
1. 谁是调用方？接口应由需要行为的一方定义。
2. 调用方真正需要几个方法？越小越容易替换。
3. 是否有两个以上真实实现，或测试确实需要替身？
4. 这个接口是否只是把一个结构体的所有方法复制了一遍？
5. 是否能通过组合现有小接口表达需求？

不要为每个 struct 自动创建同名接口。接口的价值在于隔离变化，不在于增加抽象层数。

## 12. 独立练习与验收
实现 Storage 接口，方法为 Save(key, value string) error 和 Load(key string) (string, error)。先做 MemoryStorage，再做 FileStorage；Service 只接收 Storage。为 key 不存在、覆盖写入、空 value 和文件读写失败编写测试。

最终把 MemoryStorage 替换为 FileStorage，Service 源码不应发生变化。能够解释为什么这说明依赖被隔离，才算完成本课。


---

## 13. 从接口调用链理解依赖倒置

接口不是为了让代码“看起来高级”。它解决的是：调用方只需要某种行为，却不应该绑定某个具体实现。

仓库中的任务管理 CLI 提供了真实例子：`storage.Store` 描述 Load/Save 能力，`storage.JSONStore` 实现它，而 `main` 通过接口变量组装实现。阅读 [examples/05-task-cli](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/05-task-cli)，运行：

```bash
go test ./examples/05-task-cli/...
```

追踪这条依赖链：

```text
main ──依赖──> storage.Store（行为契约）
                    ▲
                    │ 实现
             storage.JSONStore
```

这里接口由使用它的一方定义，而不是由实现方预先声明一份庞大的接口。若业务只需要 Load 和 Save，就不应要求实现者额外实现 Delete、ListAll、Close 等无关方法。

## 14. nil interface 的经典陷阱

接口值可以理解为“动态类型 + 动态值”。接口本身只有在动态类型和值都为空时才等于 nil：

```go
type MyError struct{}
func (*MyError) Error() string { return "my error" }

func bad() error {
    var pointer *MyError
    return pointer // 返回的 error 接口动态类型为 *MyError，接口本身不为 nil
}
```

因此调用方可能看到 `err != nil`，即使内部指针为空。避免从函数返回“装着 nil 指针的接口”；更好的做法是在没有错误时直接 `return nil`。

## 15. 接口设计练习的升级路线

1. 先写一个直接依赖 JSONStore 的服务。
2. 找出服务真正使用的行为，定义最小 Store 接口。
3. 写 MemoryStore fake，测试服务不依赖文件系统。
4. 将 JSONStore 换回去，确认业务服务代码无需修改。
5. 使用编译期断言检查实现：`var _ Store = JSONStore{}`。
6. 若接口只有一个实现且没有替换需求，重新评估是否真的需要接口。

验收：能够解释接口值、隐式实现、方法集、nil interface 和依赖倒置；能够指出本项目中接口由谁定义、由谁实现，以及它隔离了哪一种变化。
