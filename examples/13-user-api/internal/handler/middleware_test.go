package handler

import (
	"bytes"
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequestIDGeneratedAndReturned(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r:=gin.New()
	r.Use(RequestID())
	r.GET("/",func(c *gin.Context){ c.Status(204) })
	w:=httptest.NewRecorder(); r.ServeHTTP(w,httptest.NewRequest("GET","/",nil))
	if w.Header().Get(RequestIDHeader)=="" { t.Fatal("expected generated request id") }
}

func TestRequestIDPreservesBoundedIncomingValue(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r:=gin.New(); r.Use(RequestID()); r.GET("/",func(c *gin.Context){ c.Status(204) })
	req:=httptest.NewRequest("GET","/",nil); req.Header.Set(RequestIDHeader,"trace-123")
	w:=httptest.NewRecorder(); r.ServeHTTP(w,req)
	if got:=w.Header().Get(RequestIDHeader); got!="trace-123" { t.Fatalf("request id=%q",got) }
}

func TestMaxBodyBytesRejectsOversizedBodyAtReader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r:=gin.New(); r.Use(MaxBodyBytes(4))
	r.POST("/",func(c *gin.Context){ _,err:=io.ReadAll(c.Request.Body); if err!=nil { c.Status(413); return }; c.Status(204) })
	w:=httptest.NewRecorder(); r.ServeHTTP(w,httptest.NewRequest("POST","/",bytes.NewBufferString("12345")))
	if w.Code!=413 { t.Fatalf("status=%d want 413",w.Code) }
}

func TestAccessLogDoesNotPanic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r:=gin.New(); r.Use(RequestID(),AccessLog(slog.New(slog.NewTextHandler(io.Discard,nil))))
	r.GET("/",func(c *gin.Context){ c.Status(204) })
	w:=httptest.NewRecorder(); r.ServeHTTP(w,httptest.NewRequest("GET","/",nil))
	if w.Code!=204 { t.Fatalf("status=%d",w.Code) }
}
