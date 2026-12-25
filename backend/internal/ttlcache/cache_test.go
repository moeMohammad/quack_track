package ttlcache

import (
	"context"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestGetOrLoadWithoutTTLSharesTheLoadButKeepsNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cache := New[int](0)
		loads := 0
		load := func(context.Context) (int, error) {
			loads++
			time.Sleep(time.Second)
			return loads, nil
		}

		var wg sync.WaitGroup
		for range 3 {
			wg.Go(func() {
				if got, err := cache.GetOrLoad(t.Context(), "key", 0, load); got != 1 || err != nil {
					t.Errorf("concurrent load = %d, %v; want 1, nil", got, err)
				}
			})
		}
		wg.Wait()

		if got, err := cache.GetOrLoad(t.Context(), "key", 0, load); got != 2 || err != nil {
			t.Errorf("later load = %d, %v; want 2, nil", got, err)
		}
	})
}
