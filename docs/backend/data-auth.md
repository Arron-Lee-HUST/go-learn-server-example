# 数据库、缓存与认证：后端必备能力

本课以用户服务为例，理解持久化、缓存和身份认证分别解决什么问题。先掌握原理，再逐步接入真实组件。

## 1. 关系型数据库与数据建模
关系型数据库通过表、行、列和约束保存结构化数据。设计用户表时先确定主键、唯一字段、必填字段和时间字段，再考虑索引。

索引可以加速查询，但占用空间并增加写入维护成本。根据真实查询条件设计索引，不要给每列都加索引。联合索引要关注最左前缀和列顺序；用 EXPLAIN 检查查询计划。

## 2. SQL 参数化与事务
~~~go
row := db.QueryRowContext(ctx,
    "SELECT id, name FROM users WHERE id = ?",
    userID,
)
~~~

用户输入必须作为参数传入，不能通过字符串拼接构造 SQL，否则会产生注入风险。事务将多个数据库操作作为原子工作单元：全部成功提交，失败回滚。事务应尽量短，不要在事务中执行慢速外部 HTTP 调用。隔离级别要结合业务一致性要求选择。

## 3. database/sql 与 ORM
先理解 database/sql 的 DB、Rows、Row、Exec、Query 和 Tx，再学习 GORM 等 ORM。ORM 减少样板代码，但不能替代 SQL、索引和事务知识。复杂查询、批量更新和性能敏感路径仍要理解实际 SQL。

## 4. Redis 与缓存策略
Redis 常用于缓存、计数器、短期状态和分布式协调。缓存设计至少回答：缓存什么、key 如何命名、TTL 多久、更新数据库后如何失效、缓存不可用时如何降级。

Cache Aside：读时先查缓存，未命中再查 DB 并回填；写时更新 DB 后删除缓存。TTL 限制陈旧时间，但不等于强一致性。空值缓存或布隆过滤器可缓解穿透；互斥重建或逻辑过期可缓解热点 key 击穿；TTL 加随机抖动可避免大量 key 同时过期。

## 5. 密码存储与认证
密码不能明文保存，也不应使用普通 SHA256 直接代替密码哈希。使用专门密码哈希算法（如 bcrypt 或 Argon2），每个密码使用独立盐值。登录时验证用户提交密码与存储哈希是否匹配。

认证回答“你是谁”；授权回答“你能做什么”。登录成功不代表用户可访问任意资源。敏感接口还要验证角色或资源所有权。

## 6. JWT 的正确理解
JWT 是带签名的声明载体，不是加密容器。不要把密码、密钥或隐私放入 payload 并假设别人看不到。服务端校验签名算法、过期时间、issuer、audience 和必要声明。密钥通过安全配置注入并定期轮换。

访问令牌应有合理有效期；刷新令牌需单独设计撤销、轮换和泄漏应对。登出是否立即失效，取决于是否维护服务端黑名单或令牌版本机制。

## 7. HTTP 认证中间件顺序
1. 读取 Authorization Header。
2. 验证 Bearer 格式。
3. 验证签名和时间声明。
4. 提取 subject/user ID。
5. 将身份放入 request context。
6. 后续授权逻辑检查角色或资源归属。
7. 缺少或无效令牌返回一致的 401；身份有效但权限不足返回 403。

不要在日志中输出完整 token。

## 8. 实战：用户服务逐步加能力
1. 实现 User Repository 接口和内存实现。
2. 写 Service，处理创建、查询和重复邮箱。
3. 用测试验证业务规则。
4. 替换为 MySQL repository，使用参数化 SQL 和唯一索引。
5. 为读取路径增加 Redis Cache Aside 和 TTL。
6. 实现注册密码哈希与登录验证。
7. 增加 JWT 中间件，测试缺少 token、错误签名、过期 token 和权限不足。
8. 增加集成测试验证数据库约束与缓存失效。

验收：解释索引与事务的代价、database/sql 与 ORM 的关系、缓存一致性、密码哈希与 JWT 签名的区别；独立完成用户服务的一条读写链路及测试。

## 9. SQL 实操：从建表到安全查询
先创建 users 表，理解主键、唯一约束和索引：

~~~sql
CREATE TABLE users (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    email VARCHAR(255) NOT NULL,
    display_name VARCHAR(80) NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_users_email (email),
    KEY idx_users_created_at (created_at)
);
~~~

唯一索引是并发场景下最终的数据约束，不能只靠“先查邮箱是否存在，再插入”保证唯一，因为两个请求可能同时通过查询。Service 可以提前检查以改善提示，但数据库唯一约束才是最终防线。

使用参数化查询；动态排序字段不能作为普通 SQL 参数绑定，应通过白名单映射允许字段。

## 10. 事务：把多步写操作绑定在一起
例如转账需要扣款和入账都成功，或都失败。事务内要检查每一步错误，必要时检查受影响行数，避免账户不存在时仍然提交。事务不要跨越外部网络调用，避免长时间占用连接和锁。

练习：实现创建订单和订单明细的事务。故意让明细插入失败，确认订单主表也回滚。

## 11. Redis Cache Aside 实操
读流程：
1. 根据资源 ID 生成稳定 key，例如 user:v1:42。
2. 查询 Redis；命中后反序列化并返回。
3. 未命中则查询数据库。
4. 数据存在时写入缓存并设置 TTL。
5. 数据不存在时可以短暂缓存空值，但要防止把临时数据库故障当成不存在。

写流程通常先提交数据库，再删除相关缓存。删除失败时应记录并安排重试/修复；不能声称缓存与数据库天然强一致。TTL 可加随机抖动，减少大量 key 同时过期。

## 12. 密码哈希：不要自行设计算法
密码存储使用专门的密码哈希算法，例如 bcrypt 或 Argon2。每个密码应使用独立盐值，验证时由库函数完成。密码哈希的计算成本是有意设计的，避免使用普通 SHA256、MD5 或可逆加密替代。

注册流程：规范化允许的输入 -> 检查业务规则 -> 生成密码哈希 -> 保存哈希而非明文。登录流程：读取哈希 -> 使用库函数比较 -> 成功后签发短期令牌。不要记录原始密码或哈希到普通业务日志。

## 13. JWT 校验清单
JWT 通常由 Header、Payload 和 Signature 构成。Payload 是编码而非加密，任何拿到令牌的人都可能读取其中声明。服务端必须：
- 固定允许的签名算法，不信任令牌自行声明的任意算法。
- 验证签名、过期时间、签发方 issuer 和受众 audience。
- 校验 subject 是否存在且有效。
- 根据资源归属和角色执行授权。
- 为访问令牌设置合理的有效期，并规划刷新与撤销策略。

认证失败通常返回 401；身份有效但无权限返回 403。不要把 JWT 放在 URL 查询参数中，也不要将完整令牌写入日志。

## 14. 分步实战：用户注册与登录
基础：内存仓储实现注册、查询和重复邮箱校验。

进阶：接入 MySQL，使用唯一索引和参数化 SQL；为密码生成哈希并实现验证。

工程：签发短期 JWT；实现认证中间件；增加角色或资源归属校验；覆盖缺少令牌、签名错误、过期、用户禁用和越权等测试。

验收：能解释唯一约束与并发竞争、事务边界、缓存失效、密码哈希与 JWT 签名的区别；能够完成注册、登录、受保护接口和关键安全测试。


---

## 15. MySQL 从建表到 Repository：逐步完成数据层

### 15.1 先写迁移，再写 Go 代码

创建 `migrations/001_create_users.sql`：

```sql
CREATE TABLE users (
    id BIGINT NOT NULL AUTO_INCREMENT,
    name VARCHAR(80) NOT NULL,
    email VARCHAR(255) NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
        ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    UNIQUE KEY uk_users_email (email)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

字段长度、字符集和排序规则应按业务确定。邮箱唯一约束由数据库最终保证；应用层“先查再插”只能改善错误提示，无法阻止并发请求同时通过预检查。

迁移应当版本化、可审计，并在 CI 中对空数据库执行。不要让应用每次启动都随意执行不可控的建表语句。

### 15.2 创建连接池并验证连接

使用 `database/sql` 管理连接池。MySQL 驱动需要单独引入；驱动注册后，`sql.Open` 通常只创建池句柄，并不保证已经连接成功，因此还要使用带超时的 `PingContext`。

```go
db, err := sql.Open("mysql", dsn)
if err != nil {
    return nil, fmt.Errorf("open mysql: %w", err)
}

db.SetMaxOpenConns(25)
db.SetMaxIdleConns(10)
db.SetConnMaxLifetime(30 * time.Minute)
db.SetConnMaxIdleTime(5 * time.Minute)

pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
defer cancel()
if err := db.PingContext(pingCtx); err != nil {
    _ = db.Close()
    return nil, fmt.Errorf("ping mysql: %w", err)
}
```

以上数字只是演示值，不是生产推荐值。连接池最大连接数还要考虑服务副本数：多个实例的连接池总和不能超过数据库可用连接预算。

### 15.3 参数化 SQL 与错误映射

正确：

```go
row := db.QueryRowContext(ctx,
    "SELECT id, name, email FROM users WHERE id = ?",
    id,
)
```

错误：

```go
query := "SELECT id, name, email FROM users WHERE id = " + rawID
```

用户输入绝不能通过字符串拼接进入 SQL。对动态排序字段，使用白名单映射：

```go
sortColumns := map[string]string{
    "created_at": "created_at",
    "name":       "name",
}
column, ok := sortColumns[input.Sort]
if !ok {
    return ErrInvalidSort
}
query := "SELECT id, name, email FROM users ORDER BY " + column + " LIMIT ?"
```

白名单值来自程序常量，不是用户原始文本。数据库的 `sql.ErrNoRows` 应转换为仓储语义错误，例如 `ErrNotFound`；不要把 SQL 驱动错误文本直接返回客户端。

### 15.4 事务的正确边界

事务应围绕一个必须整体成功或失败的业务操作，而不是围绕每一条 SQL 单独开启。基本结构：

```go
tx, err := db.BeginTx(ctx, nil)
if err != nil {
    return fmt.Errorf("begin transaction: %w", err)
}
defer tx.Rollback()

if _, err := tx.ExecContext(ctx, queryA, argA); err != nil {
    return fmt.Errorf("write first record: %w", err)
}
if _, err := tx.ExecContext(ctx, queryB, argB); err != nil {
    return fmt.Errorf("write second record: %w", err)
}
if err := tx.Commit(); err != nil {
    return fmt.Errorf("commit transaction: %w", err)
}
return nil
```

即使 Commit 成功后调用 Rollback，通常也只会得到事务已结束的错误；defer Rollback 是为了保证中途 return 时释放未提交事务。不要在事务里执行长时间 HTTP 请求或等待用户输入，否则会长期占用数据库连接和锁。

## 16. MySQL 集成测试的设计

集成测试应覆盖：

- 唯一邮箱重复插入，数据库返回冲突。
- 两条写操作中第二条失败，第一条也被回滚。
- 不存在的 ID 返回仓储级 ErrNotFound。
- 分页查询具有稳定排序，翻页不重复或遗漏。
- 数据库不可用或连接超时时，错误能正确向上返回。
- 并发创建同一邮箱时，最终只有一条记录成功。

每个测试使用独立数据库或唯一测试数据，并在结束时清理。不要依赖测试执行顺序，也不要把测试连接字符串写死在代码中。CI 中应启动专用 MySQL 服务并等待健康检查通过后再执行迁移和测试。

## 17. Redis Cache Aside：把一致性边界讲清楚

Cache Aside 读流程：

1. 根据业务键查询缓存。
2. 命中则返回。
3. 未命中则查询数据库。
4. 数据存在时回填缓存并设置 TTL。
5. 数据不存在时也要考虑短 TTL 的空值缓存，避免穿透。

写流程通常先提交数据库，再删除缓存。若删除缓存失败，数据库已更新但缓存仍可能旧值；因此要有日志、重试或消息补偿机制。缓存不是权威数据源，缓存不可用时系统应按业务要求降级，而不是把缓存错误伪装成“数据不存在”。

## 18. 数据安全验收

- [ ] 所有 SQL 值参数化，动态标识符使用白名单。
- [ ] 唯一性由数据库约束兜底。
- [ ] 事务覆盖完整业务原子操作。
- [ ] 数据库错误被映射为领域错误。
- [ ] DSN、密码、Token 不进入日志。
- [ ] 密码只存专用密码哈希，不存明文。
- [ ] JWT 验证签名算法、issuer、audience、过期时间和 subject。
- [ ] 认证通过后仍检查资源归属和角色权限。
- [ ] 集成测试使用独立数据库，绝不连接生产库。
