package auth

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"example.com/user-api/internal/domain"
)

var (
 ErrEmailExists = errors.New("email already exists")
 ErrInvalidRegistration = errors.New("invalid registration")
)

var dummyPasswordHash = func() string {
	hash, err := HashPassword("timing-equalization-password")
	if err != nil { panic(err) }
	return hash
}()

type Account struct { ID int64; Name, Email, PasswordHash string }

type AccountRepository interface {
	CreateAccount(context.Context, string, string, string) (domain.User,error)
	FindAccountByEmail(context.Context,string) (Account,error)
}

type Service struct { repo AccountRepository; tokens *TokenManager }

func NewService(repo AccountRepository,tokens *TokenManager)*Service{return &Service{repo:repo,tokens:tokens}}

func(s *Service)Register(ctx context.Context,name,email,password string)(domain.User,string,error){
	name=strings.TrimSpace(name);email=strings.ToLower(strings.TrimSpace(email))
	if len([]rune(name))<2 || len([]rune(name))>50 || len(email)>254 || len(password)<12 || len(password)>72 {return domain.User{},"",ErrInvalidRegistration}
	address,err:=mail.ParseAddress(email);if err!=nil || address.Address!=email{return domain.User{},"",ErrInvalidRegistration}
	hash,err:=HashPassword(password);if err!=nil{return domain.User{},"",err}
	user,err:=s.repo.CreateAccount(ctx,name,email,hash)
	if errors.Is(err,ErrEmailExists){return domain.User{},"",ErrEmailExists}
	if err!=nil{return domain.User{},"",err}
	token,err:=s.tokens.Issue(user.ID,nowUTC())
	return user,token,err
}

func(s *Service)Login(ctx context.Context,email,password string)(domain.User,string,error){
	account,err:=s.repo.FindAccountByEmail(ctx,strings.ToLower(strings.TrimSpace(email)))
	// The same error is returned for an unknown email and a wrong password.
	if errors.Is(err,ErrInvalidCredentials) { _ = VerifyPassword(dummyPasswordHash,password); return domain.User{},"",ErrInvalidCredentials }; if err!=nil { return domain.User{},"",err }; if !VerifyPassword(account.PasswordHash,password) { return domain.User{},"",ErrInvalidCredentials }
	token,err:=s.tokens.Issue(account.ID,nowUTC())
	return domain.User{ID:account.ID,Name:account.Name,Email:account.Email},token,err
}

func nowUTC() time.Time { return time.Now().UTC() }
