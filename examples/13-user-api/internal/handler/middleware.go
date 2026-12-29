package handler

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const RequestIDHeader = "X-Request-ID"

type statusWriter struct { gin.ResponseWriter; status int }
func (w *statusWriter) WriteHeader(code int) { w.status=code; w.ResponseWriter.WriteHeader(code) }
func (w *statusWriter) WriteHeaderNow() { if w.status==0 { w.status=http.StatusOK }; w.ResponseWriter.WriteHeaderNow() }
func (w *statusWriter) Write(data []byte) (int,error) { if w.status==0 { w.status=http.StatusOK }; return w.ResponseWriter.Write(data) }

func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id:=c.GetHeader(RequestIDHeader)
		if len(id)>128 { id="" }
		if id=="" { var b [16]byte; if _,err:=rand.Read(b[:]);err!=nil { id="request-id-unavailable" } else { id=hex.EncodeToString(b[:]) } }
		c.Set("request_id",id)
		c.Writer.Header().Set(RequestIDHeader,id)
		c.Next()
	}
}

func AccessLog(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start:=time.Now()
		sw:=&statusWriter{ResponseWriter:c.Writer}
		c.Writer=sw
		c.Next()
		status:=sw.status
		if status==0 { status=http.StatusOK }
		requestID,_:=c.Get("request_id")
		logger.Info("http request",
			"request_id",requestID,
			"method",c.Request.Method,
			"path",c.Request.URL.Path,
			"status",status,
			"duration_ms",time.Since(start).Milliseconds(),
		)
	}
}

func MaxBodyBytes(limit int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body=http.MaxBytesReader(c.Writer,c.Request.Body,limit)
		c.Next()
	}
}
