package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"example.com/user-api/internal/auth"
	"github.com/gin-gonic/gin"
)

func TestAuthRequiredRejectsMissingAndExpiredToken(t *testing.T){
	gin.SetMode(gin.TestMode)
	manager,err:=auth.NewTokenManager([]byte("0123456789abcdef0123456789abcdef"),"issuer","audience",time.Second);if err!=nil{t.Fatal(err)}
	r:=gin.New();r.GET("/private",AuthRequired(manager),func(c *gin.Context){c.Status(http.StatusNoContent)})
	w:=httptest.NewRecorder();r.ServeHTTP(w,httptest.NewRequest("GET","/private",nil))
	if w.Code!=http.StatusUnauthorized{t.Fatalf("missing token status=%d",w.Code)}
	token,_:=manager.Issue(1,time.Now().Add(-time.Hour))
	req:=httptest.NewRequest("GET","/private",nil);req.Header.Set("Authorization","Bearer "+token)
	w=httptest.NewRecorder();r.ServeHTTP(w,req)
	if w.Code!=http.StatusUnauthorized{t.Fatalf("expired token status=%d",w.Code)}
}
