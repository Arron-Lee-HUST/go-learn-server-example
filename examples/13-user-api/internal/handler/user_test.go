package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/user-api/internal/domain"
	"example.com/user-api/internal/service"
	"github.com/gin-gonic/gin"
)

type memoryUsers struct { next int64; users map[int64]domain.User }
func newMemoryUsers()*memoryUsers{return &memoryUsers{next:1,users:map[int64]domain.User{}}}
func(m *memoryUsers)Create(_ context.Context,u domain.User)(domain.User,error){for _,old:=range m.users{if old.Email==u.Email{return domain.User{},service.ErrEmailExists}};u.ID=m.next;m.next++;m.users[u.ID]=u;return u,nil}
func(m *memoryUsers)GetByID(_ context.Context,id int64)(domain.User,error){u,ok:=m.users[id];if !ok{return domain.User{},service.ErrNotFound};return u,nil}
func(m *memoryUsers)List(_ context.Context,p,s int)([]domain.User,int64,error){out:=make([]domain.User,0);for _,u:=range m.users{out=append(out,u)};return out,int64(len(out)),nil}
func(m *memoryUsers)Update(_ context.Context,u domain.User)(domain.User,error){if _,ok:=m.users[u.ID];!ok{return domain.User{},service.ErrNotFound};m.users[u.ID]=u;return u,nil}
func(m *memoryUsers)Delete(_ context.Context,id int64)error{if _,ok:=m.users[id];!ok{return service.ErrNotFound};delete(m.users,id);return nil}

func TestUserHTTPFlow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s:=service.NewUserService(newMemoryUsers())
	r:=gin.New()
	NewUserHandler(s).Register(r)
	create:=httptest.NewRequest(http.MethodPost,"/api/v1/users",strings.NewReader(`{"name":"Alice","email":"alice@example.com"}`))
	create.Header.Set("Content-Type","application/json")
	rec:=httptest.NewRecorder();r.ServeHTTP(rec,create)
	if rec.Code!=http.StatusCreated {t.Fatalf("create status=%d body=%s",rec.Code,rec.Body.String())}

	duplicate:=httptest.NewRequest(http.MethodPost,"/api/v1/users",strings.NewReader(`{"name":"Another","email":"alice@example.com"}`))
	duplicate.Header.Set("Content-Type","application/json")
	duplicateRec:=httptest.NewRecorder();r.ServeHTTP(duplicateRec,duplicate)
	if duplicateRec.Code!=http.StatusConflict {t.Fatalf("duplicate status=%d body=%s",duplicateRec.Code,duplicateRec.Body.String())}

	get:=httptest.NewRequest(http.MethodGet,"/api/v1/users/1",nil)
	rec=httptest.NewRecorder();r.ServeHTTP(rec,get)
	if rec.Code!=http.StatusOK || !strings.Contains(rec.Body.String(),"alice@example.com"){t.Fatalf("get status=%d body=%s",rec.Code,rec.Body.String())}

	missing:=httptest.NewRequest(http.MethodGet,"/api/v1/users/999",nil)
	rec=httptest.NewRecorder();r.ServeHTTP(rec,missing)
	if rec.Code!=http.StatusNotFound {t.Fatalf("missing status=%d body=%s",rec.Code,rec.Body.String())}
}
