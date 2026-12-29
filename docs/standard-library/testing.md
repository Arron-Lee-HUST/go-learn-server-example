# 测试、基准测试与工程质量

测试不是项目最后补上的作业，而是开发过程中的反馈机制。每次修改后能快速确认行为没有退化，才有信心重构。

## 1. 第一个单元测试
测试文件以 _test.go 结尾，测试函数以 Test 开头，参数为 *testing.T。

生产代码：
~~~go
package calculator
func Add(a, b int) int { return a + b }
~~~

测试代码：
~~~go
package calculator

import "testing"

func TestAdd(t *testing.T) {
    got := Add(2, 3)
    want := 5
    if got != want {
        t.Fatalf("Add(2, 3) = %d, want %d", got, want)
    }
}
~~~

在包目录运行 go test；模块根目录运行 go test ./...。测试失败时先读清期望值和实际值，不要直接修改断言让测试变绿。

## 2. 表驱动测试
当函数有多组输入时，用测试用例切片减少重复：

~~~go
func TestAdd(t *testing.T) {
    tests := []struct {
        name string
        a, b int
        want int
    }{
        {"positive", 2, 3, 5},
        {"zero", 0, 4, 4},
        {"negative", -2, 1, -1},
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            if got := Add(tt.a, tt.b); got != tt.want {
                t.Fatalf("got %d, want %d", got, tt.want)
            }
        })
    }
}
~~~

有错误返回的函数还要断言错误是否存在、错误类型或错误语义是否正确。

## 3. 测试场景怎么找
至少从四类思考：
1. 正常输入：最常见的业务路径。
2. 边界输入：空字符串、空 slice、0、最大/最小值。
3. 非法输入：格式错误、缺失字段、超范围。
4. 依赖故障：数据库超时、文件不存在、下游返回错误。

测试不应只追求覆盖率数字。关键是断言能否在真实 bug 出现时失败。

## 4. 子测试与测试辅助
t.Run 创建子测试；t.Helper 标记辅助函数，让失败行指向调用处。t.TempDir 创建临时目录，t.Cleanup 注册清理逻辑。不要依赖开发者电脑上的固定路径或真实生产数据。

## 5. HTTP Handler 测试
net/http/httptest 可以在不启动真实监听端口的情况下测试 Handler：

~~~go
func TestHelloHandler(t *testing.T) {
    req := httptest.NewRequest(http.MethodGet, "/hello", nil)
    rec := httptest.NewRecorder()

    handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusOK)
        _, _ = w.Write([]byte("hello"))
    })

    handler.ServeHTTP(rec, req)

    if rec.Code != http.StatusOK {
        t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
    }
    if rec.Body.String() != "hello" {
        t.Fatalf("body = %q, want hello", rec.Body.String())
    }
}
~~~

真实业务中应把 Handler 依赖的 Service 注入进来，测试时提供 fake service，覆盖业务成功和失败路径。

## 6. Fake、Mock 与集成测试
Fake 是可工作的简化实现，例如内存版 Storage；Stub 返回预设结果；Mock 通常还验证交互行为。集成测试验证多个真实组件能否协作，例如真实数据库容器。优先使用简单 fake，不要为了 mock 每个函数而创建大量无意义接口。

## 7. Benchmark 测量性能
基准测试函数以 Benchmark 开头，参数为 *testing.B：

~~~go
func BenchmarkAdd(b *testing.B) {
    for i := 0; i < b.N; i++ {
        _ = Add(i, i+1)
    }
}
~~~

运行 go test -bench=. -benchmem ./...。ns/op 表示每次操作耗时；B/op 表示每次操作分配字节数；allocs/op 表示每次操作分配次数。比较性能要固定输入和环境、重复运行，并确认优化没有损害正确性。

## 8. 工程质量工具
- gofmt -w .：格式化代码。
- go test ./...：运行所有测试。
- go test -race ./...：检测数据竞争。
- go test -cover ./...：查看语句覆盖率。
- go vet ./...：检查可疑代码。
- go test -run TestName -v：运行指定测试。

Race detector 只能发现测试执行路径中实际发生的数据竞争，不能证明程序绝对没有竞争。

## 9. 动手：给小服务补齐测试
选择 calculator、task service 或 HTTP Handler：
1. 写正常路径测试。
2. 写空输入、无效输入和依赖错误测试。
3. 使用 table-driven test 组织场景。
4. 对 Handler 使用 httptest。
5. 运行 race detector 和 vet。
6. 写下测试无法覆盖的风险，以及下一步集成测试方案。

验收：能独立写出表驱动测试，区分单元测试与集成测试，使用 fake 隔离依赖，并解释 benchmark 指标。

---

## 10. 把测试写成可执行的行为规格

测试首先是对外可观察行为的描述，不是对实现细节的逐行检查。一个好的测试回答三个问题：

1. 在什么前置条件下执行？
2. 执行了什么动作？
3. 结果必须满足什么可观察条件？

例如测试创建用户时，不应该只断言某个私有 map 长度变成 1；更重要的是断言创建返回的用户 ID、邮箱规范化结果，以及重复邮箱会返回可识别错误。

### 10.1 Arrange、Act、Assert

```go
func TestAccountWithdraw(t *testing.T) {
    // Arrange：准备一个余额为 100 的账户。
    account := newTestAccount(t, 100)

    // Act：取款 40。
    err := account.Withdraw(40)

    // Assert：操作成功且余额为 60。
    if err != nil {
        t.Fatalf("Withdraw() error = %v, want nil", err)
    }
    if got, want := account.Balance(), int64(60); got != want {
        t.Fatalf("Balance() = %d, want %d", got, want)
    }
}
```

Arrange / Act / Assert 不是 Go 语法，而是一种组织测试的方式。每个测试尽量只验证一个行为，失败时读者能快速定位原因。

### 10.2 表驱动测试的边界

表驱动测试适合“相同动作、不同输入”的场景；若不同用例需要完全不同的准备流程，拆成多个测试反而更清楚。不要为了表驱动而把测试写成复杂的通用测试框架。

子测试名应说明业务场景，例如“空标题”“邮箱重复”“余额不足”，而不是简单叫 case1、case2。

### 10.3 测试错误语义，不要比较错误字符串

```go
if !errors.Is(err, ErrNotFound) {
    t.Fatalf("err = %v, want ErrNotFound", err)
}
```

错误文案可能为了可读性改变，错误语义不应依赖字符串。对于携带字段的自定义错误，可使用 `errors.As` 提取类型并检查字段。

## 11. Fake、Stub、Mock 的选择

- **Fake**：一个可工作的简化实现，例如内存 Repository。适合验证业务逻辑。
- **Stub**：返回预先设定结果的替身，适合模拟下游失败、超时或特定响应。
- **Mock**：除返回结果外，还验证调用次数、参数或调用顺序。只在交互本身是契约时使用。

优先选择最简单的测试替身。不要为了测试一个 Service，就给每个函数都造接口；只有当依赖边界需要替换或隔离时，接口才有价值。

## 12. HTTP、文件和时间的确定性测试

### 12.1 HTTP Handler

使用 `httptest.NewRequest` 和 `httptest.NewRecorder`，不需要占用真实端口。对每个 Handler 至少验证状态码、响应体结构、Content-Type 和错误路径。若 Handler 依赖 Service，应通过构造函数注入 fake，而不是直接连接数据库。

### 12.2 文件系统

使用 `t.TempDir()` 创建临时目录。测试结束后 Go 自动清理目录，不要把测试数据写进仓库根目录或用户真实目录。

### 12.3 时间与随机性

如果业务依赖“当前时间”，把时钟作为依赖注入；测试使用固定时间。若依赖随机 ID，注入可控生成器或在测试中验证格式与唯一性，不要用 `time.Sleep` 等待某个时刻“碰巧发生”。

## 13. 并发测试与 race detector

并发测试需要明确同步点。不要用 Sleep 猜测另一个 goroutine 已经运行；用 channel、WaitGroup 或同步原语建立确定顺序。运行：

```bash
go test -race ./...
```

Race detector 只能发现实际执行路径上发生的数据竞争。它不是形式化证明：没有报告不代表所有输入和调度下都安全。关键共享状态应同时通过设计审查、压力测试和竞态检测。

## 14. Fuzz 测试：让工具寻找边界输入

Go 原生支持 fuzzing。下面示例验证输入解析函数不会因为任意字符串而 panic：

```go
func FuzzParsePositiveID(f *testing.F) {
    f.Add("1")
    f.Add("0")
    f.Add("-3")
    f.Add("not-a-number")

    f.Fuzz(func(t *testing.T, raw string) {
        id, err := ParsePositiveID(raw)
        if err == nil && id <= 0 {
            t.Fatalf("successful parse returned non-positive ID: %d", id)
        }
    })
}
```

运行 `go test -fuzz=FuzzParsePositiveID -fuzztime=30s ./path/to/package`。Fuzz 测试适合解析器、编码器、协议帧和复杂输入校验；断言必须描述永远成立的性质，而不是只检查几个固定答案。

## 15. Benchmark：测量前先明确问题

基准测试应避免把准备数据的时间混进被测操作：

```go
func BenchmarkBuildIndex(b *testing.B) {
    input := makeInput(10000)
    b.ReportAllocs()
    b.ResetTimer()
    for i := 0; i < b.N; i++ {
        _ = BuildIndex(input)
    }
}
```

常用命令：

```bash
go test -run '^$' -bench BenchmarkBuildIndex -benchmem -count=5 ./...
go test -run '^$' -bench BenchmarkBuildIndex -cpuprofile cpu.out ./path/to/package
go tool pprof cpu.out
```

比较两组结果时，固定 Go 版本、硬件、输入规模和运行参数。benchmark 不是线上性能的替代品，也不要因为某次结果快了几个百分点就立即引入复杂优化。

## 16. 课程配套实验与验收

- [calculator 包测试](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/09-functions-packages)：表驱动测试、错误语义断言。
- [Account 领域模型测试](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/10-struct-account)：状态转换与非法输入。
- [并发故障实验](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/06-concurrency-lab)：race detector 与取消路径。
- [TCP framing 实验](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/07-network-framing)：协议边界和截断输入。

最终验收：独立为一个 Service 编写 fake、表驱动测试、Handler httptest、依赖失败测试和 benchmark；能解释哪些行为由单元测试验证、哪些必须由集成测试验证，以及测试覆盖不到的风险是什么。


## 17. 完整实验：从单元测试走到 HTTP、Fuzz 与 Benchmark

本课新增配套工程 [examples/11-testing-lab](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/11-testing-lab)。它不是只展示孤立代码片段，而是把测试组织成一个可以直接运行的小包。

在仓库根目录执行：

```bash
# 普通测试：表驱动用例、错误语义和 HTTP Handler
go test ./examples/11-testing-lab/...

# 展开每个子测试，观察失败定位方式
go test -v ./examples/11-testing-lab/...

# 对测试路径执行竞态检测
go test -race ./examples/11-testing-lab/...

# 只运行基准测试，报告时间和分配
go test -run '^$' -bench . -benchmem ./examples/11-testing-lab/...

# 让 Fuzz 引擎持续生成解析输入
go test -fuzz FuzzParsePositiveID -fuzztime 10s ./examples/11-testing-lab
```

### 17.1 阅读代码时的路线

1. 先看 `calculator.go`：生产代码不依赖 testing 包。
2. 看 `calculator_test.go`：同一个行为通过不同输入构成子测试；错误通过 `errors.Is` 判断。
3. 看 `handler.go`：Handler 依赖 `Divider` 接口，业务计算可以替换；HTTP 层只负责解析参数和组织响应。
4. 看 `handler_test.go`：请求和响应记录器在内存中工作，不需要启动端口。
5. 看 `fuzz_test.go`：种子是入口，不是全部输入；性质断言检查“成功解析的 ID 必须为正数”。
6. 看 `benchmark_test.go`：测量循环只包含目标操作，并报告分配数据。

### 17.2 自己增加一个用例

给 Handler 增加 `GET /divide?a=8&b=2` 的测试，并验证 Content-Type 与 JSON 字段。随后增加一个会返回普通内部错误的 Divider fake，验证 Handler 不会把内部错误细节暴露给客户端，而是返回 500。

### 17.3 从测试通过到测试可信

- 测试应断言外部行为，不要断言不稳定的内部实现细节。
- 每个测试用例都应能独立运行；不能依赖测试执行顺序。
- 不要用 Sleep 等待并发事件，使用 channel 或 WaitGroup 建立同步关系。
- Fuzz 测试要写性质断言；不能只检查“没有 panic”而遗漏非法成功结果。
- Benchmark 先确认正确性，再比较多次结果；不要把一次测量当成结论。
- Race detector 没报告只说明当前执行路径没观察到 race，不是并发正确性的证明。

**独立验收：** 不看 `examples/11-testing-lab`，从空目录创建一个有业务错误的包、表驱动测试、可注入依赖的 Handler、httptest、Fuzz 和 Benchmark；能解释每类测试的边界与成本。
