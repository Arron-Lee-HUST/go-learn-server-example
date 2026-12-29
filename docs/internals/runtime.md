# Go Runtime：GMP、GC、内存分配与可观测实验

本课面向已掌握 Go 基础和并发的读者。目标不是背 runtime 源码，而是建立可验证的模型：goroutine 如何被调度、对象为什么分配到堆、GC 为什么运行，以及怎样通过工具验证猜想。

## 学习目标与先修知识
先掌握 goroutine、channel、mutex、slice、指针和 benchmark。完成后能够解释 G/M/P、并发与并行、栈堆、逃逸分析、GC 可达性，并能运行小实验收集数据。

## 1. Runtime 负责什么
Go runtime 协助管理 goroutine 调度、栈、内存分配、垃圾回收、channel/map 运行时支持、定时器、网络轮询和 panic/defer 等机制。它是 Go 程序运行时的一部分，不等同于操作系统内核。

## 2. GMP：工作、执行线程与调度资源
- G（Goroutine）：一个可调度的 Go 任务，包含栈和调度状态。
- M（Machine）：操作系统线程，真正执行机器指令。
- P（Processor）：执行 Go 代码所需的逻辑处理器资源，持有本地运行队列等调度资源。

直观理解：G 是工作，M 是工人线程，P 是允许工人执行 Go 任务的调度资源。G、M、P 并非一一对应。P 的数量通常受 GOMAXPROCS 控制，它不是 goroutine 数量。

## 3. 并发与并行
并发表示多个任务在时间上交错推进；并行表示多个任务同一时刻运行。单核 CPU 也能并发执行多个 goroutine，但不能在同一时刻并行执行多个 CPU 指令流。

运行下面程序，比较 NumCPU、GOMAXPROCS 和 goroutine 数：

~~~go
package main

import (
    "fmt"
    "runtime"
)

func main() {
    fmt.Println("logical CPUs:", runtime.NumCPU())
    fmt.Println("GOMAXPROCS:", runtime.GOMAXPROCS(0))
    fmt.Println("goroutines:", runtime.NumGoroutine())
}
~~~

GOMAXPROCS 控制同时执行 Go 代码的 P 数量。容器配额、Go 版本和部署环境都会影响合理配置，不要盲目设置为固定数字。

## 4. 调度队列与 Work Stealing
每个 P 有本地运行队列，也有全局队列协调任务。当某个 P 缺少工作时，调度器可能从其他 P 的队列偷取部分任务，这称为 Work Stealing。它帮助平衡负载，但不保证所有任务耗时相同，也无法消除长时间 CPU 密集任务造成的延迟。

G 因 channel、锁、网络等待等阻塞时，调度器可以安排其他可运行 G。网络库通常结合 netpoller 管理网络等待；文件 I/O、cgo 和某些系统调用的行为可能不同。

## 5. 抢占与 goroutine 成本
现代 Go 支持异步抢占等机制，避免单个 goroutine 长期垄断执行资源。抢占不代表 goroutine 没有成本：每个 goroutine 仍有栈、调度元数据、引用对象和潜在阻塞资源。无界创建 goroutine 仍可能耗尽内存或连接。

## 6. 栈、堆与逃逸分析
每个 goroutine 有自己的可增长栈。堆用于存放生命周期超出当前栈帧等对象。变量是否分配到堆由编译器逃逸分析等因素决定，不是简单看是否使用 new 或 &。

查看编译器提示：

~~~bash
go build -gcflags="-m=2" .
~~~

返回局部变量指针、把对象放入长期存活结构、闭包捕获变量等情况可能影响逃逸，但具体结果与编译器版本和上下文有关。逃逸到堆不自动是 bug；应结合分配 profile 判断是否值得优化。

## 7. 实验：对比分配行为
~~~go
package main

type Small struct {
    A, B, C int
}

func byValue() Small {
    return Small{A: 1, B: 2, C: 3}
}

func byPointer() *Small {
    value := Small{A: 1, B: 2, C: 3}
    return &value
}

func main() {
    _ = byValue()
    _ = byPointer()
}
~~~

运行 go build -gcflags="-m=2" .，观察编译器如何判断。然后为两个函数写 benchmark，使用 go test -bench=. -benchmem 测量。注意编译器可能内联或消除无用计算，基准测试要确保结果确实被使用，不能只凭函数签名推断分配。

## 8. GC 与可达性
垃圾回收器回收不可达对象。概念上包括从根对象追踪引用、标记可达对象、回收不可达对象，并通过写屏障等机制维护并发标记期间的正确性。对象只要仍被全局 map、缓存、闭包或 goroutine 栈引用，就仍然可达。

常见问题：
- map 无界增长导致对象一直被保留。
- 小 slice 引用大数组，导致大数组无法回收。
- goroutine 泄漏持有大量对象。
- 临时对象分配率过高，增加 GC 工作。
- 缓存没有 TTL、容量上限或淘汰策略。

Go 有 GC 不代表不会出现内存泄漏式保留。

## 9. 观察 GC 与内存统计
~~~go
var stats runtime.MemStats
runtime.ReadMemStats(&stats)
fmt.Println("HeapAlloc:", stats.HeapAlloc)
fmt.Println("TotalAlloc:", stats.TotalAlloc)
fmt.Println("NumGC:", stats.NumGC)
~~~

这些值是采样时刻的统计，不应单独作为性能结论。还可使用 GODEBUG=gctrace=1 go run . 观察 GC 日志。不要在没有测量的情况下盲目调整 GOGC 或内存限制。

## 10. 内存模型与同步
并发读写的可见性由 Go 内存模型定义。不能假设一个 goroutine 写变量后，另一个 goroutine 一定立即看到。使用 Mutex、Channel、WaitGroup、atomic 等同步原语建立 happens-before 关系。Sleep 和“多跑几次没出错”不能证明并发正确。

## 11. 从问题到工具：如何选 profile
- CPU profile：定位 CPU 时间主要花在哪里。
- Heap profile：区分累计分配与当前保留对象。
- Goroutine profile：观察 goroutine 堆栈和阻塞位置。
- Mutex/Block profile：观察锁竞争和阻塞。
- Execution Trace：观察调度、阻塞、网络等待和 GC 的时间线。

下一课 pprof 会逐项练习采集和分析。

## 12. 常见误区
- 把 G、M、P 理解成一一对应。
- 认为 GOMAXPROCS 是 goroutine 最大数量。
- 认为使用指针必然堆分配。
- 认为 GC 会自动清除所有业务不再需要但仍被引用的对象。
- 认为 goroutine 没有资源成本。
- 只看一次 benchmark 就判断优化有效。

## 分级实验与验收
基础：输出 NumCPU、GOMAXPROCS、NumGoroutine；解释并发与并行。

进阶：运行逃逸分析；对比值和指针版本 benchmark；创建一个无界 map，观察 HeapAlloc 变化。

独立编码：构造一个 goroutine 泄漏案例，使用 goroutine profile 找到阻塞位置，修复后再次采集，并写下修复前后的证据。

验收：能解释 G/M/P、work stealing、netpoller、栈堆、逃逸和 GC 可达性；能用编译器输出、benchmark、gctrace 或 profile 验证自己的解释。

## 13. 仓库实验：观察编译器、GC 与运行时

配套程序位于 [examples/08-runtime-lab](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/08-runtime-lab)。

先观察逃逸分析：

```bash
go build -gcflags="-m=2" ./examples/08-runtime-lab
```

启动 pprof 管理端点：

```bash
go run ./examples/08-runtime-lab
```

另开终端：

```bash
go tool pprof http://127.0.0.1:6060/debug/pprof/heap
go tool pprof http://127.0.0.1:6060/debug/pprof/profile?seconds=15
curl http://127.0.0.1:6060/debug/pprof/goroutine?debug=2
```

再使用 `GODEBUG=gctrace=1 go run ./examples/08-runtime-lab` 观察 GC 日志。程序默认只监听 loopback 地址，退出时通过 signal context 触发 HTTP Server 优雅关闭。

实验记录至少包含：Go 版本、逃逸分析中的关键行、Heap profile 的 alloc_space/inuse_space 观察、goroutine 数量，以及你对结果的解释。注意：当前程序是观测入口，不会自动制造高负载；需要分析分配热点时，应在独立压测程序或后续负载实验中提供稳定工作负载。
