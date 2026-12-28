# 示例代码

每个目录都是独立的 `package main` 示例，使用仓库根目录的 Go module。

```bash
go run ./examples/01-hello
go run ./examples/02-slices-maps
go run ./examples/03-concurrency
```

建议先运行，再修改输入和逻辑，观察输出变化。并发示例可额外执行 `go run -race ./examples/03-concurrency`。