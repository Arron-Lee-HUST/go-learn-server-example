# 12 - Bounded Worker Pool

这个示例演示一个有限并发的任务池：

- worker 数量由调用方指定，不会为每个输入创建一个 goroutine。
- 使用 Context 取消生产者和 worker。
- 第一个任务错误会触发取消，并通过 errors.Is 保留错误语义。
- 结果携带原始索引，最终按输入顺序返回。
- 关闭 jobs 的责任属于生产者；results 在所有 worker 退出后才关闭。
- 调用方取消时，函数会等待 worker 退出后再返回。

在仓库根目录运行：

```bash
go test ./examples/12-worker-pool/...
go test -race ./examples/12-worker-pool/...
```

## 关键设计问题

1. 为什么 worker 数量不能简单等于输入长度？
2. 为什么 producer、worker 都要监听 Context？
3. 为什么不能由某个 worker 随意关闭 jobs？
4. 为什么要等 WaitGroup 完成后才能关闭 results？
5. 任务失败后为什么仍然要 drain results，直到所有 worker 退出？
6. 结果为什么需要 index，而不是假设并发完成顺序等于输入顺序？

## 独立扩展

- 把平方操作抽象成可注入的任务函数。
- 增加任务级超时，并区分任务超时与整个批次取消。
- 为任务增加 ID 和结构化错误。
- 增加最大队列长度，比较无缓冲与有缓冲 channel 的背压行为。
- 使用 benchmark 比较串行执行与不同 worker 数量下的吞吐量。

注意：worker pool 解决的是并发数量和生命周期管理，不会自动让 CPU 密集任务更快。worker 数量需要通过实际负载和基准测试确定。
