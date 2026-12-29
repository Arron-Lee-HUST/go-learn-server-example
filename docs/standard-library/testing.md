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