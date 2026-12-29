package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Task struct {
	ID int
	Title string
	Done bool
}

func load(path string) ([]Task, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) { return []Task{}, nil }
	if err != nil { return nil, err }
	var tasks []Task
	if err := json.Unmarshal(data, &tasks); err != nil { return nil, fmt.Errorf("解析任务文件: %w", err) }
	return tasks, nil
}

func save(path string, tasks []Task) error {
	data, err := json.MarshalIndent(tasks, "", "  ")
	if err != nil { return err }
	return os.WriteFile(path, data, 0o600)
}

func main() {
	const path = "tasks.json"
	tasks, err := load(path)
	if err != nil { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
	if len(os.Args) < 2 { fmt.Println("用法: go run . add <标题> | list | done <ID>"); return }
	switch os.Args[1] {
	case "add":
		title := strings.TrimSpace(strings.Join(os.Args[2:], " "))
		if title == "" { fmt.Fprintln(os.Stderr, "任务标题不能为空"); os.Exit(1) }
		nextID := 1
		for _, task := range tasks { if task.ID >= nextID { nextID = task.ID + 1 } }
		tasks = append(tasks, Task{ID: nextID, Title: title})
		err = save(path, tasks)
		if err == nil { fmt.Printf("已添加任务 #%d\n", nextID) }
	case "list":
		if len(tasks) == 0 { fmt.Println("暂无任务"); return }
		for _, task := range tasks {
			mark := " "
			if task.Done { mark = "✓" }
			fmt.Printf("[%s] #%d %s\n", mark, task.ID, task.Title)
		}
	case "done":
		if len(os.Args) != 3 { fmt.Fprintln(os.Stderr, "用法: go run . done <ID>"); os.Exit(1) }
		id, parseErr := strconv.Atoi(os.Args[2])
		if parseErr != nil { fmt.Fprintln(os.Stderr, "ID 必须是整数"); os.Exit(1) }
		found := false
		for i := range tasks { if tasks[i].ID == id { tasks[i].Done = true; found = true; break } }
		if !found { fmt.Fprintln(os.Stderr, "任务不存在"); os.Exit(1) }
		err = save(path, tasks)
	default:
		fmt.Fprintln(os.Stderr, "未知命令:", os.Args[1]); os.Exit(1)
	}
	if err != nil { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
}
