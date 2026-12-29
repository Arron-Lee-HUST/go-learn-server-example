package workerpool

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

var ErrNegativeInput = errors.New("input must not be negative")
var ErrOverflow = errors.New("square overflows int")

type job struct {
	index int
	value int
}

type result struct {
	index int
	value int
	err   error
}

// SquareAll processes values with a fixed number of workers.
// Results preserve input order. On the first task error or caller cancellation,
// the pool stops accepting work, waits for workers to exit, and returns an error.
func SquareAll(parent context.Context, values []int, workers int) ([]int, error) {
	if parent == nil {
		return nil, errors.New("context must not be nil")
	}
	if workers <= 0 {
		return nil, errors.New("workers must be greater than zero")
	}
	if len(values) == 0 {
		return []int{}, nil
	}
	if workers > len(values) {
		workers = len(values)
	}

	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	jobs := make(chan job)
	results := make(chan result)
	var wg sync.WaitGroup

	worker := func() {
		defer wg.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case item, ok := <-jobs:
				if !ok {
					return
				}
				if item.value < 0 {
					select {
					case results <- result{index: item.index, err: fmt.Errorf("%w: %d", ErrNegativeInput, item.value)}:
					case <-ctx.Done():
					}
					cancel()
					return
				}
				maxInt := int(^uint(0) >> 1)
				if item.value != 0 && item.value > maxInt/item.value {
					select {
					case results <- result{index: item.index, err: fmt.Errorf("%w: %d", ErrOverflow, item.value)}:
					case <-ctx.Done():
					}
					cancel()
					return
				}
				out := result{index: item.index, value: item.value * item.value}
				select {
				case results <- out:
				case <-ctx.Done():
					return
				}
			}
		}
	}

	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go worker()
	}

	go func() {
		defer close(jobs)
		for i, value := range values {
			select {
			case jobs <- job{index: i, value: value}:
			case <-ctx.Done():
				return
			}
		}
	}()

	go func() {
		wg.Wait()
		close(results)
	}()

	output := make([]int, len(values))
	var taskErr error
	for item := range results {
		if item.err != nil && taskErr == nil {
			taskErr = item.err
			cancel()
			continue
		}
		if item.err == nil {
			output[item.index] = item.value
		}
	}
	if taskErr != nil {
		return nil, taskErr
	}
	if err := parent.Err(); err != nil {
		return nil, err
	}
	return output, nil
}
