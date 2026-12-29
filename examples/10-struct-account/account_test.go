package account

import (
	"errors"
	"testing"
)

func TestAccountLifecycle(t *testing.T) {
	a, err := New(" Alice ")
	if err != nil {
		t.Fatal(err)
	}
	if a.Owner() != "Alice" {
		t.Fatalf("owner = %q, want Alice", a.Owner())
	}
	if err := a.Deposit(100); err != nil {
		t.Fatal(err)
	}
	if err := a.Withdraw(35); err != nil {
		t.Fatal(err)
	}
	if got, want := a.Balance(), int64(65); got != want {
		t.Fatalf("balance = %d, want %d", got, want)
	}
}

func TestAccountRejectsInvalidTransitions(t *testing.T) {
	if _, err := New("  "); !errors.Is(err, ErrInvalidOwner) {
		t.Fatalf("err = %v, want ErrInvalidOwner", err)
	}
	a, err := New("Bob")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Deposit(0); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("err = %v, want ErrInvalidAmount", err)
	}
	if err := a.Withdraw(1); !errors.Is(err, ErrInsufficientFunds) {
		t.Fatalf("err = %v, want ErrInsufficientFunds", err)
	}
}
