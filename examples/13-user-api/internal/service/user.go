package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"example.com/user-api/internal/domain"
)

var (
	ErrInvalidUser = errors.New("invalid user")
	ErrNotFound    = errors.New("user not found")
	ErrEmailExists = errors.New("email already exists")
	ErrInvalidPage = errors.New("pagination offset is too large")
)

type UserRepository interface {
	Create(context.Context, domain.User) (domain.User, error)
	GetByID(context.Context, int64) (domain.User, error)
	List(context.Context, int, int) ([]domain.User, int64, error)
	Update(context.Context, domain.User) (domain.User, error)
	Delete(context.Context, int64) error
}

type UserService struct { repo UserRepository }

func NewUserService(repo UserRepository) *UserService { return &UserService{repo: repo} }

func (s *UserService) Create(ctx context.Context, name, email string) (domain.User, error) {
	name = strings.TrimSpace(name)
	email = strings.ToLower(strings.TrimSpace(email))
	if !validUser(name, email) {
		return domain.User{}, ErrInvalidUser
	}
	user, err := s.repo.Create(ctx, domain.User{Name: name, Email: email})
	if errors.Is(err, ErrEmailExists) { return domain.User{}, ErrEmailExists }
	if err != nil { return domain.User{}, fmt.Errorf("create user: %w", err) }
	return user, nil
}

func (s *UserService) Get(ctx context.Context, id int64) (domain.User, error) {
	if id <= 0 { return domain.User{}, ErrInvalidUser }
	user, err := s.repo.GetByID(ctx, id)
	if err != nil { return domain.User{}, fmt.Errorf("get user: %w", err) }
	return user, nil
}

func (s *UserService) List(ctx context.Context, page, pageSize int) ([]domain.User, int64, error) {
	if page < 1 { page = 1 }
	if pageSize < 1 { pageSize = 10 }
	if pageSize > 100 { pageSize = 100 }
	if page > int(^uint(0)>>1)/pageSize { return nil, 0, ErrInvalidPage }
	users, total, err := s.repo.List(ctx, page, pageSize)
	if err != nil { return nil, 0, fmt.Errorf("list users: %w", err) }
	return users, total, nil
}

func (s *UserService) Update(ctx context.Context, id int64, name, email string) (domain.User, error) {
	name = strings.TrimSpace(name)
	email = strings.ToLower(strings.TrimSpace(email))
	if id <= 0 || !validUser(name, email) {
		return domain.User{}, ErrInvalidUser
	}
	user, err := s.repo.Update(ctx, domain.User{ID:id, Name:name, Email:email})
	if err != nil { return domain.User{}, fmt.Errorf("update user: %w", err) }
	return user, nil
}

func (s *UserService) Delete(ctx context.Context, id int64) error {
	if id <= 0 { return ErrInvalidUser }
	if err := s.repo.Delete(ctx, id); err != nil { return fmt.Errorf("delete user: %w", err) }
	return nil
}

func validUser(name, email string) bool {
	if len([]rune(name)) < 2 || len([]rune(name)) > 50 || len(email) > 254 { return false }
	address, err := mail.ParseAddress(email)
	return err == nil && address.Address == email
}
