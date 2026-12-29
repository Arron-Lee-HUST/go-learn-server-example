package auth

import (
	"context"
	"testing"
	"time"

	"example.com/user-api/internal/domain"
)

type fakeAccounts struct { byEmail map[string]Account; next int64 }
func(f *fakeAccounts)CreateAccount(_ context.Context,name,email,hash string)(domain.User,error){
	if _,ok:=f.byEmail[email];ok{return domain.User{},ErrEmailExists}
	u:=domain.User{ID:f.next,Name:name,Email:email};f.next++
	f.byEmail[email]=Account{ID:u.ID,Name:name,Email:email,PasswordHash:hash};return u,nil
}
func(f *fakeAccounts)FindAccountByEmail(_ context.Context,email string)(Account,error){a,ok:=f.byEmail[email];if !ok{return Account{},ErrInvalidCredentials};return a,nil}

func TestRegisterLoginAndGenericFailure(t *testing.T){
	manager,err:=NewTokenManager([]byte("0123456789abcdef0123456789abcdef"),"issuer","audience",time.Hour);if err!=nil{t.Fatal(err)}
	repo:=&fakeAccounts{byEmail:map[string]Account{},next:1};svc:=NewService(repo,manager)
	user,token,err:=svc.Register(context.Background(),"Alice","Alice@example.com","correct-horse-battery-staple")
	if err!=nil{t.Fatal(err)}
	if user.Email!="alice@example.com" || token==""{t.Fatalf("registration result=%+v token missing",user)}
	if _,_,err:=svc.Register(context.Background(),"Alice","alice@example.com","correct-horse-battery-staple");err!=ErrEmailExists{t.Fatalf("duplicate error=%v",err)}
	_,loginToken,err:=svc.Login(context.Background(),"alice@example.com","correct-horse-battery-staple")
	if err!=nil || loginToken==""{t.Fatalf("login token=%q err=%v",loginToken,err)}
	if _,_,err:=svc.Login(context.Background(),"missing@example.com","incorrect-password");err!=ErrInvalidCredentials{t.Fatalf("unknown account error=%v",err)}
	if _,_,err:=svc.Login(context.Background(),"alice@example.com","incorrect-password");err!=ErrInvalidCredentials{t.Fatalf("wrong password error=%v",err)}
}
