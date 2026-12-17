package text

import (
	"regexp/syntax"
	"slices"
	"strings"
	"unicode/utf8"
)

// maxNeeds caps how many texts a set of needed texts may hold, so testing a line against the set stays cheap.
const maxNeeds = 16

// exactSet lists every text re can match when they are few and short enough to search for, or reports false.
func exactSet(re *syntax.Regexp) ([]string, bool) {
	switch re.Op {
	case syntax.OpEmptyMatch:
		return []string{""}, true
	case syntax.OpLiteral:
		text := string(re.Rune)
		if re.Flags&syntax.FoldCase != 0 || strings.ContainsRune(text, utf8.RuneError) {
			return nil, false
		}
		return []string{text}, true
	case syntax.OpCharClass:
		var out []string
		for i := 0; i < len(re.Rune); i += 2 {
			for r := re.Rune[i]; r <= re.Rune[i+1]; r++ {
				if len(out) == maxNeeds || r == '\n' || r == utf8.RuneError {
					return nil, false
				}
				out = append(out, string(r))
			}
		}
		return out, len(out) > 0
	case syntax.OpCapture:
		return exactSet(re.Sub[0])
	case syntax.OpQuest:
		sub, ok := exactSet(re.Sub[0])
		if !ok || len(sub) == maxNeeds {
			return nil, false
		}
		return append(sub, ""), true
	case syntax.OpAlternate:
		var out []string
		for _, sub := range re.Sub {
			set, ok := exactSet(sub)
			if !ok || len(out)+len(set) > maxNeeds {
				return nil, false
			}
			out = append(out, set...)
		}
		return out, true
	case syntax.OpConcat:
		out := []string{""}
		for _, sub := range re.Sub {
			set, ok := exactSet(sub)
			if !ok {
				return nil, false
			}
			if out = product(out, set); out == nil {
				return nil, false
			}
		}
		return out, true
	}
	return nil, false
}

// product joins each text of a with each of b, or returns nil when that makes more than maxNeeds texts.
func product(a, b []string) []string {
	if len(a)*len(b) > maxNeeds {
		return nil
	}
	out := make([]string, 0, len(a)*len(b))
	for _, x := range a {
		for _, y := range b {
			out = append(out, x+y)
		}
	}
	return out
}

// neededSet returns texts at least one of which every match of re holds, or nil when it finds none.
// It prefers the set whose shortest text is longest, since a longer text appears on fewer lines.
func neededSet(re *syntax.Regexp) []string {
	if set, ok := exactSet(re); ok {
		return withoutEmpty(set)
	}
	switch re.Op {
	case syntax.OpCapture, syntax.OpPlus:
		return neededSet(re.Sub[0])
	case syntax.OpRepeat:
		if re.Min > 0 {
			return neededSet(re.Sub[0])
		}
	case syntax.OpAlternate:
		var out []string
		for _, sub := range re.Sub {
			set := neededSet(sub)
			if set == nil || len(out)+len(set) > maxNeeds {
				return nil
			}
			out = append(out, set...)
		}
		return out
	case syntax.OpConcat:
		var best []string
		consider := func(set []string) {
			if set = withoutEmpty(set); set != nil && shortest(set) > shortest(best) {
				best = set
			}
		}
		run := []string{""}
		for _, sub := range re.Sub {
			if set, ok := exactSet(sub); ok {
				if joined := product(run, set); joined != nil {
					run = joined
					continue
				}
				consider(run)
				run = set
				continue
			}
			consider(run)
			consider(neededSet(sub))
			run = []string{""}
		}
		consider(run)
		return best
	}
	return nil
}

// withoutEmpty returns set deduplicated, or nil when it holds the empty text, which every text holds.
func withoutEmpty(set []string) []string {
	if len(set) == 0 || slices.Contains(set, "") {
		return nil
	}
	slices.Sort(set)
	return slices.Compact(set)
}

func shortest(set []string) int {
	if len(set) == 0 {
		return 0
	}
	n := len(set[0])
	for _, s := range set[1:] {
		n = min(n, len(s))
	}
	return n
}
