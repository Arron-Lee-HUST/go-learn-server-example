package calculator

import (
	"errors"
	"testing"
)

func TestIntegerOperations(t *testing.T) {
	tests := []struct {
		name string
		got  int
		want int
	}{
		{name: "加法", got: Add(2, 3), want: 5},
		{name: "减法", got: Subtract(2, 3), want: -1},
		{name: "乘法", got: Multiply(-2, 3), want: -6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Fatalf("got = %d, want %d", tt.got, tt.want)
			}
		})
	}
}

func TestDivide(t *testing.T) {
	got, err := Divide(10, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got != 5 {
		t.Fatalf("got = %v, want 5", got)
	}

	_, err = Divide(10, 0)
	if !errors.Is(err, ErrDivisionByZero) {
		t.Fatalf("err = %v, want ErrDivisionByZero", err)
	}
}
