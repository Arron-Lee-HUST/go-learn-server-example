# TCP、WebSocket 与 RPC

## TCP / UDP
TCP 提供可靠、有序字节流；UDP 提供数据报，不保证送达和顺序。TCP 是字节流协议，应用层需要自行定义消息边界。

## WebSocket
WebSocket 在 HTTP 握手后建立全双工通信，适合实时双向消息。要考虑心跳、断线重连、鉴权和消息大小限制。

## RPC
RPC 将远程调用抽象成方法调用。gRPC 常使用 Protocol Buffers 定义服务契约，并通过 HTTP/2 传输。

## 练习与验收
编写 TCP echo 服务并实现客户端；解释 TCP 粘包/拆包及长度前缀或分隔符协议。