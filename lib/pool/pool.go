package pool

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/whaaaley/canon/lib/safe"
)

type Worker[In, Out any] interface {
	Do(in In) Out
	Close()
}

const batch = 64

var errLengths = errors.New("pool: in and out differ in length")

func Size(items, perWorker int) int {
	return max(1, min(runtime.GOMAXPROCS(0), items/max(1, perWorker)))
}

func Map[In, Out any, W Worker[In, Out]](in []In, out []Out, size int, start func() (W, error)) error {
	if len(in) != len(out) {
		return errLengths
	}
	if len(in) == 0 {
		return nil
	}
	workers, err := startWorkers(start, max(1, min(size, batches(len(in)))))
	defer closeWorkers(workers)
	if err != nil {
		return err
	}
	if len(workers) == 1 {
		return safe.Do(func() error {
			run(workers[0], in, out)
			return nil
		})
	}
	return share(workers, in, out)
}

func share[In, Out any, W Worker[In, Out]](workers []W, in []In, out []Out) error {
	var queue queue
	var failure failure
	var group sync.WaitGroup
	for _, w := range workers {
		group.Go(func() {
			err := safe.Do(func() error {
				for lo, hi, ok := queue.take(len(in)); ok; lo, hi, ok = queue.take(len(in)) {
					run(w, in[lo:hi], out[lo:hi])
				}
				return nil
			})
			if err != nil {
				failure.set(err)
				queue.stop(len(in))
			}
		})
	}
	group.Wait()
	return failure.err()
}

func run[In, Out any, W Worker[In, Out]](w W, in []In, out []Out) {
	for i, x := range in {
		out[i] = w.Do(x)
	}
}

func startWorkers[W any](start func() (W, error), size int) ([]W, error) {
	workers := make([]W, 0, size)
	for range size {
		w, err := start()
		if err != nil {
			return workers, err
		}
		workers = append(workers, w)
	}
	return workers, nil
}

func closeWorkers[W interface{ Close() }](workers []W) {
	for _, w := range workers {
		w.Close()
	}
}

func batches(items int) int {
	return (items + batch - 1) / batch
}

type queue struct{ next atomic.Int64 }

func (q *queue) take(items int) (lo, hi int, ok bool) {
	hi = int(q.next.Add(batch))
	lo = hi - batch
	return lo, min(hi, items), lo < items
}

func (q *queue) stop(items int) { q.next.Store(int64(items)) }

type failure struct{ first atomic.Pointer[error] }

func (f *failure) set(err error) { f.first.CompareAndSwap(nil, &err) }

func (f *failure) err() error {
	if err := f.first.Load(); err != nil {
		return *err
	}
	return nil
}
