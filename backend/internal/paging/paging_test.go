package paging

import (
	"math"
	"testing"
)

func TestClampKeepsTheOffsetInRange(t *testing.T) {
	for _, requested := range []int{math.MaxInt, math.MaxInt / 10, math.MinInt} {
		page, size := Clamp(requested, 100, 20, 100)
		if offset := page * size; offset < 0 || offset > math.MaxInt32 {
			t.Fatalf("Clamp(%d) = %d, %d, giving offset %d", requested, page, size, offset)
		}
	}
	if page, size := Clamp(3, 0, 20, 100); page != 3 || size != 20 {
		t.Fatalf("Clamp(3, 0) = %d, %d, want 3, 20", page, size)
	}
}
