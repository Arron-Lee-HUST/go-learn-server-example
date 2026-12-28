package main

import "fmt"

func main() {
	name := "Gopher"
	for i := 1; i <= 3; i++ {
		fmt.Printf("第 %d 次问候：Hello, %s!\n", i, name)
	}
}
