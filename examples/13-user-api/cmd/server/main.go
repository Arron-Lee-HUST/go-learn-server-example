package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"example.com/user-api/internal/config"
	"example.com/user-api/internal/auth"
	"example.com/user-api/internal/handler"
	mysqlrepo "example.com/user-api/internal/repository/mysql"
	"example.com/user-api/internal/service"
	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
)

func main() {
	cfg, err := config.Load()
	if err != nil { log.Fatal(err) }

	db, err := sql.Open("mysql", cfg.DSN)
	if err != nil { log.Fatalf("open MySQL: %v", err) }
	defer db.Close()
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(3*time.Minute)

	startupCtx, startupCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer startupCancel()
	if err := db.PingContext(startupCtx); err != nil { log.Fatalf("connect MySQL: %v", err) }
	if cfg.AutoMigrate {
		if err := mysqlrepo.Migrate(startupCtx, db); err != nil { log.Fatalf("migrate database: %v", err) }
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	router := gin.New()
	router.Use(handler.RequestID(), handler.AccessLog(logger), handler.MaxBodyBytes(1<<20), gin.Recovery())
	repository := mysqlrepo.NewUserRepository(db)
	tokens, err := auth.NewTokenManager([]byte(cfg.JWTSecret), cfg.JWTIssuer, cfg.JWTAudience, cfg.JWTTTL)
	if err != nil { log.Fatalf("configure JWT: %v", err) }
	authService := auth.NewService(repository, tokens)
	handler.NewAuthHandler(authService).Register(router)
	userService := service.NewUserService(repository)
	userHandler := handler.NewUserHandler(userService, tokens)
	router.GET("/health/live", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status":"alive"}) })
	router.GET("/health/ready", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil { c.JSON(http.StatusServiceUnavailable, gin.H{"status":"not_ready"}); return }
		c.JSON(http.StatusOK, gin.H{"status":"ready"})
	})
	userHandler.Register(router)

	server := &http.Server{Addr:cfg.Addr, Handler:router, ReadHeaderTimeout:cfg.ReadTimeout, ReadTimeout:cfg.ReadTimeout, WriteTimeout:cfg.WriteTimeout, IdleTimeout:cfg.IdleTimeout}
	serverErr := make(chan error, 1)
	go func() { log.Printf("HTTP server listening on %s", cfg.Addr); serverErr <- server.ListenAndServe() }()

	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) { log.Fatalf("HTTP server: %v", err) }
	case <-signalCtx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil { log.Printf("graceful shutdown failed: %v", err); _ = server.Close() }
		if err := <-serverErr; err != nil && !errors.Is(err, http.ErrServerClosed) { log.Printf("HTTP server stopped with error: %v", err) }
	}
}
