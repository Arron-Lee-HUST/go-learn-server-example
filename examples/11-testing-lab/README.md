# 11 - Testing Lab

这个实验把测试工具放在一个可以运行的微型工程里，包含：

- 表驱动测试和子测试：覆盖正常、边界、非法输入。
- 错误语义：使用 errors.Is，而不是比较易变的错误文案。
- HTTP Handler：使用 httptest，不监听真实端口。
- Fuzz：为解析器提供种子，让 Go 持续生成输入寻找边界问题。
- Benchmark：报告耗时和内存分配。

在仓库根目录执行：

```bash
go test ./examples/11-testing-lab/...
go test -v ./examples/11-testing-lab/...
go test -race ./examples/11-testing-lab/...
go test -run '^$' -bench . -benchmem ./examples/11-testing-lab/...
go test -fuzz FuzzParsePositiveID -fuzztime 10s ./examples/11-testing-lab
```

Fuzz 会在执行期间持续生成输入，首次运行可能需要一段时间。它不是普通单测的替代品；提交前仍要运行确定性的单测。Benchmark 的结果受机器、Go 版本和负载影响，不应把单次数字当成性能结论。
