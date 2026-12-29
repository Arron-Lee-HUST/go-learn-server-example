# 环境搭建与第一个 Go 程序

> 本课面向从未写过 Go 程序的读者。完成后，你将能安装 Go、配置编辑器、理解 Go 项目目录、创建模块、运行/编译程序，并知道遇到常见环境问题时如何排查。

## 1. Go 是什么，为什么需要工具链

Go（也常写作 Golang）是一门编译型、静态类型、带垃圾回收的通用编程语言。它常用于 Web 后端、云原生基础设施、网络服务、命令行工具和分布式系统。

写 Go 程序不只是安装一个编辑器。完整开发环境通常包括：

- **Go 工具链**：编译器、汇编器、链接器、格式化工具、测试工具和模块管理工具。
- **编辑器/IDE**：用于编写代码、跳转定义、调试和查看错误。
- **终端**：执行 go 命令、运行程序、查看日志。
- **版本管理工具**：Git，用于保存和协作开发。
- **依赖源**：Go Modules 和模块代理，用于下载第三方包。

Go 是编译型语言：源代码通常先由编译器转换成机器可执行文件，再由操作系统运行。开发时可以使用 `go run` 一步完成编译和运行，但它并不意味着 Go 是解释型语言。

## 2. 安装 Go

### Windows

1. 从 Go 官方下载页面选择 Windows 安装包。
2. 运行安装程序，通常保留默认安装目录即可。
3. 关闭并重新打开 PowerShell 或 Windows Terminal。
4. 执行：

```powershell
go version
where.exe go
```

如果提示找不到 go，通常是终端没有刷新 PATH，或安装目录没有加入 PATH。重新打开终端；仍失败时检查 Go 安装目录下的 `bin` 是否在 PATH 中。

### macOS

可以使用官方安装包，也可以使用 Homebrew：

```bash
brew install go
go version
which go
```

如果电脑上存在多个 Go 版本，`which go` 可以帮助确认当前终端实际使用哪一个。

### Linux

优先按发行版或 Go 官方安装说明安装。使用系统包管理器安装简单，但版本可能较旧；需要指定版本时，可使用官方发布包。不要在旧版本目录上直接解压新版本而留下混杂文件。

验证：

```bash
go version
which go
go env GOROOT GOPATH GOTOOLCHAIN
```

## 3. 理解 Go 环境变量

执行：

```bash
go env
```

常见变量：

| 变量 | 含义 | 初学者需要知道什么 |
|---|---|---|
| GOROOT | Go 工具链安装位置 | 通常由安装程序管理，不要随意修改 |
| GOPATH | 工作区及缓存相关目录 | 现代项目主要依赖 go.mod，不需要把项目放进 GOPATH/src |
| GOMODCACHE | 模块下载缓存 | 第三方模块通常缓存在这里 |
| GOPROXY | 模块代理 | 影响依赖从哪里下载 |
| GOOS | 目标操作系统 | 可用于交叉编译 |
| GOARCH | 目标 CPU 架构 | 可用于交叉编译 |
| CGO_ENABLED | 是否启用 cgo | 某些依赖需要 C 编译器 |

现代 Go 使用 Go Modules 管理依赖。项目可以放在任意目录，不再要求放到特定 GOPATH 子目录。

网络环境无法访问默认模块源时，可以配置可信的模块代理。代理只是下载路径，不会改变 Go 语言本身；不要为了“解决下载问题”随意使用来历不明的代理。

## 4. 安装编辑器与 Go 插件

推荐使用 Visual Studio Code 配合 Go 扩展，或使用 GoLand。

编辑器通常可以提供：

- 语法高亮和自动补全。
- 跳转到定义、查找引用。
- 保存时运行 gofmt。
- 显示编译和静态检查错误。
- 调试断点、变量查看和调用栈。
- 自动补全 import。

安装插件后，首次打开 Go 文件时，编辑器可能提示安装 gopls、dlv 等工具。它们分别承担语言服务和调试能力。安装失败时，先在终端确认 `go version` 和网络代理，再查看编辑器输出面板中的具体错误。

**重要：编辑器不是 Go 编译器。** 即使编辑器没有红线，也应在终端运行 `go test ./...` 验证代码。

## 5. 第一个程序：Hello, Go

创建一个目录：

```bash
mkdir hello-go
cd hello-go
```

初始化模块：

```bash
go mod init example.com/hello-go
```

创建 `main.go`：

```go
package main

import "fmt"

func main() {
    fmt.Println("Hello, Go!")
}
```

运行：

```bash
go run .
```

输出：

```text
Hello, Go!
```

### 逐行理解

- `package main`：声明当前文件属于 main 包。Go 程序由包组织；可执行程序使用 main 包。
- `import "fmt"`：导入标准库 fmt 包，提供格式化输入输出能力。
- `func main()`：定义 main 函数，是可执行程序启动后的入口函数。
- `fmt.Println`：打印参数，并在末尾换行。
- 花括号：Go 使用花括号标记代码块，不使用缩进来决定语法结构。

Go 的格式有统一约定，运行 `gofmt` 可以自动整理缩进和格式。

## 6. 理解 go.mod 和项目模块

初始化后会生成：

```go
module example.com/hello-go

go 1.xx
```

其中：

- `module` 是模块路径，用于标识项目并作为内部包导入路径的前缀。
- `go` 声明模块使用的 Go 语言版本语义。
- 当引入第三方依赖时，模块版本信息会记录在 go.mod 和 go.sum 中。

例如项目目录：

```text
hello-go/
├── go.mod
├── go.sum
├── main.go
└── README.md
```

`go.sum` 记录依赖内容校验信息；它不是依赖列表，依赖关系主要由 go.mod 描述。通常应该把 go.mod 和 go.sum 一起提交到 Git。

## 7. 常用 Go 命令详解

| 命令 | 用途 | 常见场景 |
|---|---|---|
| `go version` | 查看版本 | 确认安装 |
| `go env` | 查看环境 | 排查配置 |
| `go run .` | 编译并运行当前包 | 开发调试 |
| `go build .` | 编译当前包 | 生成可执行文件 |
| `go test ./...` | 测试当前模块所有包 | 提交前验证 |
| `go test -v ./...` | 显示测试详情 | 调试测试 |
| `go fmt ./...` | 格式化包 | 整理代码 |
| `go vet ./...` | 静态分析常见问题 | 质量检查 |
| `go mod tidy` | 整理依赖 | 增删依赖后 |
| `go list ./...` | 列出包 | 理解项目结构 |
| `go doc fmt.Println` | 查看文档 | 学习 API |

### go run 和 go build 的区别

- `go run .` 适合快速运行，工具链会编译并启动程序。
- `go build .` 生成可执行文件，但不会自动启动它。
- 部署时通常构建二进制，再把二进制放到目标环境运行。

跨平台编译示例：

```bash
GOOS=linux GOARCH=amd64 go build -o app-linux .
```

交叉编译受 cgo 和依赖约束；并不是所有依赖都能在任意平台组合下直接编译。

## 8. Go 程序从源代码到运行

可以先用简化流程理解：

```text
main.go
  |
  v
词法/语法分析与类型检查
  |
  v
编译与链接
  |
  v
可执行文件
  |
  v
操作系统加载并启动
  |
  v
执行 main.main
```

编译阶段会检查语法和类型错误。例如变量声明后未使用，通常会导致编译失败。这是 Go 刻意采用的约束：尽可能在运行前暴露问题。

## 9. 常见错误与排查

### 找不到 go 命令

检查安装是否完成、PATH 是否包含 Go 的 bin 目录，并重新打开终端。

### go run 提示找不到 go.mod

确认当前目录是项目目录，或先执行 `go mod init`。在已有项目中不要重复初始化模块。

### import 路径无法解析

检查包是否真的存在、模块路径是否正确、包名与目录是否匹配，然后运行 `go mod tidy`。

### 下载依赖超时

检查网络、GOPROXY、DNS 和代理配置。先执行 `go env GOPROXY`，再根据网络环境配置可信代理。

### 编译提示 declared and not used

Go 不允许局部变量或导入后未使用。删除无用变量/导入，或真正使用它们，不要用空白标识符掩盖设计问题。

### 文件名或包声明不一致

同一目录下的 Go 源文件通常属于同一个包（测试文件有特殊规则）。检查 `package` 声明是否一致。

## 10. 动手实验

1. 修改程序，输出自己的名字、当前学习阶段和一句学习目标。
2. 创建第二个 Go 文件，仍放在同一目录、使用同一个 package main，并从 main 调用其中的函数。
3. 执行 `go build`，找到生成的可执行文件并运行。
4. 故意删除 fmt import，再运行程序，观察编译错误。
5. 故意声明一个不使用的变量，观察 Go 编译器的提示。
6. 执行 `go env`，记录 GOROOT、GOPATH、GOMODCACHE 和 GOPROXY 的含义。

## 11. 本课验收

- [ ] 能说明 Go 是编译型语言，以及 go run 和 go build 的区别。
- [ ] 能在自己的操作系统安装 Go，并通过 go version 验证。
- [ ] 能解释 GOROOT、GOPATH、GOMODCACHE 和 GOPROXY。
- [ ] 能独立创建模块并解释 go.mod 的作用。
- [ ] 能解释 package、import、func main 的含义。
- [ ] 能运行 gofmt、go test、go vet 和 go mod tidy。
- [ ] 遇到 PATH、模块缺失、依赖下载失败时，知道先检查哪些信息。

## 12. 下一课预习

下一课将学习变量、常量、基本类型、零值、类型转换、if、switch 和 for。请保留本课的 hello-go 项目，后续练习会继续在这个项目基础上扩展。
