package check

import (
	"github.com/whaaaley/canon/src/engine/code"
	"github.com/whaaaley/canon/src/engine/text"
)

type result struct {
	claim *text.Claim
	path  string
}

type Reader interface {
	Read(path string) ([]byte, error)
	Close()
}

const filesPerWorker = 512

type scan struct {
	*reads
	syncReads map[string][]syncRead
	holds     []bool
	broken    []bool
}

type scanner struct {
	*scan
	reader Reader
	code   *codeScratch
}

type codeScratch struct {
	parsers  map[string]*code.Parser
	wanted   []int
	patterns []*code.Pattern
	found    []bool
}

func (s scanner) Do(at int) error {
	p := s.files[at]
	content, err := s.reader.Read(p)
	if err != nil {
		return err
	}
	span := s.first[at : at+2]
	claims, holds := s.claims[span[0]:span[1]], s.holds[span[0]:span[1]]
	c := s.code
	c.wanted, c.patterns = c.wanted[:0], c.patterns[:0]
	for j, claim := range claims {
		if claim.Tree() {
			holds[j] = false
			if claim.Wants(content) {
				c.add(j, claim.Code())
			}
			continue
		}
		holds[j] = claim.HoldsBytes(content)
	}
	if len(c.patterns) > 0 {
		s.broken[at] = !c.find(content)
		for k, j := range c.wanted {
			holds[j] = c.found[k]
		}
	}
	if len(s.syncReads) > 0 {
		for _, input := range s.syncReads[p] {
			*input.result = extractSync(content, input.pattern, input.side)
		}
	}
	return nil
}

func (s scanner) Close() {
	s.reader.Close()
	for _, parser := range s.code.parsers {
		parser.Close()
	}
}
