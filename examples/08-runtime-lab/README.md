# Runtime、GC 与 pprof 观察实验

先编译器观察逃逸分析：

```bash
go build -gcflags="-m=2" ./examples/08-runtime-lab
```

启动本地 pprof 管理端点（默认只绑定 loopback）：

```bash
go run ./examples/08-runtime-lab
```

另开终端执行：

```bash
go tool pprof http://127.0.0.1:6060/debug/pprof/heap
go tool pprof http://127.0.0.1:6060/debug/pprof/profile?seconds=15
curl http://127.0.0.1:6060/debug/pprof/goroutine?debug=2
```

观察 GC：

```bash
GODEBUG=gctrace=1 go run ./examples/08-runtime-lab
```

退出服务后再分析输出。建议每次只改变一个因素，并记录 Go 版本、机器配置、输入规模、profile 类型和结论。

**安全提醒：** pprof 能暴露堆栈、函数和运行状态。不要将该端点直接暴露到公网；生产系统应使用独立管理网络和访问控制。
