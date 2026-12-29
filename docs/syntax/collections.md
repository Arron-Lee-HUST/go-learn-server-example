# 数组、切片与 Map

> 本课目标：理解 Go 中最常用的集合类型，尤其是 slice 的长度、容量和底层数组关系；能正确使用 append、copy、range 和 map，并识别共享底层数组、nil map 和并发访问等问题。

## 1. 为什么需要集合

变量适合保存一个值。当需要保存一组同类型数据时，例如订单 ID 列表、商品价格、用户名称，就需要集合类型。

Go 常用的集合包括：

- 数组（Array）：长度固定，长度属于类型的一部分。
- 切片（Slice）：对底层数组一段连续区域的描述，长度可变化，是日常开发最常用的序列类型。
- Map：键值映射，用 key 查找 value。

## 2. 数组 Array

### 2.1 声明与初始化

```go
var scores [3]int
scores[0] = 90
scores[1] = 85
scores[2] = 100

names := [3]string{"Alice", "Bob", "Carol"}
also := [...]int{10, 20, 30} // 编译器根据元素数量推断长度
```

数组长度是类型的一部分：`[3]int` 与 `[4]int` 是不同类型，不能直接赋值。

数组未显式初始化的元素会得到类型零值：整数为 0，字符串为空字符串，布尔为 false。

### 2.2 数组是值类型

数组赋值会复制所有元素：

```go
a := [3]int{1, 2, 3}
b := a
b[0] = 99

fmt.Println(a) // [1 2 3]
fmt.Println(b) // [99 2 3]
```

把数组传给函数也会发生值复制（编译器可能做优化，但语义是值传递）。大型数组需要注意复制成本；若确实需要共享修改，可以传指针，但应先理解所有权和并发安全。

## 3. 切片 Slice：Go 最重要的集合之一

### 3.1 切片不是数组

切片可以理解为一个描述符，逻辑上包含：

- 指向底层数组某个位置的指针。
- 当前长度 len：可以访问的元素数量。
- 容量 cap：从切片起始位置到底层数组末尾可扩展的元素数量。

```go
numbers := []int{10, 20, 30, 40}
fmt.Println(len(numbers)) // 4
fmt.Println(cap(numbers)) // 通常为 4
```

切片本身不直接存放所有元素，元素位于底层数组中。理解这一点，是避免很多 bug 的关键。

### 3.2 创建切片的几种方式

```go
var a []int                  // nil slice
b := []int{}                 // 非 nil，但长度为 0
c := []int{1, 2, 3}          // 字面量
d := make([]int, 3)          // len=3, cap=3
e := make([]int, 2, 8)       // len=2, cap=8
f := c[1:3]                  // [2 3]，共享底层数组
```

`make([]T, len, cap)` 中，len 是当前元素数量，cap 不能小于 len。不能访问下标大于等于 len 的位置，即使 cap 更大。

### 3.3 len 与 cap 的区别

```go
items := make([]string, 2, 5)
items[0] = "go"
items[1] = "rust"

fmt.Println(len(items)) // 2
fmt.Println(cap(items)) // 5
```

只能通过下标访问当前长度范围内的元素。若要增加元素，应使用 append，而不是访问尚未进入 len 的容量区域。

### 3.4 append 如何工作

```go
items := []int{1, 2}
items = append(items, 3)
items = append(items, 4, 5)
items = append(items, []int{6, 7}...)
```

append 会返回新的 slice 描述符，因此必须接收返回值。容量足够时，可能复用原底层数组；容量不足时，运行时会分配新的底层数组并复制已有元素。扩容策略属于实现细节，不要依赖某个固定倍数。

### 3.5 共享底层数组的陷阱

```go
original := []int{1, 2, 3, 4}
part := original[:2]
part[0] = 99

fmt.Println(original) // [99 2 3 4]
```

part 和 original 指向同一底层数组，所以修改 part 会影响 original。

再看 append：

```go
original := make([]int, 2, 4)
original[0], original[1] = 10, 20
part := original[:1]
part = append(part, 99)

fmt.Println(original) // [10 99]
fmt.Println(part)     // [10 99]
```

容量足够时 append 复用了底层数组，覆盖了 original 的第二个元素。这种行为经常让初学者困惑。

如果希望切片不再共享后续扩展空间，可以使用 full slice expression 限制容量：

```go
part := original[:1:1] // len=1, cap=1
part = append(part, 99) // 必须分配新的底层数组
```

或者使用 `slices.Clone`（Go 标准库）复制切片。

### 3.6 copy：复制元素而不是共享

```go
source := []int{1, 2, 3}
target := make([]int, len(source))
n := copy(target, source)

fmt.Println(n, target)
```

copy 复制两个切片中较短长度的元素数量。它不会自动扩展目标切片长度。

### 3.7 nil slice 与空 slice

```go
var a []int
b := []int{}

fmt.Println(a == nil) // true
fmt.Println(b == nil) // false
fmt.Println(len(a), len(b)) // 0 0
```

两者都可以安全地使用 len、range 和 append。JSON 编码时它们可能分别表现为 null 和 []，因此 API 响应需要明确约定空集合语义。

## 4. 遍历切片与 range

```go
items := []string{"Go", "Python", "Rust"}

for i, item := range items {
    fmt.Println(i, item)
}
```

只需要值时可以使用 `for _, item := range items`；只需要下标时可以使用 `for i := range items`。

range 的值是迭代时得到的元素值副本。修改 item 不会修改原切片：

```go
for _, item := range items {
    item = "changed" // 只修改局部变量
}
```

需要修改元素时使用下标：

```go
for i := range items {
    items[i] = "changed"
}
```

## 5. Map：键值映射

### 5.1 创建和读写

```go
ages := map[string]int{
    "Alice": 18,
    "Bob":   20,
}

ages["Carol"] = 21
fmt.Println(ages["Alice"])
delete(ages, "Bob")
```

Map 适合通过 key 快速定位 value。key 必须是可比较类型，例如 string、整数、布尔值、指针，以及元素也可比较的数组或结构体。slice、map、function 不能直接作为 map key。

### 5.2 判断 key 是否存在

```go
age, ok := ages["David"]
if !ok {
    fmt.Println("用户不存在")
} else {
    fmt.Println(age)
}
```

只写 `ages["David"]` 时，不存在的 key 会返回 value 类型的零值。若 value 本身可能就是零值，就必须使用第二个返回值 ok 区分。

### 5.3 nil map 与初始化

```go
var counts map[string]int
fmt.Println(counts["go"]) // 读取安全，得到 0
// counts["go"] = 1       // panic：向 nil map 写入

counts = make(map[string]int)
counts["go"] = 1
```

nil map 可以读取、删除（delete nil map 安全），但不能写入。写入前必须 make 或使用 map 字面量初始化。

### 5.4 遍历顺序不固定

```go
for key, value := range ages {
    fmt.Println(key, value)
}
```

Map 的遍历顺序不保证稳定。不要依赖某次运行的顺序；需要排序时先把 key 收集到切片，再使用 sort 或 slices 排序。

## 6. 一个完整练习：统计单词频率

```go
package main

import (
    "fmt"
    "strings"
)

func countWords(text string) map[string]int {
    counts := make(map[string]int)
    for _, word := range strings.Fields(strings.ToLower(text)) {
        counts[word]++
    }
    return counts
}

func main() {
    result := countWords("Go is simple and Go is fast")
    fmt.Println(result)
}
```

理解 `counts[word]++`：如果 key 不存在，读取会得到 int 零值 0，再加一并写回 map。

可继续改进：去除标点符号、过滤停用词、按出现次数排序，并处理空输入。

## 7. 性能与内存注意事项

- 已知最终数量时，可使用 make 预分配容量，减少 append 过程中重复分配。
- 不要仅凭 cap 大就认为一定更快；预分配过大也会浪费内存。
- 小切片可能引用很大的底层数组，导致大数组无法被垃圾回收。需要长期保存小片段时，可复制出独立切片。
- map 不保证顺序，且不能在没有同步保护的情况下并发读写。
- map 的零值读取很方便，但写入前必须初始化。
- 对性能敏感的代码应通过 benchmark 测量，不要猜测。

## 8. 并发安全

普通 map 不支持并发读写。多个 goroutine 同时访问且至少有写操作时，可能触发 fatal error 或数据竞争。解决方案包括：

1. 使用 sync.Mutex 或 sync.RWMutex 保护 map。
2. 使用专门封装并发安全的结构。
3. 在适合的场景使用 sync.Map（它并不是所有 map 的默认替代品）。

## 9. 常见问题

**为什么 append 后原切片有时变化、有时不变？**  
取决于是否复用了底层数组。容量足够时可能复用，不够时会分配新数组。

**为什么修改 range 的 value 没有改变原元素？**  
range value 是副本。使用下标修改。

**为什么 nil slice 可以 append，nil map 却不能写？**  
append 会返回一个可能新分配的切片描述符；map 的赋值需要已有的 map 数据结构。

**为什么 JSON 中空切片变成 null？**  
nil slice 与非 nil 空 slice 不同。若 API 约定空数组，应初始化为非 nil 空 slice。

## 10. 练习与验收

基础练习：
- 创建一个整数切片，求和、求最大值、反转元素。
- 编写函数删除指定下标元素，注意不要越界。
- 使用 map 统计字符串中每个字符出现的次数。

进阶练习：
- 编写分页函数，输入数据切片、页码和页大小，返回对应页面；处理非法参数。
- 实现一个去重函数，保留元素第一次出现的顺序。
- 构造共享底层数组案例，解释 append 前后 cap 和结果的变化。

工程练习：
- 实现并发安全的计数器 map，使用 Mutex 保护。
- 编写 benchmark 对比预分配和不预分配的 append 性能。
- 使用 `go test -race ./...` 验证并发实现。

验收清单：
- [ ] 能解释数组长度属于类型的一部分。
- [ ] 能说明 slice 的指针、len、cap 三个概念。
- [ ] 能解释 append 可能复用或重新分配底层数组。
- [ ] 能使用 copy 创建独立切片。
- [ ] 能区分 nil slice 和空 slice。
- [ ] 能解释 nil map 读取与写入的区别。
- [ ] 知道 map 遍历顺序不稳定且普通 map 并发读写不安全。


---

## 11. 仓库代码对照：slice 与 map 不只是语法

先运行 [examples/02-slices-maps](https://github.com/Arron-Lee-HUST/go-learn-server-example/tree/feat/go-learning-roadmap/examples/02-slices-maps)：

```bash
go run ./examples/02-slices-maps
```

阅读输出时不要只确认“程序没报错”，还要记录每一步的 len、cap 和元素变化。接着把切片容量分别改为 2、3、4，重复 append 并观察底层数组是否可能被复用。

## 12. 三个必须亲手验证的细节

### 12.1 删除 slice 元素

```go
func DeleteAt[T any](items []T, index int) ([]T, error) {
    if index < 0 || index >= len(items) {
        return items, fmt.Errorf("index %d out of range", index)
    }
    copy(items[index:], items[index+1:])
    return items[:len(items)-1], nil
}
```

这里使用 copy 向左覆盖，再缩短长度。若元素包含指针或大对象，是否还需要清理最后一个槽位以避免底层数组继续持有引用？请针对你的数据类型判断，而不是机械套用。

### 12.2 map 查询的 comma-ok

```go
value, ok := scores["math"]
if !ok {
    // 键不存在
}
```

不要仅用 `value == 0` 判断键不存在，因为 0 可能就是合法值。

### 12.3 并发访问 map

普通 map 不提供并发读写安全保证。多个 goroutine 访问共享 map 时，应使用 Mutex/RWMutex、单 goroutine 所有权模型，或经过测量后使用 sync.Map。sync.Map 不是普通 map 的无脑替代品。

## 13. 独立编码任务

实现一个内存排行榜：

- 使用 map 维护用户 ID 到分数的映射。
- 支持新增、更新、查询和删除。
- 输出排行榜时转换为 slice，并按分数降序、ID 升序稳定排序。
- 不存在的 ID 与分数为 0 必须能够区分。
- 编写空数据、重复更新、删除不存在 ID 和相同分数排序测试。
- 增加 benchmark，对比每次查询都排序与写入时维护有序结果的代价。

验收：能够解释为什么 map 不能直接用于稳定分页；能够从零实现带边界测试的排行榜；能够说明并发访问时由谁拥有 map。
