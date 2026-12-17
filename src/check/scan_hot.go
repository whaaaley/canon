package check

import "github.com/whaaaley/canon/src/engine/text"

type result struct {
	claim *text.Claim
	path  string
}

type Reader interface {
	Read(path string) ([]byte, error)
	Close()
}

type ReadFunc func(path string) ([]byte, error)

func (f ReadFunc) Read(path string) ([]byte, error) { return f(path) }

func (ReadFunc) Close() {}

func (f ReadFunc) Open() (Reader, error) { return f, nil }

const filesPerWorker = 512

type scan struct {
	order     []string
	readers   map[string][]*text.Claim
	syncReads map[string][]syncRead
	first     []int
	holds     []bool
}

type scanner struct {
	*scan
	reader Reader
}

func (s scanner) Do(i int) error {
	p := s.order[i]
	content, err := s.reader.Read(p)
	if err != nil {
		return err
	}
	holds := s.holds[s.first[i]:]
	for j, claim := range s.readers[p] {
		holds[j] = claim.HoldsBytes(content)
	}
	if len(s.syncReads) > 0 {
		for _, input := range s.syncReads[p] {
			*input.result = extractSync(content, input.pattern, input.side)
		}
	}
	return nil
}

func (s scanner) Close() { s.reader.Close() }
