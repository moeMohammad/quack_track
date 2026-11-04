package main

import (
	"context"
	"slices"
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

func TestDefaultConfigPathsUseBackendEnv(t *testing.T) {
	paths := defaultConfigPaths()
	for _, forbidden := range []string{"backend-go/.env", "../backend-go/.env", "legacy/backend/.env", "../legacy/backend/.env"} {
		if slices.Contains(paths, forbidden) {
			t.Fatalf("defaultConfigPaths() = %#v, should not read legacy backend env path %q", paths, forbidden)
		}
	}
	for _, required := range []string{".env", "backend/.env", "../backend/.env"} {
		if !slices.Contains(paths, required) {
			t.Fatalf("defaultConfigPaths() = %#v, missing %q", paths, required)
		}
	}
}
