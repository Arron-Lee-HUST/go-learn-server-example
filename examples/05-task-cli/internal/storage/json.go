package storage

import (
    "encoding/json"
    "errors"
    "fmt"
    "os"
    "path/filepath"

    "example.com/server/examples/05-task-cli/internal/task"
)

type JSONStore struct {
    Path string
}

func (s JSONStore) Load() ([]task.Task, error) {
    data, err := os.ReadFile(s.Path)
    if errors.Is(err, os.ErrNotExist) {
        return []task.Task{}, nil
    }
    if err != nil {
        return nil, fmt.Errorf("读取任务文件: %w", err)
    }

    var items []task.Task
    if err := json.Unmarshal(data, &items); err != nil {
        return nil, fmt.Errorf("解析任务文件 %q: %w", s.Path, err)
    }
    if items == nil {
        items = []task.Task{}
    }
    return items, nil
}

func (s JSONStore) Save(items []task.Task) error {
    data, err := json.MarshalIndent(items, "", "  ")
    if err != nil {
        return fmt.Errorf("编码任务数据: %w", err)
    }

    dir := filepath.Dir(s.Path)
    if err := os.MkdirAll(dir, 0755); err != nil {
        return fmt.Errorf("创建数据目录: %w", err)
    }

    file, err := os.CreateTemp(dir, ".tasks-*.tmp")
    if err != nil {
        return fmt.Errorf("创建临时文件: %w", err)
    }
    tempPath := file.Name()
    defer os.Remove(tempPath)

    if _, err := file.Write(data); err != nil {
        _ = file.Close()
        return fmt.Errorf("写入临时文件: %w", err)
    }
    if err := file.Sync(); err != nil {
        _ = file.Close()
        return fmt.Errorf("同步临时文件: %w", err)
    }
    if err := file.Close(); err != nil {
        return fmt.Errorf("关闭临时文件: %w", err)
    }
    if err := os.Rename(tempPath, s.Path); err != nil {
        return fmt.Errorf("替换任务文件: %w", err)
    }
    return nil
}
