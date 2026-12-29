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


## 10. 完整工程实验：有界 Worker Pool

课程配套项目：[examples/12-worker-pool](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/12-worker-pool)。

在仓库根目录执行：

```bash
go test ./examples/12-worker-pool/...
go test -race ./examples/12-worker-pool/...
```

这个实现不仅演示“启动几个 goroutine”，还明确处理了任务池的生命周期：

- **有界并发**：worker 数量由参数决定，输入再多也不会为每个任务创建一个 goroutine。
- **背压**：jobs 和 results 使用无缓冲 channel，生产者与消费者必须协作推进。
- **取消传播**：生产者和 worker 都监听 Context；调用方取消后，不会继续无限发送任务。
- **错误传播**：输入非法或结果溢出会返回可通过 `errors.Is` 判断的错误，并触发任务池取消。
- **关闭顺序**：生产者负责关闭 jobs；协调 goroutine 等待所有 worker 退出后关闭 results。
- **结果顺序**：每个结果携带输入索引，消费者按原位置写入，不能假设并发完成顺序与输入顺序一致。
- **退出保证**：主流程持续接收 results，直到 worker 全部结束，再统一返回；不能遇到第一个错误就直接离开并遗留阻塞发送者。

### 10.1 按调用链阅读

1. 从 `SquareAll` 入口看参数校验与派生 Context。
2. 阅读 worker 闭包，标记每个阻塞点及其退出分支。
3. 阅读 producer，解释取消时为什么能停止提交剩余任务。
4. 阅读 WaitGroup 协调代码，解释 results 由谁关闭、何时关闭。
5. 阅读结果收集循环，说明为什么错误后仍要继续接收，直到 channel 关闭。

### 10.2 独立改造任务

- 将平方函数抽成可注入函数，让测试能构造慢任务和指定失败。
- 增加任务级 deadline，并区分单个任务超时与整批任务取消。
- 增加有界缓冲队列，测量队列容量对吞吐量和内存的影响。
- 设计“部分成功”返回策略：哪些任务成功、哪些失败，如何表达结果。
- 用 benchmark 比较串行、1/2/4/8 worker 的吞吐量，不能预设 worker 越多越快。

**验收标准：** 能画出 producer → jobs → workers → results → collector 的数据流；能指出每个 channel 的唯一关闭责任；能证明正常、任务失败和外部取消三条路径都会等待 worker 退出；能解释任务池如何限制并发和形成背压。
