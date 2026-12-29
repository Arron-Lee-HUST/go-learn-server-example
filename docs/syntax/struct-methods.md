# 指针、结构体与方法

结构体是 Go 中最常用的业务建模工具。本课从字段组合开始，逐步实现一个带业务规则的账户对象。

## 学习目标
能够定义结构体、创建实例、理解指针和值传递、编写方法、选择值接收者或指针接收者，并使用组合表达对象关系。

## 1. 结构体解决什么问题
如果用多个独立变量描述用户，变量之间容易失去关联。结构体将同一事物的数据组合成一个类型：

~~~go
type User struct {
    ID int64
    Name string
    Email string
}
~~~

实例可以使用字段名初始化：
~~~go
u := User{ID: 1, Name: "Alice", Email: "a@example.com"}
partial := User{Name: "Bob"}
p := &User{ID: 2, Name: "Eve"}
~~~

未赋值字段使用零值。推荐使用字段名初始化，字段增减时更清晰。

## 2. 零值与初始化约束
数字零值为 0，bool 为 false，string 为空字符串，指针、map、slice、channel、function、interface 的零值为 nil。设计类型时尽量让零值可用；若必须满足约束，可通过构造函数集中校验。

~~~go
type Account struct {
    owner string
    balance int64
}

func NewAccount(owner string) (*Account, error) {
    if strings.TrimSpace(owner) == "" {
        return nil, errors.New("账户所有者不能为空")
    }
    return &Account{owner: owner}, nil
}
~~~

字段小写后，其他包不能直接修改余额，从而避免绕过业务规则。构造函数是惯例，不是语言关键字。

## 3. 指针：地址与解引用
变量保存值，指针保存地址。&x 取地址，*p 访问指向的值。Go 不允许指针算术。

~~~go
n := 10
p := &n
fmt.Println(*p) // 10
*p = 20
fmt.Println(n) // 20
~~~

nil 指针不能被解引用。函数参数仍然是值传递：传入指针时复制地址，因此函数可通过地址修改原对象。

## 4. 值接收者与指针接收者
~~~go
type Counter struct { value int }

func (c Counter) Value() int { return c.value }
func (c *Counter) Inc() { c.value++ }
~~~

值接收者操作副本，适合只读、小型、值语义类型；指针接收者可修改原对象，也避免复制较大的结构体。方法集规则影响接口实现：
- T 的方法集包含接收者为 T 的方法。
- *T 的方法集包含接收者为 T 和 *T 的方法。
因此某个类型是否满足接口，可能取决于传入 T 还是 *T。

## 5. 实现账户对象
~~~go
type Account struct {
    owner string
    balance int64
}

func NewAccount(owner string) (*Account, error) {
    if strings.TrimSpace(owner) == "" {
        return nil, errors.New("owner is required")
    }
    return &Account{owner: owner}, nil
}

func (a *Account) Deposit(amount int64) error {
    if amount <= 0 { return errors.New("amount must be positive") }
    a.balance += amount
    return nil
}

func (a *Account) Withdraw(amount int64) error {
    if amount <= 0 { return errors.New("amount must be positive") }
    if amount > a.balance { return errors.New("insufficient balance") }
    a.balance -= amount
    return nil
}

func (a Account) Balance() int64 { return a.balance }
~~~

修改状态的方法使用指针接收者；余额字段不导出，调用者只能通过公开方法操作。这样业务不变量不容易被绕过。

## 6. 组合与嵌入
Go 没有传统类继承。结构体可以包含另一个结构体作为字段，也可以匿名嵌入类型以提升部分字段和方法访问。嵌入不是子类关系。初学时优先使用命名字段，只有确实希望转发一组行为时再考虑嵌入。

## 7. 常见陷阱
- 复制包含 mutex 的结构体可能破坏同步语义；初始化后不要复制锁。
- nil 指针解引用会 panic。
- 结构体包含 slice/map 时，复制结构体不会深拷贝底层数据。
- 对外暴露字段会让调用者绕过校验。
- 指针并不总比值高效；过度使用指针会扩大共享状态。

## 8. 动手实验：账户与测试
创建 account 包，实现开户、存款、取款、查询余额。覆盖合法开户、空 owner、正数存款、负数存款、余额不足、刚好取完和连续存取。使用 table-driven test 组织场景。

运行 go test ./...。尝试把余额改成公开字段，观察外部代码如何绕过业务规则，再恢复私有字段。

## 验收
能够不看示例写出账户类型；说明指针和值的区别、接收者选择依据、方法集规则，以及为什么 Go 使用组合而不是继承。

---

## 9. 把结构体看成有规则的数据，而不只是字段集合

初学者容易把结构体理解成“把几个变量放到一起”。在业务程序中，结构体更重要的作用是维护一组必须始终成立的规则，这些规则称为不变量（invariant）。

以账户为例：

- 账户所有者不能为空。
- 存款金额必须大于零。
- 取款金额必须大于零。
- 取款后余额不能小于零。

如果余额字段公开，任何调用方都可以执行 `account.Balance = -100`，账户类型就无法保护自己的规则。将字段设为未导出，再通过方法改变状态，能把合法状态转换集中在类型内部。

## 10. 构造函数、零值与可用性设计

Go 没有构造函数关键字。常见做法是提供 `NewXxx` 函数，校验创建对象必须满足的条件：

```go
type Account struct {
    owner   string
    balance int64
}

func NewAccount(owner string) (*Account, error) {
    owner = strings.TrimSpace(owner)
    if owner == "" {
        return nil, errors.New("owner is required")
    }
    return &Account{owner: owner}, nil
}
```

为什么返回指针？这里的对象代表一个持续变化的账户状态，后续方法需要修改同一个实例。为什么返回 error？因为空 owner 是调用者可以修正的输入错误，不应该用 panic 处理。

但不是所有类型都需要构造函数。若零值天然可用，例如 `bytes.Buffer`，直接声明变量通常更符合 Go 惯用法。设计类型时先问：零值能否安全使用？若不能，能否调整类型设计让零值有意义？只有确实需要校验时才强制构造流程。

## 11. 方法集与接口实现：值和指针的差异

假设有接口：

```go
type Depositor interface {
    Deposit(amount int64) error
}
```

如果 `Deposit` 的接收者是 `*Account`，那么 `*Account` 的方法集包含该方法，而 `Account` 的方法集不包含指针接收者方法。因此通常由 `*Account` 满足 `Depositor`：

```go
var _ Depositor = (*Account)(nil)
```

这条声明是编译期接口断言：若未来修改导致 Account 不再实现接口，编译器会立即报错。它不需要在运行时执行。

不要把“编译器会自动帮我取地址”与“类型的方法集包含某方法”混为一谈。调用表达式可能有便利规则，但接口满足关系遵循方法集规则。

## 12. 复制语义：浅拷贝并不总是独立副本

结构体赋值会复制字段值。若字段本身是 slice、map、pointer 或包含这些引用的结构体，复制后仍可能共享底层数据：

```go
type Profile struct {
    Name   string
    Tags   []string
    Scores map[string]int
}

original := Profile{
    Name: "Ada",
    Tags: []string{"go"},
    Scores: map[string]int{"math": 90},
}
copied := original
copied.Tags[0] = "systems"
copied.Scores["math"] = 100
```

此时 `original` 中的 Tags 和 Scores 也会观察到变化。若业务要求独立副本，需要显式复制 slice 和 map。反过来，如果你刻意共享状态，也应在 API 文档中说明所有权与并发约束。

另一个重要规则：包含 `sync.Mutex`、`sync.RWMutex` 等同步原语的结构体，在首次使用后不应再复制。锁保护的是特定内存中的状态，复制锁会让调用方误以为两份锁仍保护同一份数据。

## 13. 配套代码：账户状态转换实验

本课对应 [examples/10-struct-account](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/10-struct-account)。

```bash
go test ./examples/10-struct-account/...
```

阅读 `account.go` 时请按顺序回答：

1. 哪些字段对包外隐藏？隐藏后保护了什么规则？
2. 为什么 `Deposit` 和 `Withdraw` 使用指针接收者？
3. 为什么查询方法可以使用值接收者？
4. 为什么错误使用哨兵值，测试用 `errors.Is` 判断？
5. 如果多个 goroutine 同时操作一个账户，当前实现还安全吗？为什么？

## 14. 进阶练习：实现原子转账

在 Account 上增加 `Transfer(to *Account, amount int64) error`。先写测试，再写实现。

要求：

- 转出账户和转入账户不能为 nil。
- 金额必须大于零。
- 余额不足时，两个账户余额都不能改变。
- 转账成功后，转出余额减少 amount，转入余额增加 amount。
- 若转入会导致 int64 溢出，整个操作必须失败且两个账户状态不变。
- 需要明确自转账的语义，并用测试固定下来。

**重要讨论：** 单线程下先校验再更新可以完成这个实验；并发环境下两个账户可能同时被其他 goroutine 修改。要让转账成为原子状态转换，需要锁住两个账户，并为双锁建立全局一致的加锁顺序，避免 A 转 B 与 B 转 A 形成死锁。不要在没有设计锁顺序前直接给两个方法分别加锁。

## 15. 本章验收

能够从空文件写出 Account 类型、构造函数、私有字段、状态修改方法和 table-driven tests；能够解释零值、指针和值接收者、方法集、浅拷贝、组合与锁不可复制规则；能指出单线程转账与并发转账的正确性差异。
