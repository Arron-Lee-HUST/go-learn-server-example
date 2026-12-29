package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/user-api/internal/auth"
	"example.com/user-api/internal/domain"
	"example.com/user-api/internal/service"
	"github.com/gin-gonic/gin"
)

type e2eStore struct { next int64; users map[int64]domain.User; accounts map[string]auth.Account }
func newE2EStore()*e2eStore{return &e2eStore{next:1,users:map[int64]domain.User{},accounts:map[string]auth.Account{}}}
func(s *e2eStore)Create(_ context.Context,u domain.User)(domain.User,error){return domain.User{},fmt.Errorf("legacy create is disabled")}
func(s *e2eStore)GetByID(_ context.Context,id int64)(domain.User,error){u,ok:=s.users[id];if !ok{return domain.User{},service.ErrNotFound};return u,nil}
func(s *e2eStore)List(_ context.Context,p,n int)([]domain.User,int64,error){return nil,0,nil}
func(s *e2eStore)Update(_ context.Context,u domain.User)(domain.User,error){if _,ok:=s.users[u.ID];!ok{return domain.User{},service.ErrNotFound};s.users[u.ID]=u;return u,nil}
func(s *e2eStore)Delete(_ context.Context,id int64)error{if _,ok:=s.users[id];!ok{return service.ErrNotFound};delete(s.users,id);return nil}
func(s *e2eStore)CreateAccount(_ context.Context,name,email,hash string)(domain.User,error){
	if _,ok:=s.accounts[email];ok{return domain.User{},auth.ErrEmailExists}
	u:=domain.User{ID:s.next,Name:name,Email:email};s.next++;s.users[u.ID]=u
	s.accounts[email]=auth.Account{ID:u.ID,Name:name,Email:email,PasswordHash:hash};return u,nil
}
func(s *e2eStore)FindAccountByEmail(_ context.Context,email string)(auth.Account,error){a,ok:=s.accounts[email];if !ok{return auth.Account{},auth.ErrInvalidCredentials};return a,nil}

func TestHTTPRegisterLoginAndOwnershipFlow(t *testing.T){
	gin.SetMode(gin.TestMode)
	store:=newE2EStore()
	tokens,err:=auth.NewTokenManager([]byte("0123456789abcdef0123456789abcdef"),"user-api","test-client",time.Hour);if err!=nil{t.Fatal(err)}
	r:=gin.New();r.Use(RequestID(),MaxBodyBytes(1<<20))
	NewAuthHandler(auth.NewService(store,tokens)).Register(r)
	NewUserHandler(service.NewUserService(store),tokens).Register(r)

	register:=httptest.NewRecorder()
	req:=httptest.NewRequest(http.MethodPost,"/api/v1/auth/register",strings.NewReader(`{"name":"Alice","email":"alice@example.com","password":"correct-horse-battery-staple"}`))
	req.Header.Set("Content-Type","application/json");r.ServeHTTP(register,req)
	if register.Code!=http.StatusCreated{t.Fatalf("register status=%d body=%s",register.Code,register.Body.String())}
	var registration struct{Data domain.User `json:"data"`;Token string `json:"access_token"`}
	if err:=json.Unmarshal(register.Body.Bytes(),&registration);err!=nil{t.Fatal(err)}
	if registration.Token=="" || registration.Data.ID==0{t.Fatal("registration did not return user and token")}

	profile:=httptest.NewRecorder()
	req=httptest.NewRequest(http.MethodGet,fmt.Sprintf("/api/v1/users/%d",registration.Data.ID),nil)
	req.Header.Set("Authorization","Bearer "+registration.Token);r.ServeHTTP(profile,req)
	if profile.Code!=http.StatusOK{t.Fatalf("owner profile status=%d body=%s",profile.Code,profile.Body.String())}

	login:=httptest.NewRecorder()
	req=httptest.NewRequest(http.MethodPost,"/api/v1/auth/login",strings.NewReader(`{"email":"alice@example.com","password":"correct-horse-battery-staple"}`))
	req.Header.Set("Content-Type","application/json");r.ServeHTTP(login,req)
	if login.Code!=http.StatusOK{t.Fatalf("login status=%d body=%s",login.Code,login.Body.String())}

	otherToken,_:=tokens.Issue(999,time.Now())
	cross:=httptest.NewRecorder()
	req=httptest.NewRequest(http.MethodGet,fmt.Sprintf("/api/v1/users/%d",registration.Data.ID),nil)
	req.Header.Set("Authorization","Bearer "+otherToken);r.ServeHTTP(cross,req)
	if cross.Code!=http.StatusNotFound{t.Fatalf("cross-account status=%d",cross.Code)}
}
