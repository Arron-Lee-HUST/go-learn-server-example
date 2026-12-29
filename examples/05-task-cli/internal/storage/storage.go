package storage

import "example.com/server/examples/05-task-cli/internal/task"

// Store defines the persistence behavior required by the CLI.
// JSONStore is the first implementation; tests can provide an in-memory fake.
type Store interface {
    Load() ([]task.Task, error)
    Save([]task.Task) error
}
