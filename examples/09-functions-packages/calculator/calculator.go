// Package calculator provides small, validated arithmetic operations.
package calculator

import "errors"

var ErrDivisionByZero = errors.New("division by zero")

// Add returns the sum of a and b.
func Add(a, b int) int { return a + b }

// Subtract returns b subtracted from a.
func Subtract(a, b int) int { return a - b }

// Multiply returns the product of a and b.
func Multiply(a, b int) int { return a * b }

// Divide returns the quotient or ErrDivisionByZero when b is zero.
func Divide(a, b float64) (float64, error) {
	if b == 0 {
		return 0, ErrDivisionByZero
	}
	return a / b, nil
}
