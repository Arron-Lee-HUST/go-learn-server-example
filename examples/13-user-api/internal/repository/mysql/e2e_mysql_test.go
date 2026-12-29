package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"example.com/user-api/internal/auth"
	"example.com/user-api/internal/domain"
	"example.com/user-api/internal/handler"
	"example.com/user-api/internal/service"
	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
)

func TestMySQLHTTPRegistrationLoginAndOwnership(t *testing.T) {
	dsn:=os.Getenv("MYSQL_TEST_DSN")
	if dsn=="" { t.Skip("set MYSQL_TEST_DSN to run MySQL HTTP end-to-end test") }
	db,err:=sql.Open("mysql",dsn);if err!=nil{t.Fatal(err)}
	defer db.Close()
	ctx,cancel:=context.WithTimeout(context.Background(),15*time.Second);defer cancel()
	if err:=db.PingContext(ctx);err!=nil{t.Fatal(err)}
	if err:=Migrate(ctx,db);err!=nil{t.Fatal(err)}
	repo:=NewUserRepository(db)
	tokens,err:=auth.NewTokenManager([]byte("0123456789abcdef0123456789abcdef"),"integration-issuer","integration-client",time.Hour);if err!=nil{t.Fatal(err)}
	gin.SetMode(gin.TestMode)
	router:=gin.New();router.Use(handler.MaxBodyBytes(1<<20))
	handler.NewAuthHandler(auth.NewService(repo,tokens)).Register(router)
	handler.NewUserHandler(service.NewUserService(repo),tokens).Register(router)

	email:=fmt.Sprintf("http-e2e-%d@example.com",time.Now().UnixNano())
	register:=httptest.NewRecorder()
	req:=httptest.NewRequest(http.MethodPost,"/api/v1/auth/register",strings.NewReader(fmt.Sprintf("{\"name\":\"E2E Alice\",\"email\":%q,\"password\":\"correct-horse-battery-staple\"}",email)))
	req.Header.Set("Content-Type","application/json");router.ServeHTTP(register,req)
	if register.Code!=http.StatusCreated{t.Fatalf("register status=%d body=%s",register.Code,register.Body.String())}
	var registration map[string]any
	if err:=json.Unmarshal(register.Body.Bytes(),&registration);err!=nil{t.Fatal(err)}
	data,ok:=registration["data"].(map[string]any);if !ok{t.Fatalf("missing user data: %#v",registration)}
	userID:=int64(data["id"].(float64))
	token,ok:=registration["access_token"].(string);if !ok||token==""{t.Fatal("missing access token")}
	defer db.ExecContext(context.Background(),"DELETE FROM users WHERE id=?",userID)

	login:=httptest.NewRecorder()
	req=httptest.NewRequest(http.MethodPost,"/api/v1/auth/login",strings.NewReader(fmt.Sprintf("{\"email\":%q,\"password\":\"correct-horse-battery-staple\"}",email)))
	req.Header.Set("Content-Type","application/json");router.ServeHTTP(login,req)
	if login.Code!=http.StatusOK{t.Fatalf("login status=%d body=%s",login.Code,login.Body.String())}

	owner:=httptest.NewRecorder()
	req=httptest.NewRequest(http.MethodGet,fmt.Sprintf("/api/v1/users/%d",userID),nil);req.Header.Set("Authorization","Bearer "+token);router.ServeHTTP(owner,req)
	if owner.Code!=http.StatusOK{t.Fatalf("owner access status=%d body=%s",owner.Code,owner.Body.String())}

	foreignToken,err:=tokens.Issue(userID+1000000,time.Now());if err!=nil{t.Fatal(err)}
	foreign:=httptest.NewRecorder()
	req=httptest.NewRequest(http.MethodGet,fmt.Sprintf("/api/v1/users/%d",userID),nil);req.Header.Set("Authorization","Bearer "+foreignToken);router.ServeHTTP(foreign,req)
	if foreign.Code!=http.StatusNotFound{t.Fatalf("cross-account status=%d want 404",foreign.Code)}
	_ = domain.User{}
}
