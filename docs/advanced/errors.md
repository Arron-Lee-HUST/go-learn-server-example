# 错误处理、defer 与 panic

## error
错误是普通值。调用方应检查并处理错误；使用 `fmt.Errorf` 的 `%w` 包装错误，使用 `errors.Is` / `errors.As` 判断错误语义。

## defer
defer 常用于资源清理。注意 defer 参数在注册时求值，延迟调用按 LIFO 顺序执行。

## panic 与 recover
panic 用于不可正常恢复的程序状态，不应代替日常错误返回。recover 只能在 deferred 函数中捕获当前 goroutine 的 panic。

## 练习与验收
实现文件读取函数，正确包装路径错误；调用方用 `errors.Is` 判断 `os.ErrNotExist`。