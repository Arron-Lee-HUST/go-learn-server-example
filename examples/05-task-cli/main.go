package main

import (
    "errors"
    "flag"
    "fmt"
    "os"
    "strconv"
    "strings"

    "example.com/server/examples/05-task-cli/internal/storage"
    "example.com/server/examples/05-task-cli/internal/task"
)

func run(args []string) error {
    flags := flag.NewFlagSet("task", flag.ContinueOnError)
    filePath := flags.String("file", "tasks.json", "任务数据文件路径")
    if err := flags.Parse(args); err != nil {
        return err
    }
    commandArgs := flags.Args()
    if len(commandArgs) == 0 {
        return errors.New("用法: task [-file path] add <标题> | list | done <ID> | delete <ID>")
    }

    var store storage.Store = storage.JSONStore{Path: *filePath}
    initial, err := store.Load()
    if err != nil {
        return err
    }
    service := task.NewService(initial)

    switch commandArgs[0] {
    case "add":
        title := strings.TrimSpace(strings.Join(commandArgs[1:], " "))
        item, err := service.Add(title)
        if err != nil {
            return err
        }
        if err := store.Save(service.List()); err != nil {
            return err
        }
        fmt.Printf("已添加任务 #%d: %s\n", item.ID, item.Title)
        return nil

    case "list":
        items := service.List()
        if len(items) == 0 {
            fmt.Println("暂无任务")
            return nil
        }
        for _, item := range items {
            mark := " "
            if item.Done {
                mark = "✓"
            }
            fmt.Printf("[%s] #%d %s\n", mark, item.ID, item.Title)
        }
        return nil

    case "done", "delete":
        if len(commandArgs) != 2 {
            return fmt.Errorf("用法: task %s <正整数 ID>", commandArgs[0])
        }
        id, err := strconv.Atoi(commandArgs[1])
        if err != nil || id <= 0 {
            return errors.New("ID 必须是正整数")
        }
        if commandArgs[0] == "done" {
            err = service.Complete(id)
        } else {
            err = service.Delete(id)
        }
        if err != nil {
            return err
        }
        if err := store.Save(service.List()); err != nil {
            return err
        }
        fmt.Println("操作成功")
        return nil

    default:
        return fmt.Errorf("未知命令 %q；用法: task [-file path] add <标题> | list | done <ID> | delete <ID>", commandArgs[0])
    }
}

func main() {
    if err := run(os.Args[1:]); err != nil {
        fmt.Fprintln(os.Stderr, "错误：", err)
        os.Exit(1)
    }
}
