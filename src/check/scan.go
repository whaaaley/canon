package check

import (
	"runtime"
	"sync"

	"github.com/whaaaley/canon/lib/pool"
	"github.com/whaaaley/canon/src/engine/text"
)

const maxProcs = 8

var procs struct {
	sync.Mutex
	scans    int
	previous int
}

func raiseProcs() {
	procs.Lock()
	defer procs.Unlock()
	if procs.scans == 0 {
		procs.previous = runtime.GOMAXPROCS(max(runtime.GOMAXPROCS(0), min(runtime.NumCPU(), maxProcs)))
	}
	procs.scans++
}

func restoreProcs() {
	procs.Lock()
	defer procs.Unlock()
	procs.scans--
	if procs.scans == 0 {
		runtime.GOMAXPROCS(procs.previous)
	}
}

func scanFiles(order []string, readers map[string][]*text.Claim, syncReads map[string][]syncRead, open func() (Reader, error), held map[result]bool, failures map[string]error) error {
	s := &scan{order: order, readers: readers, syncReads: syncReads, first: make([]int, len(order)+1)}
	for i, p := range order {
		s.first[i+1] = s.first[i] + len(readers[p])
	}
	s.holds = make([]bool, s.first[len(order)])
	index := make([]int, len(order))
	for i := range index {
		index[i] = i
	}
	if len(order) > filesPerWorker {
		raiseProcs()
		defer restoreProcs()
	}
	errs := make([]error, len(order))
	err := pool.Map(index, errs, pool.Size(len(order), filesPerWorker), func() (scanner, error) {
		reader, err := open()
		return scanner{s, reader}, err
	})
	if err != nil {
		return err
	}
	for i, p := range order {
		if errs[i] != nil {
			failures[p] = errs[i]
			continue
		}
		for j, claim := range readers[p] {
			if s.holds[s.first[i]+j] {
				held[result{claim, p}] = true
			}
		}
	}
	return nil
}
