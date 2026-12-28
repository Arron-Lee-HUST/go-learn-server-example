# pprof、trace 与性能优化

## 优化流程
先建立可复现负载和基准，再采集 profile，定位热点，提出假设，修改后重新测量。不要凭感觉优化。

## pprof
CPU profile 定位 CPU 热点；heap profile 观察内存分配与保留；goroutine profile 用于排查 goroutine 堵塞和泄漏。

## trace
Execution trace 展示 goroutine 调度、网络阻塞、系统调用和 GC 等事件时间线。

## 练习与验收
为一个计算服务增加 benchmark，采集 CPU 与内存 profile，提交优化前后数据和结论。