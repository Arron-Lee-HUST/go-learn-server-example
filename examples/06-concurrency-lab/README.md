# 并发故障实验

从仓库根目录运行：

```bash
go run ./examples/06-concurrency-lab -mode safe
go run -race ./examples/06-concurrency-lab -mode race
go run ./examples/06-concurrency-lab -mode cancel
go run ./examples/06-concurrency-lab -mode deadlock
go test -race ./examples/06-concurrency-lab/...
```

| 模式 | 预期现象 | 观察重点 |
|---|---|---|
| safe | 输出 80000 | Mutex 保护整个读改写过程 |
| race | race detector 报告冲突读写栈 | `count++` 不是原子操作 |
| cancel | worker 收到取消信号并退出 | 取消信号必须传到阻塞点，主流程等待退出 |
| deadlock | 运行时报告所有 goroutine 阻塞 | 无缓冲 channel 发送必须有接收方 |

`race` 和 `deadlock` 是故意失败的实验，不要把它们作为 CI 成功命令。先观察，再修复，再运行安全版本。实验可能以非零退出码结束，这是预期行为。
