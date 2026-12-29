# Go 标准库：IO、文件、JSON、时间、日志与数据库

标准库是 Go 工程的基础设施。先掌握常用标准库，再决定是否需要第三方包。

## 1. io：统一的流式读写抽象
io.Reader 表示可读取数据，io.Writer 表示可写入数据。文件、HTTP 响应体和内存缓冲区都可以通过这两个接口处理。

~~~go
data, err := io.ReadAll(reader)
if err != nil { return err }
~~~

读取大文件时不要无条件 ReadAll；可用 bufio.Reader 或固定大小 buffer 分块处理，控制内存占用。读到 EOF 通常表示流结束，不一定代表业务失败。

## 2. os 与 filepath：文件和路径
os.Open 打开文件，os.Create 创建或截断文件。成功打开后及时 defer Close。os.ReadFile 适合体积可控的小文件。filepath.Join 用于跨平台路径拼接，不要手工拼斜杠。写文件时处理权限、目录不存在和磁盘空间不足等错误。

练习：读取文本并统计行数；使用临时目录编写测试，避免污染真实目录。

## 3. encoding/json：结构化数据交换
~~~go
type Config struct {
    Host string `json:"host"` 
    Port int    `json:"port"`
}

var cfg Config
err := json.Unmarshal(data, &cfg)
if err != nil { return err }
~~~

反序列化目标通常传指针；导出字段才能被默认处理；字段标签控制 JSON 字段名。格式正确不代表业务值合法，还要校验必填项和端口范围。大数据流可使用 json.Decoder，避免一次性读入全部内容。

## 4. time：时间、时区与超时
time.Now 获取当前时间，time.Parse 按布局解析字符串。Go 的时间布局使用参考时间 2006-01-02 15:04:05，而不是 YYYY-MM-DD 占位符。超时控制优先使用 context 或 deadline，而不是 Sleep。定时器使用完应按场景 Stop。

## 5. net/http：客户端必须设置超时
~~~go
client := &http.Client{Timeout: 5 * time.Second}
resp, err := client.Get("https://example.com")
if err != nil { return err }
defer resp.Body.Close()
~~~

不要使用没有超时约束的客户端调用不可信网络。响应体必须关闭；需要复用连接时，通常还应正确读取并消费响应体。请求级取消可通过 NewRequestWithContext 实现。

## 6. log/slog：结构化日志
~~~go
logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
logger.Info("user created", "user_id", 42, "source", "api")
~~~

日志字段应稳定且可检索；避免记录密码、令牌和隐私信息。错误日志要有上下文，但不要在每一层重复打印同一个错误。

## 7. database/sql：理解连接池
database/sql 提供统一数据库访问接口，实际通信由驱动完成。DB 通常代表连接池，不是单条连接。理解 SetMaxOpenConns、SetMaxIdleConns、SetConnMaxLifetime，以及 QueryRow、Query、Exec 和事务 API。

SQL 参数使用占位符传递，不能把用户输入拼接进 SQL。查询结果集要 Close，并检查 Rows.Err。事务要保证 Commit 或 Rollback 路径明确且尽量短。

## 8. 综合实验：JSON 配置驱动的小程序
1. 从 config.json 读取 host、port、timeout。
2. 校验 host 非空、port 合法、timeout 大于 0。
3. 使用 slog 输出启动配置，不输出秘密字段。
4. 使用带超时的 HTTP Client 请求配置的服务。
5. 对文件不存在、JSON 损坏、配置非法和网络超时分别给出可读错误。
6. 为配置解析和校验编写单元测试。

验收：能解释 Reader/Writer 的价值、JSON 字段导出规则、HTTP 响应体关闭、时间布局、结构化日志和 database/sql 连接池；能够独立完成配置驱动程序。