# 测试、基准测试与工程质量

测试不是项目最后补上的工作，而是设计的一部分。好的测试让重构更安全，也能把业务规则变成可执行的说明。

## 1. 第一个单元测试

测试文件以 _test.go 结尾，测试函数以 Test 开头，参数为 *testing.T。

```go
package calculator

func Add(a, b int) int { return a + b }
```

```go
package calculator

import "testing"

func TestAdd(t *testing.T) {
    got := Add(2, 3)
    if got != 5 {
        t.Fatalf("Add(2, 3) = %d, want 5", got)
    }
}
```

## 2. 表驱动测试

当一个函数有多个输入场景时，使用测试用例切片可以减少重复：

```go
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
```

除了正常路径，测试还应覆盖空输入、边界值、无效参数、依赖失败和并发访问。

## 3. 测试 HTTP Handler

标准库 httptest 可以在进程内构造请求和响应记录器，不需要启动真实端口。对于依赖数据库或外部服务的代码，优先通过接口注入测试替身；必要时使用容器化集成测试。

## 4. Benchmark 与性能

基准测试函数以 Benchmark 开头，使用 b.N 循环。运行：
```bash
go test -bench=. -benchmem ./...
```

关注 ns/op、B/op、allocs/op。性能比较要使用相同输入、环境和 Go 版本。不要仅凭一次运行下结论。

## 5. 工程质量工具

- go test ./...：运行测试。
- go test -race ./...：检测数据竞争。
- go test -cover ./...：查看语句覆盖率。
- go vet ./...：检查可疑写法。
- gofmt：统一代码格式。

覆盖率高不代表测试一定有效；关键是断言是否验证真实行为，失败路径是否被覆盖。

## 练习与验收

为一个带错误返回的业务函数写表驱动测试；为 HTTP Handler 写 httptest；为热点函数写 Benchmark。最终能够解释测试替身与集成测试的取舍，并能用 race detector 定位共享状态问题。
