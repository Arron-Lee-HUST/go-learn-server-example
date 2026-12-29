package workerpool

import (
	"context"
	"errors"
	"reflect"
	"testing"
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

func TestSquareAllDetectsOverflow(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	_, err := SquareAll(context.Background(), []int{maxInt}, 1)
	if !errors.Is(err, ErrOverflow) {
		t.Fatalf("error = %v, want ErrOverflow", err)
	}
}
