# GMP、GC 与内存模型

> 本课面向已经掌握 Go 基础和并发编程的读者。我们从“goroutine 为什么能大量运行”开始，逐步理解 runtime 调度、G/M/P、抢占、垃圾回收、栈增长、堆分配、逃逸分析和内存可见性。这里重点建立正确的心智模型，不要求初学者背诵 runtime 源码细节。

## 1. 为什么需要理解 Go Runtime

Go 不仅提供语言语法，也提供运行时系统（runtime）。Runtime 负责协助程序完成：
- goroutine 调度。
- 栈管理和增长。
- 内存分配与垃圾回收。
- map/channel 等运行时支持。
- 定时器、网络轮询等能力。
- panic、defer 等运行时机制。

理解 runtime 可以帮助解释：为什么 goroutine 不是操作系统线程、为什么大量 goroutine 仍然有成本、为什么某些分配会导致 GC 压力，以及如何分析延迟和吞吐量。

## 2. G、M、P 分别是什么

经典 GMP 模型用于描述 Go 调度器的核心关系：

- **G（Goroutine）**：代表一个 Go 任务，包含执行状态、栈和调度信息。
- **M（Machine）**：代表操作系统线程，真正由 OS 调度到 CPU 上执行。
- **P（Processor）**：代表执行 Go 代码所需的逻辑处理器资源，持有本地运行队列和调度所需资源。

可以这样理解：G 是要做的工作，M 是执行工作的 OS 线程，P 是允许 M 执行 Go 代码所需的调度资源。

P 的数量通常受 GOMAXPROCS 控制。它表示同一时刻可以并行执行 Go 代码的逻辑处理器数量，不等同于系统 goroutine 数，也不必简单等于机器物理 CPU 数。

## 3. Goroutine 调度的大致过程

调用：

```go
go doWork()
```

runtime 创建或复用 goroutine 运行所需的结构，将其放入调度队列。某个持有 P 的 M 取出可运行 G，在 OS 线程上执行。

当 G 因 channel、锁、系统调用或网络等待而阻塞时，调度器可以让其他可运行 G 获得执行机会。具体调度策略和内部数据结构会随 Go 版本演进，不应把某个版本源码细节当作永久语言规范。

## 4. 本地队列、全局队列与 Work Stealing

调度器使用运行队列管理可运行 goroutine。为了减少全局锁竞争，P 有本地运行队列；同时还有全局队列用于协调工作。

当某个 P 缺少可运行任务时，调度器可能从其他 P 的队列“偷取”一部分任务，这种策略称为 Work Stealing。

这有助于负载均衡，但不意味着任务分布一定完全均匀。长时间 CPU 密集任务、阻塞调用和不均衡工作负载仍可能影响延迟。

## 5. GOMAXPROCS 与并行度

查看当前值：

```go
fmt.Println(runtime.GOMAXPROCS(0))
fmt.Println(runtime.NumCPU())
```

- NumCPU 返回当前进程可见的逻辑 CPU 数量。
- GOMAXPROCS 控制同时执行 Go 代码的 P 数量。

并发（concurrency）是任务在时间上交错推进；并行（parallelism）是多个任务在同一时刻运行。一个单核 CPU 也能通过调度实现并发，但不能在同一瞬间并行执行多个 CPU 指令流。

不要盲目把 GOMAXPROCS 设置成很大的值。应结合容器 CPU 配额、工作负载和 Go 版本评估。

## 6. 阻塞、系统调用与网络轮询

Goroutine 可能因为以下原因等待：
- channel 收发。
- Mutex 竞争。
- 网络 I/O。
- 定时器。
- 系统调用。
- 其他同步条件。

Go 网络库通常结合 runtime netpoller 管理网络等待，使 goroutine 不必长期占用一个 OS 线程空转等待。但文件 I/O 和某些 cgo/系统调用的行为可能不同。

所以“goroutine 很轻量”不等于“可以无限创建”。每个 goroutine 仍有栈、调度元数据、引用对象和潜在阻塞资源。

## 7. 抢占式调度与长时间运行任务

如果一个 goroutine 长时间占用 CPU 而不主动阻塞，其他 goroutine 仍需要获得执行机会。现代 Go runtime 支持异步抢占等机制，避免单个任务长期垄断执行资源。

不过抢占不代表 CPU 密集任务可以无限制运行。应把长任务拆成可控工作单元，避免无界队列，并通过 profile 验证调度延迟。

## 8. Go 内存管理：栈与堆

每个 goroutine 有自己的栈。Go goroutine 栈可以按需增长和收缩，不等同于固定大小的 OS 线程栈。

堆用于存放需要跨越当前栈帧生命周期的对象等数据。对象具体分配在栈还是堆由编译器逃逸分析等因素决定，而不是简单看变量是否使用了 new 或 &。

## 9. 逃逸分析是什么

编译器分析变量的引用是否可能在当前函数返回后仍被使用。如果变量的生命周期超出当前栈帧，或编译器无法证明它不会逃逸，就可能将其放到堆上。

查看信息：

```bash
go build -gcflags="-m" .
```

更详细：

```bash
go build -gcflags="-m=2" .
```

常见可能导致逃逸的情况：
- 返回局部变量的指针。
- 将局部变量放入长期存活的接口或闭包环境。
- 对象被存入全局变量或堆对象。
- 编译器无法证明引用不会逃逸。

这是编译器优化决策，具体结果可能随版本和代码变化。

## 10. 指针不等于堆分配

```go
func sum(values []int) int {
    total := 0
    for _, value := range values {
        total += value
    }
    return total
}
```

使用指针不意味着一定更快，使用值也不意味着一定复制大量内存。编译器会进行内联、逃逸分析和其他优化。应通过 benchmark、profile 和编译器输出验证，而不是依赖“指针快/值快”的口号。

## 11. 垃圾回收 GC

垃圾回收器负责识别不可达对象并回收其内存。Go 使用并发标记清扫等机制，目标是在吞吐量、内存占用和暂停时间之间取得平衡。

概念上可以理解为：
1. 从根对象开始追踪引用。
2. 标记可达对象。
3. 回收不可达对象占用的堆内存。
4. 在并发执行期间使用写屏障等机制维护正确性。

GC 并不会在每次函数返回时自动清空所有变量。只要对象仍被可达引用持有，它就不能被回收。

## 12. 常见内存问题

- **内存泄漏式保留**：对象本身可达，但业务已经不再需要它，例如全局 map 没有清理。
- **大对象保留**：小切片引用大数组，导致整个底层数组继续存活。
- **高分配率**：大量临时对象使 GC 频繁工作。
- **goroutine 泄漏**：阻塞的 goroutine 仍持有栈和引用对象。
- **缓存无界增长**：没有容量限制或淘汰策略。

Go 有 GC，不代表不需要管理对象生命周期。

## 13. 内存模型与同步

Go 内存模型定义并发读写何时能被其他 goroutine 观察到。不能假设一个 goroutine 写入变量后，另一个 goroutine 一定立刻看到新值。

使用 Mutex、Channel、WaitGroup、atomic 等同步原语建立正确的 happens-before 关系。不要通过 sleep 或“多跑几次没问题”来证明并发正确。

## 14. 实验：观察调度与内存

查看 runtime 指标：

```go
var stats runtime.MemStats
runtime.ReadMemStats(&stats)
fmt.Println("heap alloc:", stats.HeapAlloc)
fmt.Println("total alloc:", stats.TotalAlloc)
fmt.Println("num gc:", stats.NumGC)
```

这些值是采样时刻的运行时统计，不能单独作为性能结论。

可使用：
- `GODEBUG=gctrace=1` 观察 GC 日志。
- `go test -bench=. -benchmem` 观察分配次数和字节数。
- `go build -gcflags=-m=2` 观察逃逸分析。
- pprof 分析堆、CPU 和 goroutine。

## 15. 常见误区

- 把 G、M、P 理解成一一对应。
- 认为 goroutine 没有资源成本。
- 认为 GOMAXPROCS 就是 goroutine 最大数量。
- 认为变量使用 & 就一定逃逸到堆。
- 认为 Go 有 GC 就不会内存泄漏。
- 认为 GC 参数越激进程序越快。
- 只根据一段 benchmark 判断生产性能。

## 16. 练习与验收

基础：
1. 输出 NumCPU、GOMAXPROCS 和 NumGoroutine。
2. 创建不同数量的 goroutine，观察调度与资源变化。
3. 使用 gcflags 查看局部变量是否逃逸。

进阶：
1. 对比返回值与返回指针的 benchmark 和分配结果。
2. 编写一个会保留大量对象的 map，观察 HeapAlloc。
3. 修复一个 goroutine 泄漏，比较修复前后的 goroutine profile。

工程：
1. 对一个真实服务采集 CPU、heap 和 goroutine profile。
2. 结合 GODEBUG=gctrace=1 分析 GC 频率。
3. 写出优化前后数据，并解释优化是否改善目标指标。

验收：
- [ ] 能解释 G/M/P 的职责和关系。
- [ ] 能区分并发与并行。
- [ ] 能解释调度队列和 work stealing 的基本思想。
- [ ] 能说明 goroutine 阻塞和 netpoller 的作用。
- [ ] 能解释栈、堆和逃逸分析。
- [ ] 能使用 gcflags 查看逃逸信息。
- [ ] 能解释 GC 的可达性和常见内存保留问题。
- [ ] 能通过同步原语建立并发可见性。
