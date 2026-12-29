# pprof、trace 与性能优化：用数据定位问题

性能优化流程：建立基线、采集证据、定位瓶颈、提出假设、修改代码、重新测量。不要从“我觉得这里慢”直接跳到重写代码。

## 1. 建立可复现基线
准备稳定输入和可重复负载，记录 Go 版本、机器环境、并发数和数据规模。为核心函数写 Benchmark：

~~~go
func BenchmarkBuildReport(b *testing.B) {
    input := makeInput()
    b.ResetTimer()
    for i := 0; i < b.N; i++ {
        _ = BuildReport(input)
    }
}
~~~

运行 go test -bench=BuildReport -benchmem -count=5。观察多次结果，不要只看单次数字。

## 2. 理解基准指标
- ns/op：每次操作耗时。
- B/op：每次操作平均分配字节数。
- allocs/op：每次操作平均分配次数。

降低分配次数可能改善延迟和 GC 压力，但也可能让代码更难维护。优化目标应来自真实 SLO 和瓶颈，而不是追求某个指标越低越好。

## 3. CPU Profile
CPU profile 采样程序运行时消耗 CPU 的位置。可在 benchmark 中使用 -cpuprofile cpu.out，再通过 go tool pprof 查看 top、list 和火焰图。识别累计耗时高的函数，并沿调用链判断热点来自业务计算、序列化、锁竞争还是系统调用。

## 4. Heap Profile
Heap profile 分析内存分配和对象保留。注意区分 alloc_space（累计分配量）与 inuse_space（当前仍在使用的量）。高分配不一定意味着内存泄漏；对象长期被引用才可能造成持续保留。

## 5. Goroutine 与阻塞分析
goroutine profile 展示 goroutine 当前堆栈，可发现大量 goroutine 卡在 channel、网络读写或锁等待。结合 block profile 和 mutex profile 定位阻塞与锁竞争。排查时先确认采样开关和负载条件，再比较优化前后的 profile。

## 6. Execution Trace
go tool trace 展示 goroutine 调度、网络阻塞、系统调用和 GC 等事件时间线。它适合回答“为什么请求等待很久”“goroutine 是否长期得不到运行”等时间维度问题；pprof 更适合定位采样热点。

## 7. 逃逸分析
运行 go build -gcflags="-m" ./... 可查看编译器逃逸分析提示。逃逸到堆不自动等于 bug，也不应为了消除每条提示牺牲清晰度。结合 benchmark 和 profile 判断是否重要。

## 8. 实战：优化一个慢函数
1. 选定输入规模，编写正确性测试。
2. 编写 Benchmark 并记录基线。
3. 采集 CPU 与 heap profile。
4. 找到证据支持的热点。
5. 只改一个主要因素。
6. 重新运行测试、race detector 和 benchmark。
7. 比较耗时、分配和代码复杂度，记录结论。

验收：提交优化前后数据、profile 证据和变更说明；解释 CPU profile 与 trace 的区别、alloc_space 与 inuse_space 的区别，并说明为什么“看起来更快”的代码必须经过测量验证。