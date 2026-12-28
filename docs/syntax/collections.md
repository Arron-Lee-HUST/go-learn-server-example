# 数组、切片与 Map

## 数组
数组长度是类型的一部分，赋值会复制整个数组。适合长度固定且需要值语义的场景。

## 切片
切片描述底层数组的一段区域，包含指针、长度和容量。`append` 可能复用底层数组，也可能分配新数组；不要假设追加后地址不变。

```go
items := []string{"go", "rust"}
items = append(items, "java")
for index, item := range items {
    fmt.Println(index, item)
}
```

## Map
Map 是键值映射，读取不存在的键会得到元素零值；用 `value, ok := m[key]` 区分键不存在。并发读写需要同步保护。

## 练习与验收
实现单词频率统计；处理空输入；解释数组与切片的区别、切片共享底层数组的风险。