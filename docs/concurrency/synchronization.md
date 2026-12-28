# 同步原语与并发安全

## WaitGroup
WaitGroup 等待一组 goroutine 完成。调用 `Add` 应在启动 goroutine 前完成，避免计数竞争。

## Mutex 与 RWMutex
Mutex 保护临界区；RWMutex 适合读多写少且读操作确实可并发的场景。锁的持有范围应尽量小。

## 原子操作
`sync/atomic` 提供基础类型原子操作。原子操作适合简单状态，不应将复杂不变量拆成多个互不关联的原子变量。

## 竞态检测
使用 `go test -race ./...` 检测数据竞争。检测通过不代表逻辑必然正确，但能发现大量共享内存问题。

## 练习与验收
实现并发安全计数器，分别用 Mutex 和 atomic 实现，并使用 race detector 验证。