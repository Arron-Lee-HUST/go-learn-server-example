package task

import (
    "errors"
    "testing"
)

func TestAddCompleteDelete(t *testing.T) {
    service := NewService(nil)
    item, err := service.Add(" 学习 Go ")
    if err != nil {
        t.Fatal(err)
    }
    if item.ID != 1 || item.Title != "学习 Go" {
        t.Fatalf("unexpected item: %#v", item)
    }

    if err := service.Complete(item.ID); err != nil {
        t.Fatal(err)
    }
    if got := service.List(); len(got) != 1 || !got[0].Done {
        t.Fatalf("unexpected list: %#v", got)
    }

    if err := service.Delete(item.ID); err != nil {
        t.Fatal(err)
    }
    if got := service.List(); len(got) != 0 {
        t.Fatalf("want empty list, got %#v", got)
    }
}

func TestAddRejectsBlankTitle(t *testing.T) {
    service := NewService(nil)
    if _, err := service.Add("   "); !errors.Is(err, ErrEmptyTitle) {
        t.Fatalf("got %v, want ErrEmptyTitle", err)
    }
}

func TestUnknownID(t *testing.T) {
    service := NewService(nil)
    if err := service.Complete(100); !errors.Is(err, ErrNotFound) {
        t.Fatalf("got %v, want ErrNotFound", err)
    }
}

func TestNextIDUsesExistingMaximum(t *testing.T) {
    service := NewService([]Task{{ID: 4, Title: "old"}})
    item, err := service.Add("new")
    if err != nil {
        t.Fatal(err)
    }
    if item.ID != 5 {
        t.Fatalf("id = %d, want 5", item.ID)
    }
}

func TestListDoesNotExposeInternalSlice(t *testing.T) {
    service := NewService(nil)
    _, _ = service.Add("original")
    result := service.List()
    result[0].Title = "changed"
    if got := service.List()[0].Title; got != "original" {
        t.Fatalf("internal state changed: %q", got)
    }
}
