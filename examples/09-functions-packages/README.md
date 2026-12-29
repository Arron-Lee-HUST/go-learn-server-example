# 函数、包与错误处理实验

从仓库根目录运行：

```bash
go test ./examples/09-functions-packages/...
go run ./examples/09-functions-packages/cmd/demo add 12 5
go run ./examples/09-functions-packages/cmd/demo div 10 0
```

目录中的 `calculator` 是可导入的业务包，`cmd/demo` 是可执行程序入口。请观察：

1. 为什么导出的函数以大写字母开头？
2. 为什么除零通过稳定的哨兵错误表达，而不是打印错误或 panic？
3. 为什么命令行参数解析放在 cmd，而计算规则放在 calculator？
4. 将 `Divide` 改成返回错误文本后，调用方还能够使用 `errors.Is` 吗？

挑战：给 Add/Subtract/Multiply 添加溢出检测，并为命令行程序补齐参数边界测试。
