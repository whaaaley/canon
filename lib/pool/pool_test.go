package pool

import (
	"errors"
	"sync/atomic"
	"testing"

	"github.com/whaaaley/canon/lib/safe"
)

type square struct {
	closed *atomic.Int32
	seen   int
}

func (s *square) Do(in int) int {
	s.seen++
	return in * in
}

func (s *square) Close() { s.closed.Add(1) }

func TestMap(t *testing.T) {
	t.Run("keeps each result at its item's index with many workers", func(t *testing.T) {
		in := make([]int, 10_000)
		for i := range in {
			in[i] = i
		}
		out := make([]int, len(in))
		var closed atomic.Int32
		started := 0
		err := Map(in, out, 8, func() (*square, error) {
			started++
			return &square{closed: &closed}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		for i, got := range out {
			if got != i*i {
				t.Fatalf("out[%d] = %d, want %d", i, got, i*i)
			}
		}
		if started != 8 || closed.Load() != 8 {
			t.Fatalf("started %d and closed %d workers, want 8 and 8", started, closed.Load())
		}
	})

	t.Run("runs a small input on one worker", func(t *testing.T) {
		var closed atomic.Int32
		started := 0
		in, out := []int{1, 2, 3}, make([]int, 3)
		if err := Map(in, out, 8, func() (*square, error) {
			started++
			return &square{closed: &closed}, nil
		}); err != nil {
			t.Fatal(err)
		}
		if started != 1 || out[2] != 9 {
			t.Fatalf("started %d workers, out %v", started, out)
		}
	})

	t.Run("closes the workers it started when one fails to start", func(t *testing.T) {
		var closed atomic.Int32
		started := 0
		want := errors.New("no reader")
		in := make([]int, 1_000)
		err := Map(in, make([]int, len(in)), 4, func() (*square, error) {
			started++
			if started == 3 {
				return nil, want
			}
			return &square{closed: &closed}, nil
		})
		if !errors.Is(err, want) || closed.Load() != 2 {
			t.Fatalf("err = %v, closed %d, want %v and 2", err, closed.Load(), want)
		}
	})

	t.Run("refuses out of a different length", func(t *testing.T) {
		if err := Map([]int{1}, nil, 1, func() (*square, error) { return &square{}, nil }); !errors.Is(err, errLengths) {
			t.Fatalf("err = %v", err)
		}
	})
}

type faulty struct{ at int }

func (f faulty) Do(in int) int {
	if in == f.at {
		var m map[int]int
		m[in] = in
	}
	return in
}

func (faulty) Close() {}

func TestMapRecovers(t *testing.T) {
	for _, size := range []int{1, 8} {
		in := make([]int, 5_000)
		for i := range in {
			in[i] = i
		}
		err := Map(in, make([]int, len(in)), size, func() (faulty, error) { return faulty{at: 4_321}, nil })
		var p *safe.Panic
		if !errors.As(err, &p) {
			t.Fatalf("size %d: err = %v, want the worker's panic as an error", size, err)
		}
	}
}

func TestSize(t *testing.T) {
	if got := Size(10, 256); got != 1 {
		t.Fatalf("Size(10, 256) = %d, want 1", got)
	}
}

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

func TestMapStartsNoWorkerForNoItems(t *testing.T) {
	started := 0
	err := Map[int, int](nil, nil, 4, func() (*square, error) {
		started++
		return &square{closed: &atomic.Int32{}}, nil
	})
	if err != nil || started != 0 {
		t.Fatalf("Map of no items: err = %v, started %d workers, want none", err, started)
	}
}
