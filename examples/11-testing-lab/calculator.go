package testinglab

import (
	"errors"
	"fmt"
	"strconv"
)

var ErrDivideByZero = errors.New("division by zero")

// Calculator contains deterministic business operations that are easy to test.
type Calculator struct{}

func (Calculator) Add(a, b int) int { return a + b }

func (Calculator) Divide(a, b int) (int, error) {
	if b == 0 {
		return 0, ErrDivideByZero
	}
	return a / b, nil
}

// ParsePositiveID parses an ID and rejects zero and negative values.
func ParsePositiveID(raw string) (int, error) {
	id, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("parse ID %q: %w", raw, err)
	}
	if id <= 0 {
		return 0, fmt.Errorf("ID must be positive: %d", id)
	}
	return id, nil
}
