# Go 工具链速查

## 模块与依赖
| 命令 | 用途 |
|---|---|
| go mod init example.com/project | 初始化模块 |
| go mod tidy | 整理依赖，补齐缺失项并移除无用项 |
| go get example.com/pkg@v1.2.3 | 添加或升级依赖 |
| go list -m all | 查看模块依赖图 |
| go env | 查看 Go 环境变量 |

## 编译、运行与格式化
| 命令 | 用途 |
|---|---|
| go run . | 编译并运行当前 main 包 |
| go build ./... | 编译所有包 |
| go install ./... | 编译并安装命令 |
| gofmt -w . | 格式化 Go 源文件 |
| go vet ./... | 检查常见可疑写法 |

## 测试与性能
| 命令 | 用途 |
|---|---|
| go test ./... | 运行所有测试 |
| go test -race ./... | 检查数据竞争 |
| go test -cover ./... | 查看覆盖率 |
| go test -run TestName ./path | 运行指定测试 |
| go test -bench=. -benchmem ./... | 运行基准测试 |
| go test -cpuprofile cpu.out | 生成 CPU profile |
| go tool pprof cpu.out | 分析 profile |

## 排错建议
1. 确认命令执行目录与当前包路径。
2. 先运行最小范围测试，再扩大到 ./...。
3. 使用 go doc 包名.符号 查标准库文档。
4. 不要忽略 race detector；并发问题常常无法靠普通测试稳定复现。
