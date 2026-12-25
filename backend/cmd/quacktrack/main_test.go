package main

import (
	"context"
	"testing"
	"time"
)

func TestRunPeriodicallyRepeatsUntilCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runs := 0
	done := make(chan struct{})
	go func() {
		defer close(done)
		runPeriodically(ctx, time.Millisecond, time.Millisecond, func(context.Context) {
			runs++
			if runs == 3 {
				cancel()
			}
		})
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("runPeriodically did not stop after cancellation")
	}
	if runs != 3 {
		t.Fatalf("runs = %d, want 3", runs)
	}
}
