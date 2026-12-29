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

## 9. 第一个 pprof HTTP 端点
在本地诊断程序中导入 net/http/pprof，并启动独立管理端口。不要把未经保护的 pprof 暴露到公网：

~~~go
import (
    "log"
    "net/http"
    _ "net/http/pprof"
)

func main() {
    go func() {
        log.Println(http.ListenAndServe("127.0.0.1:6060", nil))
    }()
    runWorkload()
}
~~~

运行后可使用 go tool pprof http://127.0.0.1:6060/debug/pprof/profile?seconds=30 采集 CPU profile；heap、goroutine 等 profile 也可从对应端点获取。生产环境应绑定内网或独立管理网，并加访问控制。

## 10. 用 benchmark 采集文件
~~~bash
go test -bench=BuildReport -benchmem -cpuprofile cpu.out
go tool pprof cpu.out
~~~

在 pprof 交互界面中：
- top：查看累计采样热点。
- list FunctionName：查看函数源码附近的热点行。
- web：生成调用图（需要本机图形工具支持）。
- 累计时间和自身时间不同，不能只看函数名排序。

## 11. Heap profile 的两个重要视角
alloc_space 关注采样周期内累计分配了多少内存；inuse_space 关注采样时仍保留多少内存。前者高可能代表分配频繁，后者高可能代表对象长期存活。两者都需要结合业务流量和采样时机解释。

## 12. Trace 与 pprof 的区别
pprof 更适合回答“CPU 花在哪里”“哪些对象占内存”；trace 更适合回答“goroutine 为什么等待”“调度和阻塞发生在什么时间”。可用 go test -trace trace.out，再运行 go tool trace trace.out 查看时间线。

## 13. 优化报告模板
每次性能优化必须记录：
1. 目标指标和当前基线。
2. 机器、Go 版本、输入规模和并发数。
3. 使用的 profile 类型和关键证据。
4. 优化假设及实际代码改动。
5. 优化后重复测量结果。
6. 正确性测试、race detector 和可维护性影响。

验收：能独立采集 CPU 和 heap profile，解释 top/list 的信息，区分 alloc_space 与 inuse_space，使用 trace 定位阻塞，并提交一份有证据的优化报告。


## 14. 可运行 pprof 实验入口

运行仓库中的 [examples/08-runtime-lab](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/08-runtime-lab)，即可在本地启动标准库 pprof 端点：

```bash
go run ./examples/08-runtime-lab
go tool pprof http://127.0.0.1:6060/debug/pprof/heap
go tool pprof http://127.0.0.1:6060/debug/pprof/profile?seconds=15
curl http://127.0.0.1:6060/debug/pprof/goroutine?debug=2
```

先执行 `go build -gcflags="-m=2" ./examples/08-runtime-lab` 保存逃逸分析输出，再启动服务采集 profile。进入 pprof 后执行 `top`、`list main.main`，并比较 heap 的 alloc_space 与 inuse_space。不要把没有负载时采集到的空 profile 当作性能结论；必须先说明采样期间程序实际做了什么。
