package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"example.com/server/examples/09-functions-packages/calculator"
)

func run(args []string) error {
	if len(args) != 3 {
		return errors.New("用法: demo <add|sub|mul|div> <数字> <数字>")
	}
	a, err := strconv.ParseFloat(args[1], 64)
	if err != nil {
		return fmt.Errorf("解析第一个数字: %w", err)
	}
	b, err := strconv.ParseFloat(args[2], 64)
	if err != nil {
		return fmt.Errorf("解析第二个数字: %w", err)
	}
	switch args[0] {
	case "add":
		fmt.Println(a + b)
	case "sub":
		fmt.Println(a - b)
	case "mul":
		fmt.Println(a * b)
	case "div":
		result, err := calculator.Divide(a, b)
		if err != nil {
			return err
		}
		fmt.Println(result)
	default:
		return fmt.Errorf("未知运算 %q", args[0])
	}
	return nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}
