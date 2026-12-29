# TCP、UDP、WebSocket 与 RPC

本课从网络通信的基本模型出发，理解不同协议提供什么保证，以及 Go 程序需要自己负责什么。

## 1. 网络程序的共同结构
通信通常包含客户端、服务端、传输协议和应用层消息格式。传输层负责把数据送到对端；应用层定义这些字节代表什么。双方还必须约定消息边界、编码方式、错误语义和超时策略。

## 2. TCP：可靠、有序的字节流
TCP 提供可靠、有序的字节流，但不保留应用写入时的消息边界。客户端连续 Write 两次，服务端可能一次 Read 读到两条消息，也可能分多次读到一条消息。这就是粘包/拆包，本质是应用层没有定义消息边界。

常见解决方案：
- 固定长度：每条消息长度固定，简单但浪费空间。
- 分隔符：例如每条消息以换行结束；需处理转义和超长输入。
- 长度前缀：先发送固定长度头部，再发送指定字节数的消息，适合通用二进制协议。

## 3. 从零实现 TCP Echo
服务端核心流程：
~~~go
listener, err := net.Listen("tcp", ":9000")
if err != nil { log.Fatal(err) }
defer listener.Close()

for {
    conn, err := listener.Accept()
    if err != nil { log.Println(err); continue }
    go func(c net.Conn) {
        defer c.Close()
        _, _ = io.Copy(c, c)
    }(conn)
}
~~~

客户端可用 net.Dial 建立连接并读写。运行服务端后，另开终端使用 nc localhost 9000 测试。生产服务还要处理并发连接上限、读写 deadline、优雅关闭和错误日志。

## 4. UDP：数据报模型
UDP 保留数据报边界，但不保证送达、顺序或去重。适合实时性优先、应用能容忍丢包或自行实现可靠机制的场景。不要因为 UDP 更快就默认选择它；需要结合可靠性和时延要求。

## 5. WebSocket：全双工消息
WebSocket 通过 HTTP 握手升级连接，建立后双方都可以主动发送消息。适合聊天、实时通知和协作状态。工程上还需要心跳、断线检测、重连退避、鉴权、消息大小限制、慢客户端背压和连接清理。

## 6. RPC 与 gRPC
RPC 将远程服务调用抽象成方法调用。gRPC 通常使用 Protocol Buffers 定义服务和消息，并通过 HTTP/2 传输。相比 REST/JSON，它有强类型契约、代码生成和流式通信等优势；代价是工具链和调试方式更复杂。

无论 REST 还是 RPC，都要把网络失败视为常态：超时、取消、重试、幂等和错误码是接口设计的一部分。

## 7. 超时、重试与幂等
连接超时限制建立连接时间；读写 deadline 限制网络操作持续时间；请求超时限制整个业务时间预算。只对可恢复错误重试，并使用退避和抖动。写操作必须考虑幂等：同一请求重复执行不能产生额外副作用。不要无限重试，避免故障时放大流量。

## 8. 实验路线
1. 实现 TCP Echo server/client。
2. 连续发送多条消息，观察 Read 与 Write 次数并不一一对应。
3. 实现换行分隔协议，使用 bufio.Reader 读取完整行。
4. 为连接设置 deadline，模拟客户端不发送完整消息。
5. 尝试长度前缀协议，并测试超大长度字段。
6. 对比 UDP 数据报与 TCP 字节流的行为。

验收：能解释 TCP 为什么没有消息边界、实现一种 framing 协议、为连接添加超时，并说明重试与幂等的关系。

## 9. TCP 消息边界实验：换行分隔协议

TCP 是字节流，不保留一次 Write 对应一次 Read 的边界。新手最容易犯的错误是把 Read 的一次返回当作一条完整消息。先用换行符定义消息边界：

~~~go
conn, err := net.Dial("tcp", "127.0.0.1:9000")
if err != nil {
    return err
}
defer conn.Close()

if _, err := io.WriteString(conn, "first message\nsecond message\n"); err != nil {
    return err
}
reader := bufio.NewReader(conn)
line, err := reader.ReadString('\n')
if err != nil {
    return err
}
fmt.Print(line)
~~~

服务端应使用 bufio.Reader.ReadString('\n') 或 Scanner 按行读取。真实协议必须限制单条消息最大长度，避免客户端永远不发换行导致缓冲区无限增长。

## 10. 长度前缀协议的基本思路
二进制协议常用固定宽度头部表示后续 payload 长度。接收方先 io.ReadFull 读取头部，再校验长度上限，最后读取完整 payload：

~~~go
var header [4]byte
if _, err := io.ReadFull(conn, header[:]); err != nil {
    return err
}
size := binary.BigEndian.Uint32(header[:])
if size > 1<<20 {
    return errors.New("message too large")
}
payload := make([]byte, size)
if _, err := io.ReadFull(conn, payload); err != nil {
    return err
}
~~~

发送方必须使用相同字节序和长度单位。不要在分配内存前相信远端传来的长度；必须先做上限校验。

## 11. UDP 与 TCP 的选择
TCP 提供可靠、有序字节流，但需要应用层 framing；UDP 保留数据报边界，但可能丢包、乱序或重复。选择时先问业务能否容忍丢失、是否需要顺序、是否能自行处理重传和拥塞，而不是只比较性能。

## 12. WebSocket 连接生命周期
WebSocket 建立后双方都能主动发消息。除了消息读写，还必须设计：
- Ping/Pong 心跳和失活连接清理。
- 客户端断线重连及退避。
- 消息最大长度和速率限制。
- 慢客户端的背压策略。
- 连接关闭时清理订阅和 goroutine。
- 身份认证和每条消息的权限校验。

不要为每个客户端创建无界发送队列；队列满时要有明确丢弃、断开或降级策略。

## 13. RPC/gRPC 的契约思维
RPC 把远程服务调用表示成方法，但网络错误仍然存在。gRPC 常用 Protocol Buffers 定义请求、响应和服务，再生成客户端与服务端代码。需要理解 deadline、取消、状态码、重试策略和流式调用。不要把 RPC 调用当作本地函数：它可能超时，也可能执行成功但响应丢失。

## 14. 分步实验与验收
基础：写 TCP Echo 服务端和客户端，给每个连接设置 deadline。

进阶：实现换行协议，连续发送多条消息；再实现长度前缀协议，并测试 0 字节、最大长度、超过上限和半包读取。

工程：为客户端增加 context deadline 和有限重试；为写操作设计幂等请求 ID；模拟客户端突然断开，确认服务端能清理连接。

验收：能解释粘包拆包不是 TCP 传输错误，而是应用层消息边界问题；能实现一种 framing；能设置超时、限制消息大小，并说明 WebSocket 与 gRPC 的连接/调用生命周期。


## 15. 仓库实验：半包、超时和长度前缀

本课配套代码：[examples/07-network-framing](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/07-network-framing)。

```bash
go run ./examples/07-network-framing
go test -v ./examples/07-network-framing/...
```

请重点阅读 `frame.go` 和 `frame_test.go`：

- `WriteFrame` 将 4 字节 big-endian 长度头与 payload 写出，并处理短写。
- `ReadFrame` 使用 `io.ReadFull`，不能假定一次 Read 就能读满。
- 在分配 payload 之前先校验长度上限，防止恶意长度字段触发巨量内存分配。
- 测试通过 `net.Pipe` 逐字节发送数据，稳定复现碎片化读取，而不是依赖真实网络“碰巧”出现半包。
- 测试覆盖超长帧、截断 payload 和非法长度上限。

继续挑战：把 `net.Pipe` 换成真实 TCP Listener；对连接设置读写 deadline；再实现客户端 context 超时后关闭连接的逻辑。验收时提交一条成功帧、一条超限帧和一条超时/截断帧的测试证据。
