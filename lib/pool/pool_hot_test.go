package pool

import (
	"sync/atomic"
	"testing"
)

func TestMapAllocatesNothingPerItem(t *testing.T) {
	allocs := func(items, size int) float64 {
		in, out := make([]int, items), make([]int, items)
		var closed atomic.Int32
		return testing.AllocsPerRun(20, func() {
			Map(in, out, size, func() (*square, error) { return &square{closed: &closed}, nil })
		})
	}
	for _, size := range []int{1, 4} {
		small, large := allocs(1_000, size), allocs(100_000, size)
		if large != small {
			t.Fatalf("%d workers: Map allocates %v times for 1,000 items and %v for 100,000, want the same", size, small, large)
		}
	}
}

func BenchmarkMap(b *testing.B) {
	in, out := make([]int, 10_000), make([]int, 10_000)
	var closed atomic.Int32
	b.ReportAllocs()
	for b.Loop() {
		Map(in, out, 4, func() (*square, error) { return &square{closed: &closed}, nil })
	}
}
