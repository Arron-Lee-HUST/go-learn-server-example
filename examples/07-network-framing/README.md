# TCP 长度前缀与半包实验

从仓库根目录运行：

```bash
go run ./examples/07-network-framing
go test -v ./examples/07-network-framing/...
```

协议格式为 4 字节 big-endian 长度头 + 指定长度的 payload。读取端必须使用 `io.ReadFull`，因为一次 Read 不保证拿到完整头部或消息体；必须先校验长度上限，再分配内存。

测试会逐字节写入一帧，主动制造碎片化读取；还会验证超长帧、截断 payload 和非法上限。真实 TCP 连接还应在读写前设置 deadline，并将连接关闭与 context 取消关联，避免永久阻塞。
