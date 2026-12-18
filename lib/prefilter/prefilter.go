package prefilter

import (
	"bytes"
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"
)

type Regexp struct {
	source    string
	captures  int
	literal   []byte
	need      string
	search    []byte
	fold      bool
	skips     []int
	tree      *syntax.Regexp
	once      sync.Once
	lines     [][]byte
	quoted    bool
	prefix    []byte
	multiline bool
	lineNeed  []byte
	plain     atomic.Pointer[regexp.Regexp]
	anchored  atomic.Pointer[regexp.Regexp]
}

func Compile(pattern string) (*Regexp, error) {
	parsed, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return nil, err
	}
	r := &Regexp{source: pattern, captures: parsed.MaxCap()}
	simplified := parsed.Simplify()
	if simplified.Op == syntax.OpLiteral && simplified.Flags&syntax.FoldCase == 0 && !slices.Contains(simplified.Rune, utf8.RuneError) {
		r.literal = []byte(string(simplified.Rune))
		if !slices.Contains(simplified.Rune, '\n') {
			r.lineNeed = r.literal
		}
		return r, nil
	}
	r.need, r.fold = needed(simplified)
	r.search = []byte(r.need)
	if r.fold {
		r.skips = failures(r.need)
	}
	if usesText(simplified) {
		return r, nil
	}
	newline := holdsNewline(simplified)
	if prefix, ok := linePrefix(simplified); ok {
		r.prefix, r.multiline = []byte(prefix), newline
	} else if r.need != "" && !r.fold && !newline {
		r.lineNeed = []byte(r.need)
	}
	if !r.fold && !newline {
		r.tree = simplified
	}
	return r, nil
}

func (r *Regexp) lineNeeds() [][]byte {
	if r.tree != nil {
		r.once.Do(r.findLineNeeds)
	}
	return r.lines
}

func (r *Regexp) findLineNeeds() {
	needs := []string{r.need}
	if set := neededSet(r.tree); shortest(set) > len(r.need) {
		needs = set
	}
	if shortest(needs) > 0 {
		for _, need := range needs {
			r.lines = append(r.lines, []byte(need))
		}
	}
}

func Literal(text string) *Regexp {
	return &Regexp{source: text, literal: []byte(text), quoted: true}
}

func MustCompile(pattern string) *Regexp {
	r, err := Compile(pattern)
	if err != nil {
		panic(err)
	}
	return r
}

func (r *Regexp) NumSubexp() int { return r.captures }

func (r *Regexp) Match(b []byte) bool {
	switch {
	case r.literal != nil:
		return bytes.Contains(b, r.literal)
	case r.lineNeeds() != nil:
		return r.matchLines(b)
	case r.fold:
		if !containsFold(b, r.need, r.skips) {
			return false
		}
	case !bytes.Contains(b, r.search):
		return false
	}
	return r.regexp().Match(b)
}

func (r *Regexp) FindAllSubmatchIndex(b []byte, n int) [][]int {
	switch {
	case r.prefix != nil:
		return r.atLineStarts(b, n)
	case r.lineNeed != nil:
		return r.onLines(b, n)
	}
	return r.regexp().FindAllSubmatchIndex(b, n)
}

func (r *Regexp) regexp() *regexp.Regexp {
	if r.quoted {
		return load(&r.plain, regexp.QuoteMeta(r.source))
	}
	return load(&r.plain, r.source)
}

func (r *Regexp) startRegexp() *regexp.Regexp {
	if re := r.anchored.Load(); re != nil {
		return re
	}
	source := r.source
	if strings.Contains(source, `\Q`) {
		parsed, _ := syntax.Parse(source, syntax.Perl)
		source = parsed.String()
	}
	return load(&r.anchored, `\A(?:`+source+`)`)
}

func load(p *atomic.Pointer[regexp.Regexp], source string) *regexp.Regexp {
	if re := p.Load(); re != nil {
		return re
	}
	p.CompareAndSwap(nil, regexp.MustCompile(source))
	return p.Load()
}

func (r *Regexp) matchLines(text []byte) bool {
	re := r.regexp()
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
		if re.Match(text[lineStart:lineEnd]) {
			return true
		}
		if lineEnd == len(text) {
			return false
		}
		start = lineEnd + 1
	}
}

func (r *Regexp) atLineStarts(b []byte, n int) [][]int {
	var out [][]int
	for pos := 0; n < 0 || len(out) < n; {
		k := bytes.Index(b[pos:], r.prefix)
		if k < 0 {
			break
		}
		at := pos + k
		pos = at + 1
		if at > 0 && b[at-1] != '\n' {
			continue
		}
		m := r.startRegexp().FindSubmatchIndex(b[at:])
		if m == nil && r.multiline {
			return append(out, r.rest(b, at, n-len(out))...)
		}
		if m == nil {
			continue
		}
		pos = at + m[1]
		out = append(out, shift(m, at))
	}
	return out
}

func (r *Regexp) rest(b []byte, at, n int) [][]int {
	ms := r.regexp().FindAllSubmatchIndex(b[at:], n)
	for _, m := range ms {
		shift(m, at)
	}
	return ms
}

func (r *Regexp) onLines(b []byte, n int) [][]int {
	var out [][]int
	for pos := 0; pos <= len(b) && (n < 0 || len(out) < n); {
		k := bytes.Index(b[pos:], r.lineNeed)
		if k < 0 {
			break
		}
		start := pos + bytes.LastIndexByte(b[pos:pos+k], '\n') + 1
		end := len(b)
		if e := bytes.IndexByte(b[pos+k:], '\n'); e >= 0 {
			end = pos + k + e
		}
		limit := -1
		if n >= 0 {
			limit = n - len(out)
		}
		for _, m := range r.regexp().FindAllSubmatchIndex(b[start:end], limit) {
			out = append(out, shift(m, start))
		}
		pos = end + 1
	}
	return out
}

const maxNeeds = 16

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

func neededSet(re *syntax.Regexp) []string {
	if set, ok := exactSet(re); ok {
		return withoutEmpty(set)
	}
	switch re.Op {
	case syntax.OpCapture, syntax.OpPlus:
		return neededSet(re.Sub[0])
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

func linePrefix(re *syntax.Regexp) (string, bool) {
	if re.Op != syntax.OpConcat || len(re.Sub) < 2 || re.Sub[0].Op != syntax.OpBeginLine {
		return "", false
	}
	next := re.Sub[1]
	for next.Op == syntax.OpCapture {
		next = next.Sub[0]
	}
	if next.Op != syntax.OpLiteral || next.Flags&syntax.FoldCase != 0 || slices.Contains(next.Rune, utf8.RuneError) {
		return "", false
	}
	return string(next.Rune), true
}

func usesText(re *syntax.Regexp) bool {
	if re.Op == syntax.OpBeginText || re.Op == syntax.OpEndText {
		return true
	}
	return slices.ContainsFunc(re.Sub, usesText)
}

func holdsNewline(re *syntax.Regexp) bool {
	switch re.Op {
	case syntax.OpAnyChar:
		return true
	case syntax.OpLiteral:
		return slices.Contains(re.Rune, '\n')
	case syntax.OpCharClass:
		for i := 0; i+1 < len(re.Rune); i += 2 {
			if re.Rune[i] <= '\n' && '\n' <= re.Rune[i+1] {
				return true
			}
		}
		return false
	}
	return slices.ContainsFunc(re.Sub, holdsNewline)
}

func shift(m []int, by int) []int {
	for i, v := range m {
		if v >= 0 {
			m[i] = v + by
		}
	}
	return m
}

func needed(re *syntax.Regexp) (string, bool) {
	switch re.Op {
	case syntax.OpLiteral:
		text := string(re.Rune)
		if strings.ContainsRune(text, utf8.RuneError) {
			return "", false
		}
		if re.Flags&syntax.FoldCase == 0 {
			return text, false
		}
		var longest []rune
		start := 0
		for i, r := range re.Rune {
			if r >= utf8.RuneSelf || strings.ContainsRune("kKsS", r) {
				if i-start > len(longest) {
					longest = re.Rune[start:i]
				}
				start = i + 1
			}
		}
		if len(re.Rune)-start > len(longest) {
			longest = re.Rune[start:]
		}
		return strings.ToLower(string(longest)), len(longest) != 0
	case syntax.OpCapture:
		return needed(re.Sub[0])
	case syntax.OpConcat:
		best, fold := "", false
		for _, sub := range re.Sub {
			if text, f := needed(sub); len(text) > len(best) {
				best, fold = text, f
			}
		}
		return best, fold
	}
	return "", false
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

func failures(need string) []int {
	skips := make([]int, len(need))
	k := 0
	for i := 1; i < len(need); i++ {
		for k > 0 && need[i] != need[k] {
			k = skips[k-1]
		}
		if need[i] == need[k] {
			k++
		}
		skips[i] = k
	}
	return skips
}
