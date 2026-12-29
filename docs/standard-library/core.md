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

## 9. bufio：按行处理，而不是一次读入全部
对日志或大文件，逐行扫描通常比 ReadAll 更节省内存：

~~~go
file, err := os.Open("app.log")
if err != nil {
    return err
}
defer file.Close()

scanner := bufio.NewScanner(file)
for scanner.Scan() {
    line := scanner.Text()
    process(line)
}
if err := scanner.Err(); err != nil {
    return err
}
~~~

Scanner 默认 token 大小有限制；超长行应调整 Buffer 或改用 bufio.Reader。处理大文件时要考虑内存上限和错误返回。

## 10. JSON：解码、编码与校验分开
~~~go
type AppConfig struct {
    Host string `json:"host"`
    Port int    `json:"port"`
}

func LoadConfig(path string) (AppConfig, error) {
    data, err := os.ReadFile(path)
    if err != nil {
        return AppConfig{}, fmt.Errorf("read config: %w", err)
    }
    var cfg AppConfig
    if err := json.Unmarshal(data, &cfg); err != nil {
        return AppConfig{}, fmt.Errorf("decode config: %w", err)
    }
    if strings.TrimSpace(cfg.Host) == "" || cfg.Port < 1 || cfg.Port > 65535 {
        return AppConfig{}, errors.New("invalid host or port")
    }
    return cfg, nil
}
~~~

Unmarshal 负责语法和类型转换，不负责业务校验。字段默认按导出字段映射；JSON tag 用于稳定控制外部字段名。大型输入可用 Decoder；需要拒绝未知字段时使用 DisallowUnknownFields。

## 11. time：时间不是普通字符串
Go 使用参考时间 2006-01-02 15:04:05 描述布局：

~~~go
t, err := time.Parse("2006-01-02 15:04:05", "2026-12-29 09:30:00")
if err != nil {
    return err
}
fmt.Println(t.UTC())
~~~

数据库和跨服务接口通常要明确时区，推荐以 UTC 保存时间点，在展示层转换时区。区分时间点、日期和持续时间；不要把 24 小时简单等同于所有地区的自然日。

## 12. slog：结构化日志实践
~~~go
logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
logger.Info("task created", "task_id", 42, "request_id", "req-abc")
logger.Error("load failed", "error", err)
~~~

字段名应稳定，便于日志平台检索。不要记录密码、完整 JWT、API Key 或敏感个人数据。业务层返回错误，应用边界在有处理决策时记录日志，避免每层重复打印。

## 13. database/sql：最小查询模式
~~~go
row := db.QueryRowContext(ctx,
    "SELECT id, name FROM users WHERE id = ?",
    id,
)
var user User
if err := row.Scan(&user.ID, &user.Name); err != nil {
    if errors.Is(err, sql.ErrNoRows) {
        return User{}, ErrNotFound
    }
    return User{}, fmt.Errorf("query user: %w", err)
}
~~~

占位符写法取决于数据库驱动；问号常见于 MySQL/SQLite，PostgreSQL 驱动通常使用 $1 等格式。绝不能把用户输入拼接进 SQL。Query 返回 Rows 后必须 Close，并检查 Rows.Err。

## 14. 连接池与事务
sql.DB 代表连接池，而不是单条连接。需要根据服务并发和数据库容量设置 SetMaxOpenConns、SetMaxIdleConns、SetConnMaxLifetime。连接池过小会排队，过大可能压垮数据库。

事务示意：
~~~go
tx, err := db.BeginTx(ctx, nil)
if err != nil {
    return err
}
defer tx.Rollback()

if _, err := tx.ExecContext(ctx, "UPDATE accounts SET balance = balance - ? WHERE id = ?", amount, fromID); err != nil {
    return err
}
if _, err := tx.ExecContext(ctx, "UPDATE accounts SET balance = balance + ? WHERE id = ?", amount, toID); err != nil {
    return err
}
return tx.Commit()
~~~

defer Rollback 是安全兜底；Commit 成功后再 Rollback 不会撤销已提交事务。事务应尽量短，不要在事务中等待外部 HTTP 请求。

## 15. 动手实验：配置驱动的 HTTP 客户端
1. 创建 config.json，包含 host、port、timeout_seconds。
2. 使用 os.ReadFile 和 json.Unmarshal 加载配置。
3. 校验 host 非空、port 范围和 timeout 大于零。
4. 使用 time.Duration 转换秒数。
5. 使用设置了 Timeout 的 http.Client 发起请求。
6. 限制响应体读取大小，关闭 Body，检查非 2xx 状态码。
7. 为文件不存在、JSON 损坏、配置越界和请求超时编写测试。

验收：能解释 Reader/Writer、Scanner、JSON tag、时间布局、HTTP Body 关闭、slog 字段和 database/sql 连接池；能独立完成配置驱动程序。
