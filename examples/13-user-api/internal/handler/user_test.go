package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"example.com/user-api/internal/auth"
	"example.com/user-api/internal/domain"
	"example.com/user-api/internal/service"
	"github.com/gin-gonic/gin"
)

type memoryUsers struct { users map[int64]domain.User }
func(m *memoryUsers)Create(_ context.Context,u domain.User)(domain.User,error){return domain.User{},nil}
func(m *memoryUsers)GetByID(_ context.Context,id int64)(domain.User,error){u,ok:=m.users[id];if !ok{return domain.User{},service.ErrNotFound};return u,nil}
func(m *memoryUsers)List(_ context.Context,p,s int)([]domain.User,int64,error){return nil,0,nil}
func(m *memoryUsers)Update(_ context.Context,u domain.User)(domain.User,error){if _,ok:=m.users[u.ID];!ok{return domain.User{},service.ErrNotFound};m.users[u.ID]=u;return u,nil}
func(m *memoryUsers)Delete(_ context.Context,id int64)error{if _,ok:=m.users[id];!ok{return service.ErrNotFound};delete(m.users,id);return nil}

func TestUserRoutesRequireAuthenticationAndOwnership(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo:=&memoryUsers{users:map[int64]domain.User{1:{ID:1,Name:"Alice",Email:"alice@example.com"}}}
	manager,err:=auth.NewTokenManager([]byte("0123456789abcdef0123456789abcdef"),"issuer","audience",time.Hour);if err!=nil{t.Fatal(err)}
	r:=gin.New();NewUserHandler(service.NewUserService(repo),manager).Register(r)

	unauth:=httptest.NewRecorder();r.ServeHTTP(unauth,httptest.NewRequest(http.MethodGet,"/api/v1/users/1",nil))
	if unauth.Code!=http.StatusUnauthorized{t.Fatalf("unauthenticated status=%d",unauth.Code)}

	token,err:=manager.Issue(2,time.Now());if err!=nil{t.Fatal(err)}
	req:=httptest.NewRequest(http.MethodGet,"/api/v1/users/1",nil);req.Header.Set("Authorization","Bearer "+token)
	w:=httptest.NewRecorder();r.ServeHTTP(w,req)
	if w.Code!=http.StatusNotFound{t.Fatalf("cross-account access status=%d body=%s",w.Code,w.Body.String())}

	token,err=manager.Issue(1,time.Now());if err!=nil{t.Fatal(err)}
	req=httptest.NewRequest(http.MethodGet,"/api/v1/users/1",nil);req.Header.Set("Authorization","Bearer "+token)
	w=httptest.NewRecorder();r.ServeHTTP(w,req)
	if w.Code!=http.StatusOK{t.Fatalf("owner access status=%d body=%s",w.Code,w.Body.String())}
}
