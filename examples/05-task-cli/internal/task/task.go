package task

import (
    "errors"
    "strings"
    "time"
)

var (
    ErrEmptyTitle = errors.New("任务标题不能为空")
    ErrNotFound   = errors.New("任务不存在")
)

type Task struct {
    ID        int       `json:"id"`
    Title     string    `json:"title"`
    Done      bool      `json:"done"`
    CreatedAt time.Time `json:"created_at"`
}

type Service struct {
    items  []Task
    nextID int
}

func NewService(initial []Task) *Service {
    copied := make([]Task, len(initial))
    copy(copied, initial)

    nextID := 1
    for _, item := range copied {
        if item.ID >= nextID {
            nextID = item.ID + 1
        }
    }
    return &Service{items: copied, nextID: nextID}
}

func (s *Service) Add(title string) (Task, error) {
    title = strings.TrimSpace(title)
    if title == "" {
        return Task{}, ErrEmptyTitle
    }

    item := Task{
        ID:        s.nextID,
        Title:     title,
        CreatedAt: time.Now().UTC(),
    }
    s.nextID++
    s.items = append(s.items, item)
    return item, nil
}

func (s *Service) List() []Task {
    result := make([]Task, len(s.items))
    copy(result, s.items)
    return result
}

func (s *Service) Complete(id int) error {
    for i := range s.items {
        if s.items[i].ID == id {
            s.items[i].Done = true
            return nil
        }
    }
    return ErrNotFound
}

func (s *Service) Delete(id int) error {
    for i := range s.items {
        if s.items[i].ID == id {
            s.items = append(s.items[:i], s.items[i+1:]...)
            return nil
        }
    }
    return ErrNotFound
}
