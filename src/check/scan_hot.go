package check

import "github.com/whaaaley/canon/src/engine/text"

type result struct {
	claim *text.Claim
	path  string
}

func scanFiles(order []string, readers map[string][]*text.Claim, syncReads map[string][]syncRead, read func(string) ([]byte, error), held map[result]bool, failures map[string]error) {
	for _, p := range order {
		content, err := read(p)
		if err != nil {
			failures[p] = err
			continue
		}
		for _, claim := range readers[p] {
			if claim.HoldsBytes(content) {
				held[result{claim, p}] = true
			}
		}
		if len(syncReads) > 0 {
			for _, input := range syncReads[p] {
				*input.result = extractSync(content, input.pattern, input.side)
			}
		}
	}
}
