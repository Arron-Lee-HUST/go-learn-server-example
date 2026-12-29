package workerpool

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestSquareAllPreservesInputOrder(t *testing.T) {
	got, err := SquareAll(context.Background(), []int{5, 1, 3, 2}, 3)
	if err != nil {
		t.Fatalf("SquareAll() error = %v", err)
	}
	want := []int{25, 1, 9, 4}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SquareAll() = %v, want %v", got, want)
	}
}

func TestSquareAllRejectsInvalidWorkerCount(t *testing.T) {
	_, err := SquareAll(context.Background(), []int{1}, 0)
	if err == nil {
		t.Fatal("expected error for zero workers")
	}
}

func TestSquareAllPropagatesTaskError(t *testing.T) {
	_, err := SquareAll(context.Background(), []int{1, 2, -3, 4, 5}, 2)
	if !errors.Is(err, ErrNegativeInput) {
		t.Fatalf("error = %v, want ErrNegativeInput", err)
	}
}

func TestSquareAllHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := SquareAll(ctx, []int{1, 2, 3}, 2)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

func TestSquareAllEmptyInput(t *testing.T) {
	got, err := SquareAll(context.Background(), nil, 2)
	if err != nil {
		t.Fatalf("SquareAll() error = %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("result = %v, want empty", got)
	}
}

func TestSquareAllCancellationDoesNotWaitForUnboundedWork(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	values := make([]int, 100000)
	for i := range values {
		values[i] = i
	}
	_, err := SquareAll(ctx, values, 4)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context deadline exceeded", err)
	}
}
