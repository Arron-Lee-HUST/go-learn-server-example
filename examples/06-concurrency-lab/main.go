package main

import (
	"context"
	"flag"
	"fmt"
	"sync"
	"time"
)

func main() {
	mode := flag.String("mode", "safe", "safe, cancel, race, or deadlock")
	flag.Parse()

	switch *mode {
	case "safe":
		fmt.Printf("safe counter = %d\n", runSafeCounter(8, 10000))
	case "cancel":
		runCancellation()
	case "race":
		runRaceDemo()
	case "deadlock":
		runDeadlockDemo()
	default:
		fmt.Printf("unknown mode %q; choose safe, cancel, race, or deadlock\n", *mode)
	}
}

func runSafeCounter(workers, iterations int) int {
	var mu sync.Mutex
	var wg sync.WaitGroup
	count := 0
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				mu.Lock()
				count++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return count
}

func runCancellation() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-ctx.Done():
				fmt.Println("worker stopped:", ctx.Err())
				return
			case <-time.After(100 * time.Millisecond):
				fmt.Println("worker is working")
			}
		}
	}()
	time.Sleep(250 * time.Millisecond)
	cancel()
	<-done
	fmt.Println("all workers exited")
}

func runRaceDemo() {
	var wg sync.WaitGroup
	count := 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10000; j++ {
				count++ // Intentionally unsafe: run with -race to observe the report.
			}
		}()
	}
	wg.Wait()
	fmt.Println("racy counter:", count)
}

func runDeadlockDemo() {
	ch := make(chan int)
	fmt.Println("sending without a receiver; the runtime should report a deadlock")
	ch <- 1 // Intentionally blocks forever.
}
