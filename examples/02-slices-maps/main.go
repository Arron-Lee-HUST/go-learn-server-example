package main

import "fmt"

func main() {
	words := []string{"go", "learn", "go", "build", "learn", "go"}
	counts := make(map[string]int)
	for _, word := range words {
		counts[word]++
	}
	fmt.Println("词频：", counts)
}
