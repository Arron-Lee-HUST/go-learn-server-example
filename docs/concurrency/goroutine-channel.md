# Goroutine、Channel 与 Select

## 1. Goroutine 是什么

Goroutine 是由 Go runtime 调度的轻量级执行单元。启动成本通常低于操作系统线程，但它不是“免费”的：每个 goroutine 仍消耗栈空间、调度资源和可能持有的对象。

```go
go func() {
    fmt.Println("running concurrently")
}()
```

启动后必须设计生命周期：谁负责停止它？主流程如何等待它？如果下游不再接收结果，它会不会永久阻塞？

## 2. Channel 通信

无缓冲 channel 的发送和接收需要 rendezvous；有缓冲 channel 可以暂存指定数量的数据。channel 的方向可以写在函数签名中，表达只发送或只接收。

```go
func worker(jobs <-chan int, results chan<- int) {
    for job := range jobs {
        results <- job * 2
    }
}
```

关闭 channel 表示不会再发送新值。通常由发送方关闭；接收方可以用 `value, ok := <-ch` 判断是否关闭。不要关闭一个仍可能被其他 goroutine 写入的 channel。

## 3. Select

select 等待多个 channel 操作中任意一个可执行的分支：

```go
select {
case result := <-results:
    fmt.Println(result)
case <-ctx.Done():
    return ctx.Err()
}
```

没有分支就绪时 select 阻塞；加入 default 后会立即执行 default，因此可能形成忙循环。

## 4. Worker Pool 的基本结构

1. 创建有限数量 worker。
2. 通过 jobs channel 分发任务。
3. worker 处理任务并发送结果。
4. 所有任务发送完毕后关闭 jobs。
5. 等待 worker 退出，再关闭 results 或结束消费。

限制并发数可以保护数据库、下游 API 和本机资源。生产代码还需要处理取消、超时、错误传播和背压。

## 5. 常见问题

- Goroutine 泄漏：阻塞发送/接收永远无法完成。
- 死锁：所有 goroutine 都在等待彼此。
- 忘记关闭 channel：range 接收方永远等不到结束。
- 多处关闭同一 channel：可能 panic。
- 共享变量竞争：需要 channel 传递所有权，或用锁/原子操作保护。

## 练习与验收

实现一个并发任务收集器：输入一组整数，最多同时运行 3 个 worker，输出平方结果；支持 context 取消。使用 race detector 检查，并解释所有 channel 的关闭责任和 goroutine 的退出路径。
