package prefilter

import "bytes"

func (r *Regexp) Match(b []byte) bool {
	switch {
	case r.literal != nil:
		return bytes.Contains(b, r.literal)
	case r.lineNeeds() != nil:
		return r.matchLines(b)
	case r.folds != nil:
		if !r.holdsFold(b) {
			return false
		}
	case !bytes.Contains(b, r.search):
		return false
	}
	return r.regexp().Match(b)
}

func (r *Regexp) matchLines(text []byte) bool {
	var next [maxNeeds]int
	for i := range r.lines {
		next[i] = -2
	}
	start := 0
	for {
		found := -1
		for i, need := range r.lines {
			if next[i] == -1 {
				continue
			}
			if next[i] < start {
				j := bytes.Index(text[start:], need)
				if j < 0 {
					next[i] = -1
					continue
				}
				next[i] = start + j
			}
			if found < 0 || next[i] < found {
				found = next[i]
			}
		}
		if found < 0 {
			return false
		}
		lineStart := bytes.LastIndexByte(text[:found], '\n') + 1
		lineEnd := len(text)
		if j := bytes.IndexByte(text[found:], '\n'); j >= 0 {
			lineEnd = found + j
		}
		if r.regexp().Match(text[lineStart:lineEnd]) {
			return true
		}
		if lineEnd == len(text) {
			return false
		}
		start = lineEnd + 1
	}
}

func (r *Regexp) holdsFold(text []byte) bool {
	for _, need := range r.folds {
		if containsFold(text, need.text, need.skips) {
			return true
		}
	}
	return r.odd && (bytes.Contains(text, longS) || bytes.Contains(text, kelvin))
}

func containsFold(text []byte, need string, skips []int) bool {
	first, other := need[0], need[0]
	if 'a' <= first && first <= 'z' {
		other = first - ('a' - 'A')
	}
	last := len(text) - len(need)
	lower, upper := -1, -1
	spent := 0
	for at := 0; at <= last; {
		if spent > at+len(need) {
			return scanFold(text[at:], need, skips)
		}
		if lower < at {
			lower = nextByte(text, at, first)
		}
		if upper < at {
			upper = nextByte(text, at, other)
		}
		p := min(lower, upper)
		if p > last {
			return false
		}
		if equalFold(text[p+1:p+len(need)], need[1:]) {
			return true
		}
		spent += len(need)
		at = p + 1
	}
	return false
}

func nextByte(text []byte, at int, b byte) int {
	if i := bytes.IndexByte(text[at:], b); i >= 0 {
		return at + i
	}
	return len(text)
}

func equalFold(text []byte, need string) bool {
	for i := range len(need) {
		if fold(text[i]) != need[i] {
			return false
		}
	}
	return true
}

func scanFold(text []byte, need string, skips []int) bool {
	k := 0
	for _, b := range text {
		b = fold(b)
		for k > 0 && b != need[k] {
			k = skips[k-1]
		}
		if b == need[k] {
			k++
		}
		if k == len(need) {
			return true
		}
	}
	return false
}

func fold(b byte) byte {
	if 'A' <= b && b <= 'Z' {
		return b + 'a' - 'A'
	}
	return b
}
