package main

import "testing"

func TestRunSafeCounter(t *testing.T) {
	if got, want := runSafeCounter(8, 10000), 80000; got != want {
		t.Fatalf("counter = %d, want %d", got, want)
	}
}
