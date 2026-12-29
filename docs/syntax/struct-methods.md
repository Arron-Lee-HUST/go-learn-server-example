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