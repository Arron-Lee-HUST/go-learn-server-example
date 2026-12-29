# Goroutine、Channel 与 Select：从并发实验到任务池

并发不是简单地在函数前加 go。真正的工程能力是控制任务数量、传递结果、处理失败、响应取消，并确保所有 goroutine 最终退出。

## 1. Goroutine 与程序生命周期
go f() 会启动 goroutine 并立即返回。主 goroutine 如果先结束，进程就退出，其他 goroutine 不会自动完成工作。

~~~go
func main() {
    go func() { fmt.Println("后台任务") }()
    time.Sleep(time.Second) // 仅用于演示，不推荐用 Sleep 做同步
}
~~~

正确同步通常使用 WaitGroup、channel 或 context，而不是猜测 Sleep 多久。

## 2. WaitGroup 等待任务完成
~~~go
var wg sync.WaitGroup
wg.Add(1)
go func() {
    defer wg.Done()
    fmt.Println("任务完成")
}()
wg.Wait()
~~~

Add 应在启动 goroutine 前完成；每个 Add 都必须有对应 Done。defer Done 可减少遗漏。

## 3. Channel 传递数据
无缓冲 channel 的发送和接收必须配对；有缓冲 channel 可以暂存元素，缓冲满后发送阻塞，缓冲空后接收阻塞。

~~~go
jobs := make(chan int, 2)
jobs <- 10
jobs <- 20
fmt.Println(<-jobs)
~~~

方向类型：
- <-chan T：只接收。
- chan<- T：只发送。
- chan T：双向。

~~~go
func worker(jobs <-chan int, results chan<- int) {
    for job := range jobs {
        results <- job * job
    }
}
~~~

## 4. close、range 与关闭责任
关闭 channel 表示发送方不会再发送。接收方仍可取出缓冲区已有数据，直到排空后 range 结束。通常由发送方关闭；接收方不要关闭仍有其他发送者的 channel。重复关闭或向已关闭 channel 发送都会 panic。

~~~go
ch := make(chan int, 2)
ch <- 1
ch <- 2
close(ch)
for value := range ch {
    fmt.Println(value)
}
~~~

没有明确需要时，不必关闭只用于单次通知的 channel。

## 5. Select、超时与取消
select 等待多个 channel 操作中任意一个可执行的分支：

~~~go
select {
case result := <-results:
    fmt.Println(result)
case <-ctx.Done():
    return ctx.Err()
}
~~~

select 的 default 会立即执行，在循环中滥用可能造成 CPU 空转。超时可以用 context.WithTimeout 表达请求级时间预算。

## 6. 完整任务池示例
下面的程序将整数平方，最多同时运行 3 个 worker：

~~~go
package main

import (
    "fmt"
    "sync"
)

func worker(id int, jobs <-chan int, results chan<- int, wg *sync.WaitGroup) {
    defer wg.Done()
    for job := range jobs {
        fmt.Printf("worker %d processing %d\\n", id, job)
        results <- job * job
    }
}

func main() {
    jobs := make(chan int)
    results := make(chan int)

    var wg sync.WaitGroup
    for id := 1; id <= 3; id++ {
        wg.Add(1)
        go worker(id, jobs, results, &wg)
    }

    go func() {
        for _, job := range []int{1, 2, 3, 4, 5} {
            jobs <- job
        }
        close(jobs)
        wg.Wait()
        close(results)
    }()

    for result := range results {
        fmt.Println("result:", result)
    }
}
~~~

执行顺序：main 创建 channel；启动固定数量 worker；发送方发送任务并关闭 jobs；worker 全部退出后关闭 results；main range 消费结果直到结束。把 worker 数改为 1 和 5，观察输出顺序变化。并发完成顺序不保证等于输入顺序。

## 7. 加入 Context 取消
真实任务池应把 context.Context 传给 worker。在接收任务和发送结果时使用 select 监听 ctx.Done。取消后发送方也必须能退出，否则可能因没人接收而阻塞。Context 应作为参数显式传递，不要存入长期存活结构体字段。

## 8. 常见问题与排查
- goroutine 泄漏：发送方等待没人接收，或接收方永远等不到数据。
- 死锁：所有 goroutine 都阻塞，运行时可能报告 all goroutines are asleep。
- 数据竞争：多个 goroutine 同时访问共享变量且至少一个在写。
- 关闭责任不清：多个发送者不知道谁负责关闭。
- 无限制启动 goroutine：任务堆积，耗尽内存或连接。

运行 go test -race ./... 检测数据竞争；必要时查看 goroutine profile。

## 分级练习
1. 入门：启动 5 个 goroutine，每个打印编号；用 WaitGroup 等待。
2. 进阶：用 buffered channel 传递整数并计算平方。
3. 独立实现：完成 3 worker 任务池，收集结果并处理错误。
4. 工程扩展：加入 context 取消、每个任务超时、最大队列长度和单测。

验收：画出任务流向图，说明每个 channel 谁发送、谁接收、谁关闭；证明成功和取消路径下所有 goroutine 都会退出。

## 9. 仓库实验：亲手制造竞争、死锁与取消

本课对应的可运行代码位于 [examples/06-concurrency-lab](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/06-concurrency-lab)。在仓库根目录执行：

```bash
go run ./examples/06-concurrency-lab -mode safe
go run -race ./examples/06-concurrency-lab -mode race
go run ./examples/06-concurrency-lab -mode cancel
go run ./examples/06-concurrency-lab -mode deadlock
go test -race ./examples/06-concurrency-lab/...
```

建议严格按顺序观察：

1. `safe` 应输出 80000。把 Mutex 的 Lock/Unlock 注释掉，再运行 race detector。
2. `race` 故意对共享整数执行无同步的 `count++`。阅读报告中的 goroutine 创建栈、冲突读写位置，不能只看最终计数值。
3. `cancel` 观察 worker 如何通过 `ctx.Done()` 退出，以及主 goroutine 如何等待它退出。
4. `deadlock` 故意向没有接收者的无缓冲 channel 发送，观察运行时堆栈。实验会以非零状态退出，这是预期结果。

**关键验收：** 不只要复现，还要能修复 race；为每个 goroutine 写出正常退出和取消退出条件；说明为什么 deadlock 实验不能放入常规成功型 CI。
