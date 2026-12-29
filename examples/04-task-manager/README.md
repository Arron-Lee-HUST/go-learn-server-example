# 任务管理 CLI Demo

在本目录运行：
```bash
go run . add 学习 Go 的切片
go run . add 编写第一个 HTTP 服务
go run . list
go run . done 1
go run . list
```

程序将任务保存在当前目录的 tasks.json。首次运行会自动创建数据文件。

练习：
1. 增加删除任务命令。
2. 增加任务标题重复检查。
3. 为 load/save 提取存储接口，并编写临时目录测试。
4. 处理任务文件权限、损坏 JSON 和并发写入等问题。
