# 同步原语与并发安全

> 本课目标：理解多个 goroutine 同时访问数据时为什么会产生竞态，掌握 WaitGroup、Mutex、RWMutex、Once、Cond、atomic 和 race detector，并学会根据共享状态选择同步方案。

## 1. 并发为什么需要同步

并发程序中，多个 goroutine 可能同时执行。如果它们只读取不可变数据，通常不需要锁；如果多个 goroutine 同时修改同一份数据，或一个读取另一个正在修改的数据，就需要同步。

```go
var count int

func increment() {
    count++ // 不是一个不可分割的原子操作
}
```

count++ 通常包含读取、加一、写回多个步骤。两个 goroutine 可能同时读取旧值，最终只增加一次，这就是数据竞争可能导致的丢失更新。

**数据竞争（data race）** 指多个 goroutine 并发访问同一内存位置，至少一个是写操作，并且没有正确同步。数据竞争会导致未定义的程序逻辑结果，不能依赖某次运行恰好正确。

## 2. WaitGroup：等待一组任务结束

```go
var wg sync.WaitGroup

for i := 0; i < 3; i++ {
    wg.Add(1) // 在启动 goroutine 前增加计数
    go func(id int) {
        defer wg.Done()
        fmt.Println("worker", id)
    }(i)
}

wg.Wait()
fmt.Println("all workers finished")
```

- Add(n)：增加等待计数。
- Done()：计数减一，通常用 defer 保证执行。
- Wait()：阻塞，直到计数归零。

常见错误：在 goroutine 内部才 Add，主 goroutine 可能先执行 Wait 并看到计数为 0。应在启动任务前 Add。

WaitGroup 应在一组任务生命周期内使用，不要复制正在使用的 WaitGroup。

## 3. Mutex：互斥锁

```go
type Counter struct {
    mu    sync.Mutex
    value int
}

func (c *Counter) Inc() {
    c.mu.Lock()
    defer c.mu.Unlock()
    c.value++
}

func (c *Counter) Value() int {
    c.mu.Lock()
    defer c.mu.Unlock()
    return c.value
}
```

Lock 获得锁；如果锁已被其他 goroutine 持有，当前 goroutine 会等待。Unlock 释放锁。

使用原则：

- 保护共享状态的所有相关读写。
- 锁住尽可能小的临界区。
- Lock 后确保所有路径都会 Unlock，常用 defer。
- 不要在持锁期间做慢网络请求或等待用户输入。
- 不要复制包含 Mutex 的结构体。
- Mutex 不是可重入锁，同一个 goroutine 重复 Lock 可能死锁。

## 4. RWMutex：读写锁

当读操作很多、写操作较少时，可以考虑 RWMutex：

```go
type ConfigStore struct {
    mu sync.RWMutex
    values map[string]string
}

func (s *ConfigStore) Get(key string) (string, bool) {
    s.mu.RLock()
    defer s.mu.RUnlock()
    value, ok := s.values[key]
    return value, ok
}

func (s *ConfigStore) Set(key, value string) {
    s.mu.Lock()
    defer s.mu.Unlock()
    s.values[key] = value
}
```

多个读锁可以同时持有；写锁需要独占。RWMutex 并不一定比 Mutex 快，它有额外管理成本，而且写锁等待会影响后续读者。必须通过 benchmark 测量后再决定。

## 5. Once：只初始化一次

```go
var once sync.Once
var client *http.Client

func HTTPClient() *http.Client {
    once.Do(func() {
        client = &http.Client{Timeout: 5 * time.Second}
    })
    return client
}
```

Once 常用于延迟初始化。Do 中的函数只会被执行一次，即使多个 goroutine 同时调用也一样。Once 一旦完成就不会重置，因此不适合需要周期性重新加载的配置。

## 6. Cond：条件变量

Cond 用于等待某个条件成立。它通常与 Mutex 一起使用：

```go
mu := sync.Mutex{}
cond := sync.NewCond(&mu)
ready := false

go func() {
    mu.Lock()
    ready = true
    cond.Signal()
    mu.Unlock()
}()

mu.Lock()
for !ready {
    cond.Wait()
}
mu.Unlock()
```

Wait 会释放关联锁并挂起 goroutine，唤醒后重新获得锁。必须使用 for 循环重新检查条件，而不是 if，因为被唤醒不代表条件一定仍成立。

日常业务中，channel 往往更直观；Cond 适合需要等待复杂共享条件的场景。

## 7. atomic：原子操作

```go
type AtomicCounter struct {
    value atomic.Int64
}

func (c *AtomicCounter) Inc() {
    c.value.Add(1)
}

func (c *AtomicCounter) Value() int64 {
    return c.value.Load()
}
```

原子操作由运行时和 CPU 提供支持，适合简单独立状态，例如计数器、标志位和指针交换。

不要把多个原子变量当成一个整体事务。如果业务不变量涉及多个字段，需要 Mutex 或更高层的同步设计。

## 8. channel 与锁怎么选

- channel 适合 goroutine 之间传递任务和结果、协调生命周期。
- Mutex 适合保护共享数据结构。
- atomic 适合简单、独立的原子状态。
- WaitGroup 适合等待一组任务完成。
- Once 适合一次性初始化。

“不要通过共享内存通信，而要通过通信共享内存”是 Go 常见的设计建议，但不是要求任何共享数据都必须改成 channel。选择最简单、可读、可验证的方案。

## 9. 死锁与锁顺序

死锁是多个 goroutine 永久等待彼此释放资源。典型情况：

- 同一个 Mutex 被重复 Lock。
- goroutine 等待 channel 接收，但没有发送者。
- goroutine 等待 WaitGroup 归零，但某条路径漏掉 Done。
- 多把锁以不同顺序获取，形成循环等待。

如果需要同时获取两把锁，所有代码路径应遵守一致的锁顺序。复杂锁设计应优先考虑是否能重构为单一所有者 goroutine 或减少共享状态。

## 10. race detector

运行：

```bash
go test -race ./...
go run -race .
```

race detector 会在运行时检测执行过程中观察到的数据竞争。它不能证明程序绝对没有竞态：没有执行到的代码路径就无法检测。因此需要覆盖高并发场景和关键分支。

## 11. 一个并发安全计数器练习

分别实现：
1. 普通 int + Mutex。
2. atomic.Int64。
3. 对比两者在多个 goroutine 并发增加时的正确性与 benchmark。

测试思路：

```go
func TestCounterConcurrent(t *testing.T) {
    var counter Counter
    const workers = 100
    const loops = 1000

    var wg sync.WaitGroup
    for i := 0; i < workers; i++ {
        wg.Add(1)
        go func() {
            defer wg.Done()
            for j := 0; j < loops; j++ {
                counter.Inc()
            }
        }()
    }
    wg.Wait()

    if got, want := counter.Value(), workers*loops; got != want {
        t.Fatalf("got %d, want %d", got, want)
    }
}
```

## 12. 常见问题排查

- 程序卡住：查看 goroutine stack dump，检查锁、channel 和 WaitGroup。
- race detector 报告：根据读写栈定位共享变量，统一加锁或改为消息传递。
- 加了 RWMutex 反而变慢：读写比例、临界区长度和锁竞争可能不适合 RWMutex。
- WaitGroup 永远不结束：检查是否每个 Add 都有对应 Done，是否有提前 return。
- atomic 仍然出错：业务状态可能跨多个变量，单个字段原子化不能保证整体一致性。

## 13. 练习与验收

基础：实现并发计数器和并发安全 map。
进阶：实现一个固定大小 worker pool，支持关闭和等待任务完成。
工程：实现可取消的并发任务组，确保错误发生时其他任务能退出，并用 race detector 验证。

验收清单：
- [ ] 能解释 data race 和 lost update。
- [ ] 能正确使用 WaitGroup，理解 Add 应在启动 goroutine 前调用。
- [ ] 能使用 Mutex/RWMutex 保护共享状态。
- [ ] 能说明 Once、Cond 和 atomic 的适用场景。
- [ ] 能判断 channel 与锁的选择。
- [ ] 能识别常见死锁原因。
- [ ] 能使用 go test -race ./... 并分析报告。


## 9. 从数据竞争开始理解 Mutex
多个 goroutine 同时读写同一个变量，且没有同步关系时，程序存在 data race。下面的计数器是错误示例：

~~~go
var count int
var wg sync.WaitGroup
for i := 0; i < 1000; i++ {
    wg.Add(1)
    go func() {
        defer wg.Done()
        count++
    }()
}
wg.Wait()
fmt.Println(count)
~~~

count++ 不是单条不可分割操作，它包含读取、计算和写回。用 Mutex 保护整个临界区：

~~~go
var mu sync.Mutex
var count int
var wg sync.WaitGroup
for i := 0; i < 1000; i++ {
    wg.Add(1)
    go func() {
        defer wg.Done()
        mu.Lock()
        count++
        mu.Unlock()
    }()
}
wg.Wait()
fmt.Println(count)
~~~

执行 go run -race .，先运行错误版本观察报告，再运行修复版本。race detector 只检查实际执行到的路径，不能证明所有路径都安全。

## 10. RWMutex 何时有意义
RWMutex 允许多个读者同时持有读锁，但写锁需要独占。它适合读多写少且读操作足够长的场景；若临界区很短，普通 Mutex 可能更简单、更快。不要仅凭“读多”就默认 RWMutex，一定要 benchmark。

## 11. atomic 适合简单状态
atomic 适合计数器、标志位等简单原子状态，不适合代替复杂对象的互斥保护。多个字段必须保持一致时，通常用 Mutex 把整体状态作为一个临界区。不要把普通变量和 atomic 混合读写。

## 12. Once、Cond 与 WaitGroup 的边界
- WaitGroup：等待一组任务结束；Add 应在启动 goroutine 前调用。
- Once：某段初始化逻辑只执行一次；不要把它当成可重置锁。
- Cond：等待某个条件成立，Wait 必须配合锁，并在循环中重新检查条件。
- Mutex/RWMutex：保护共享状态。
- Channel：适合传递任务、结果和完成信号。

不要为了展示知识点在一个小程序里同时使用所有同步原语。

## 13. 独立实验：并发安全计数器
1. 写一个 Counter 类型，内部保存 int64 和 Mutex。
2. 实现 Inc、Add 和 Value 方法。
3. 启动 20 个 goroutine，每个增加 1000 次。
4. 用 WaitGroup 等待完成，断言最终值为 20000。
5. 运行 go test -race ./...。
6. 再实现 atomic 版本，benchmark 两种实现。
7. 写下锁保护的范围、并发正确性依据和性能差异。

## 14. 死锁与泄漏排查
死锁常见原因：锁顺序不一致、持锁后等待另一个 goroutine、向无人接收的无缓冲 channel 发送、循环等待。排查时查看所有 goroutine 堆栈，而不是只盯着最后一行日志。

goroutine 泄漏常见原因：生产者继续发送但消费者已退出、worker 永远等不到关闭信号、下游阻塞且没有 context。设计并发流程时，必须明确每个 goroutine 的退出条件、每个 channel 的关闭责任和取消信号如何传播。

验收：能用 race detector 复现并修复 data race；能解释 Mutex、RWMutex、atomic 的选择；能画出任务退出路径，并证明没有 goroutine 永久阻塞。


---

## 15. 先定义共享状态，再决定同步原语

同步原语是为共享状态服务的。写代码前先写出不变量：

- 哪些 goroutine 可以读取状态？
- 哪些 goroutine 可以修改状态？
- 哪些字段必须作为一个整体保持一致？
- 谁负责关闭 channel？
- 谁负责等待所有 worker 退出？

若多个 map 需要同步更新，它们应由同一把锁保护，或者由单一 goroutine 独占管理。仅保护单个 map 操作，不能保证跨多个字段的业务不变量。

## 16. 锁的临界区与死锁顺序

临界区应尽量短，但不能为了缩短锁时间把一致性检查移出锁外。典型错误是：

1. goroutine A 在锁外检查邮箱不存在。
2. goroutine B 也检查到邮箱不存在。
3. A 插入邮箱。
4. B 也插入相同邮箱。

检查唯一性和写入必须在同一把写锁或数据库唯一约束的保护下完成。

多个锁同时使用时，必须固定获取顺序。例如所有代码都先锁账户 ID 较小者，再锁 ID 较大者。若一个路径先锁 A 再锁 B，另一个路径先锁 B 再锁 A，就可能形成循环等待。

## 17. 用实验结果证明并发安全

运行：

```bash
go test -race ./examples/06-concurrency-lab/...
go run -race ./examples/06-concurrency-lab -mode race
go run ./examples/06-concurrency-lab -mode deadlock
```

请保存 race detector 的冲突栈和 deadlock 的 goroutine 堆栈。然后修复数据竞争，再运行安全测试。故意失败实验不属于常规 CI 的通过条件。

## 18. 并发设计的退出清单

每次创建 goroutine 前，逐项回答：

- 它在什么条件下正常结束？
- 它在什么条件下取消？
- 它阻塞在 channel/锁/网络读写时，如何被唤醒？
- 谁负责等待它退出？
- 如果它失败，错误传给谁？
- 如果消费者退出，生产者如何停止发送？

如果其中一项没有答案，就还没有完成并发设计。验收时提交 goroutine 生命周期图，并使用 race detector、超时测试或 goroutine profile 证明退出路径。
