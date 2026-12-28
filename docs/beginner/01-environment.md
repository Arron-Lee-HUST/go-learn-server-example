# 环境搭建与第一个 Go 程序

## 安装与验证
安装 Go 后执行 `go version`。Go 工具链提供编译器、格式化器、测试工具和依赖管理能力。

## 创建模块
在项目目录执行 `go mod init example.com/hello`，生成 `go.mod`。模块路径用于标识模块并管理包依赖。

## 第一个程序
```go
package main

import "fmt"

func main() {
    fmt.Println("Hello, Go!")
}
```

保存为 `main.go`，运行 `go run .`。`package main` 表示可执行程序，`main` 是程序入口。

## 常用命令
- `go run .`：编译并运行。
- `go build .`：构建可执行文件。
- `go fmt ./...`：格式化代码。
- `go test ./...`：运行测试。
- `go doc fmt.Println`：查看文档。

## 练习与验收
1. 创建自己的模块并输出姓名、Go 版本和当前学习阶段。
2. 分别使用 `go run` 与 `go build` 运行程序。
3. 能解释模块、包、源文件和可执行程序的关系。