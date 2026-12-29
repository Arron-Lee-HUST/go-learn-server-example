package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	_ "net/http/pprof"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:6060", "pprof listen address (keep it private)")
	flag.Parse()

	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	fmt.Printf("Go=%s CPUs=%d GOMAXPROCS=%d Goroutines=%d HeapAlloc=%d NumGC=%d\n",
		runtime.Version(), runtime.NumCPU(), runtime.GOMAXPROCS(0),
		runtime.NumGoroutine(), stats.HeapAlloc, stats.NumGC)

	server := &http.Server{Addr: *addr, ReadHeaderTimeout: 3 * time.Second}
	go func() {
		log.Printf("pprof listening on http://%s/debug/pprof/", *addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("pprof server: %v", err)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
