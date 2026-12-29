// Package account models a bank account with validated state transitions.
package account

import (
	"errors"
	"strings"
)

var (
	ErrInvalidOwner      = errors.New("owner is required")
	ErrInvalidAmount     = errors.New("amount must be positive")
	ErrInsufficientFunds = errors.New("insufficient funds")
)

// Account stores an owner's balance while protecting its invariants.
type Account struct {
	owner   string
	balance int64
}

// New creates an account with a validated owner and zero balance.
func New(owner string) (*Account, error) {
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return nil, ErrInvalidOwner
	}
	return &Account{owner: owner}, nil
}

// Owner returns the account owner's display name.
func (a Account) Owner() string { return a.owner }

// Balance returns the current balance.
func (a Account) Balance() int64 { return a.balance }

// Deposit adds a positive amount to the account.
func (a *Account) Deposit(amount int64) error {
	if amount <= 0 {
		return ErrInvalidAmount
	}
	if a.balance > int64(^uint64(0)>>1)-amount {
		return errors.New("balance overflow")
	}
	a.balance += amount
	return nil
}

// Withdraw subtracts a positive amount when sufficient funds exist.
func (a *Account) Withdraw(amount int64) error {
	if amount <= 0 {
		return ErrInvalidAmount
	}
	if amount > a.balance {
		return ErrInsufficientFunds
	}
	a.balance -= amount
	return nil
}
