package storage

import (
    "errors"
    "os"
    "path/filepath"
    "testing"

    "example.com/server/examples/05-task-cli/internal/task"
)

func TestLoadMissingFileReturnsEmpty(t *testing.T) {
    store := JSONStore{Path: filepath.Join(t.TempDir(), "tasks.json")}
    items, err := store.Load()
    if err != nil {
        t.Fatal(err)
    }
    if len(items) != 0 {
        t.Fatalf("want empty tasks, got %#v", items)
    }
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
    store := JSONStore{Path: filepath.Join(t.TempDir(), "nested", "tasks.json")}
    want := []task.Task{{ID: 1, Title: "学习 Go"}}
    if err := store.Save(want); err != nil {
        t.Fatal(err)
    }
    got, err := store.Load()
    if err != nil {
        t.Fatal(err)
    }
    if len(got) != 1 || got[0].Title != want[0].Title {
        t.Fatalf("got %#v, want %#v", got, want)
    }
}

func TestLoadInvalidJSONReturnsError(t *testing.T) {
    path := filepath.Join(t.TempDir(), "tasks.json")
    if err := os.WriteFile(path, []byte("{broken"), 0600); err != nil {
        t.Fatal(err)
    }
    store := JSONStore{Path: path}
    if _, err := store.Load(); err == nil {
        t.Fatal("want JSON parse error")
    }
}

func TestSaveDoesNotCreateEmptyPath(t *testing.T) {
    store := JSONStore{}
    if err := store.Save(nil); err == nil {
        t.Fatal("want error for empty path")
    } else if errors.Is(err, os.ErrInvalid) {
        t.Log("platform reported invalid path")
    }
}
