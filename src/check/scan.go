package check

import (
	"runtime"
	"slices"
	"sync"

	"github.com/whaaaley/canon/lib/pool"
	"github.com/whaaaley/canon/src/engine/code"
	"github.com/whaaaley/canon/src/engine/text"
)

const maxProcs = 10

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

type reads struct {
	files  []string
	counts []int32
	first  []int32
	claims []*text.Claim
	order  []int
}

func planReads(compiled [][]*text.Claim, governed [][]string, files []string) *reads {
	r := &reads{files: files, counts: make([]int32, len(files)), first: make([]int32, len(files)+1)}
	r.each(compiled, governed, func(at int, _ *text.Claim) { r.counts[at]++ })
	read := 0
	for at, n := range r.counts {
		r.first[at+1] = r.first[at] + n
		read += int(min(n, 1))
	}
	r.order = make([]int, 0, read)
	for at, n := range r.counts {
		if n > 0 {
			r.order = append(r.order, at)
		}
	}
	r.claims = make([]*text.Claim, r.first[len(files)])
	next := slices.Clone(r.first)
	r.each(compiled, governed, func(at int, claim *text.Claim) {
		r.claims[next[at]] = claim
		next[at]++
	})
	return r
}

func (r *reads) each(compiled [][]*text.Claim, governed [][]string, do func(int, *text.Claim)) {
	for i, claims := range compiled {
		if len(claims) == 0 {
			continue
		}
		at := 0
		for _, p := range governed[i] {
			for r.files[at] != p {
				at++
			}
			for _, claim := range claims {
				if claim.Accepts(p) {
					do(at, claim)
				}
			}
		}
	}
}

func (r *reads) schedule(p string) {
	at, _ := slices.BinarySearch(r.files, p)
	if r.counts[at] != 0 {
		return
	}
	r.counts[at] = -1
	r.order = append(r.order, at)
}

func scanFiles(reads *reads, syncReads map[string][]syncRead, open func() (Reader, error), held map[result]bool, failures map[string]error, unparsed map[string]string, binary map[string]bool) error {
	order := reads.order
	s := &scan{reads: reads, syncReads: syncReads, holds: make([]bool, len(reads.claims)), broken: make([]bool, len(reads.files)), binary: make([]bool, len(reads.files))}
	if len(order) >= 2*filesPerWorker {
		raiseProcs()
		defer restoreProcs()
	}
	errs := make([]error, len(order))
	err := pool.Map(order, errs, pool.Size(len(order), filesPerWorker), func() (scanner, error) {
		reader, err := open()
		return scanner{s, reader, &codeScratch{parsers: map[string]*code.Parser{}}}, err
	})
	if err != nil {
		return err
	}
	for i, at := range order {
		p := s.files[at]
		if errs[i] != nil {
			failures[p] = errs[i]
			continue
		}
		if s.binary[at] {
			binary[p] = true
		}
		for j, claim := range s.claims[s.first[at]:s.first[at+1]] {
			if s.broken[at] && claim.Tree() {
				unparsed[p] = claim.Code().Language()
			}
			if s.holds[int(s.first[at])+j] {
				held[result{claim, p}] = true
			}
		}
	}
	return nil
}

func (c *codeScratch) find(content []byte) bool {
	language := c.patterns[0].Language()
	parser, ok := c.parsers[language]
	if !ok {
		parser = code.NewParser(language)
		c.parsers[language] = parser
	}
	if cap(c.found) < len(c.patterns) {
		c.found = make([]bool, len(c.patterns))
	}
	c.found = c.found[:len(c.patterns)]
	clear(c.found)
	return parser.FindEach(content, c.patterns, c.found)
}

func (c *codeScratch) add(j int, pattern *code.Pattern) {
	c.wanted = append(c.wanted, j)
	c.patterns = append(c.patterns, pattern)
}
