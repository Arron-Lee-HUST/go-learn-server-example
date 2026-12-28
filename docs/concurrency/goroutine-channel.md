# Goroutine、Channel 与 Select

## Goroutine
Goroutine 是由 Go 运行时调度的轻量级并发执行单元。启动 goroutine 后要设计好它何时结束，避免泄漏。

## Channel
Channel 用于 goroutine 间通信。无缓冲 channel 同步发送和接收；有缓冲 channel 可暂存指定数量的元素。

```go
ch := make(chan int)
go func() { ch <- 42 }()
value := <-ch
fmt.Println(value)
```

## Select
`select` 同时等待多个 channel 操作；可使用 `default` 实现非阻塞分支。关闭 channel 后接收方可读到零值，建议由发送方负责关闭。

## 练习与验收
实现并发任务收集器，使用 WaitGroup 等待任务完成，并通过 channel 汇总结果；确保所有 goroutine 可退出。