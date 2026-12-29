# 指针、结构体与方法

## 1. 结构体建模

结构体把相关字段组合成一个类型，是 Go 领域建模的基础。字段类型可以是基础类型、其他结构体、slice、map 或指针。

```go
type Account struct {
    Owner   string
    Balance int64
}

func NewAccount(owner string) *Account {
    return &Account{Owner: owner}
}
```

构造函数不是语言关键字，而是一种约定。通过构造函数可以集中校验初始状态。

## 2. 指针与值语义

- `&x` 获取变量地址，`*p` 访问指针指向的值。
- Go 没有指针算术。
- 函数参数按值传递；传递结构体会复制结构体字段。
- 传递指针会复制地址，因此可以修改原对象。
- slice、map、channel 本身是带引用语义的描述符，复制描述符不等于复制底层数据。

```go
func updateBalance(a *Account, amount int64) {
    a.Balance += amount
}
```

不要因为“想避免复制”就到处使用指针。小型、不可变或需要值语义的类型，值传递往往更简单。

## 3. 方法接收者

```go
func (a *Account) Deposit(amount int64) error {
    if amount <= 0 {
        return fmt.Errorf("金额必须大于 0")
    }
    a.Balance += amount
    return nil
}
```

值接收者操作副本；指针接收者可以修改原对象，也避免复制较大结构体。方法集规则会影响类型是否满足接口：T 的方法集包含值接收者方法；*T 的方法集包含值和指针接收者方法。

## 4. 组合与嵌入

Go 不提供传统类继承。结构体可以嵌入其他类型以提升字段和方法，但嵌入不是继承，也不应滥用。优先明确表达“包含什么”和“依赖什么”。

## 5. 常见陷阱

- 对 nil 指针解引用会 panic。
- 结构体包含 mutex 等不可复制字段时，初始化后不应再复制。
- map 并发读写需要同步保护。
- 公开字段会扩大 API；需要维护不变量时可使用未导出字段和方法。

## 练习

实现 Account，提供 Deposit 和 Withdraw。拒绝非正金额、余额不足；用 table-driven test 覆盖成功和失败路径。再实现一个只读查询方法，确保调用方不能绕过业务规则修改余额。

## 验收标准

能够解释值接收者与指针接收者的方法集差异，并说明为什么 Go 使用组合而不是类继承。
