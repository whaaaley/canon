package text

import (
	"bytes"
	"regexp"
	"regexp/syntax"
	"strings"
	"unicode/utf8"
)

type Claim struct {
	Op      Op
	Value   string
	source  string
	pattern *regexp.Regexp
	machine *machine
	literal bool
	// need is a text every match of the pattern holds, compared ignoring ASCII case when fold is set, so Holds skips the pattern on a text lacking it.
	need string
	fold bool
	// skips is need's KMP failure table, built once so a folded search runs in linear time without copying the text.
	skips []int
	// search is the literal value, or need when unfolded, as bytes, so HoldsBytes converts it once rather than per file.
	search []byte
	// lines is set when no match can hold a newline, so HoldsBytes runs the pattern only on lines holding one of needs.
	lines bool
	// needs are texts at least one of which every match holds: need alone, or a set from neededSet whose shortest text is longer.
	needs            [][]byte
	shortestChecked  bool
	shortestText     string
	shortestFound    bool
	shortestComplete bool
}

func Compile(op Op, value string) (*Claim, error) {
	source := "(?m)" + value
	if op.literal() {
		source = regexp.QuoteMeta(value)
	}
	claim := &Claim{Op: op, Value: value, source: source}
	// Go regexp reads each invalid byte of a text as U+FFFD, so a value holding U+FFFD keeps the regexp to match the same texts.
	claim.literal = op.literal() && !strings.ContainsRune(value, utf8.RuneError)
	// A literal is tested with strings.Contains and searched only against a pattern, so its machine waits until a search needs it.
	if claim.literal {
		claim.search = []byte(value)
		return claim, nil
	}
	// Parsing refuses every pattern regexp.Compile refuses, so the regexp and the machine wait until a file or a search needs them.
	parsed, err := syntax.Parse(source, syntax.Perl)
	if err != nil {
		return nil, err
	}
	simplified := parsed.Simplify()
	claim.need, claim.fold = needed(simplified)
	if claim.fold {
		claim.skips = failures(claim.need)
	} else {
		claim.search = []byte(claim.need)
		if !holdsNewline(simplified) && !usesText(simplified) {
			needs := []string{claim.need}
			if set := neededSet(simplified); shortest(set) > len(claim.need) {
				needs = set
			}
			if shortest(needs) > 0 {
				claim.lines = true
				for _, need := range needs {
					claim.needs = append(claim.needs, []byte(need))
				}
			}
		}
	}
	return claim, nil
}

// For folded literals, use an ASCII span without k or s, which fold to non-ASCII runes.
// Go regexp decodes invalid bytes as U+FFFD, so literals holding U+FFFD are skipped.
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

func containsFold(text []byte, need string, skips []int) bool {
	k := 0
	for i := 0; i < len(text); i++ {
		b := text[i]
		if 'A' <= b && b <= 'Z' {
			b += 'a' - 'A'
		}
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

// Returns the claim's regexp, compiling it on first use, which cannot fail since Compile already parsed the source.
func (c *Claim) matcher() *regexp.Regexp {
	if c.pattern == nil {
		c.pattern = regexp.MustCompile(c.source)
	}
	return c.pattern
}

// Returns the claim's machine, compiling it on first use, which cannot fail since Compile already parsed the source or quoted the literal.
func (c *Claim) states() *machine {
	if c.machine == nil {
		c.machine, _ = compileMachine(c.source)
	}
	return c.machine
}

func (c *Claim) Required() bool {
	return c.Op == Contains || c.Op == Matches
}

func (c *Claim) Holds(text string) bool {
	if c.literal {
		return strings.Contains(text, c.Value)
	}
	if c.fold && !containsFold([]byte(text), c.need, c.skips) || !c.fold && !strings.Contains(text, c.need) {
		return false
	}
	return c.matcher().MatchString(text)
}

// HoldsBytes tests file content without copying it.
func (c *Claim) HoldsBytes(text []byte) bool {
	if c.literal {
		return bytes.Contains(text, c.search)
	}
	if c.lines {
		return c.holdsOnLines(text)
	}
	if c.fold && !containsFold(text, c.need, c.skips) || !c.fold && !bytes.Contains(text, c.search) {
		return false
	}
	return c.matcher().Match(text)
}

// holdsOnLines runs the pattern on each line holding one of needs, since no match spans lines.
// A line slice keeps ^, $ and \b meaning what they mean in the whole text, as the pattern is multiline and a newline is no word character.
// next keeps where each need next occurs, so each need is searched through the text once.
func (c *Claim) holdsOnLines(text []byte) bool {
	re := c.matcher()
	var next [maxNeeds]int
	for i := range c.needs {
		next[i] = -2
	}
	start := 0
	for {
		found := -1
		for i, need := range c.needs {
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

func (c *Claim) shortestMatch() (string, bool, bool) {
	if c.literal {
		return c.Value, true, true
	}
	if !c.shortestChecked {
		c.shortestText, c.shortestFound, c.shortestComplete = search(c.states(), nil)
		c.shortestChecked = true
	}
	return c.shortestText, c.shortestFound, c.shortestComplete
}

func (c *Claim) Empty() bool {
	// A literal is held by its own text, so it needs no search.
	if c.literal {
		return false
	}
	_, found, complete := c.shortestMatch()
	return complete && !found
}

func Clash(required, forbidden *Claim) (Verdict, string) {
	// Every text holding the required text holds the forbidden one exactly when the forbidden text is part of the required one, so two literals need no search.
	if required.literal && forbidden.literal {
		if strings.Contains(required.Value, forbidden.Value) {
			return Clashes, required.Value
		}
		return Escapes, ""
	}
	// The required claim's own shortest text, when the forbidden claim does not hold it, already escapes, which a breadth-first search over a long literal may not reach within its limits.
	shortest, found, _ := required.shortestMatch()
	if found && !forbidden.Holds(shortest) {
		return Escapes, ""
	}
	_, escaped, complete := search(required.states(), forbidden.states())
	if !complete {
		return Undecided, ""
	}
	if escaped {
		return Escapes, ""
	}
	witness, _, _ := required.shortestMatch()
	return Clashes, witness
}

type Exact struct {
	m        *machine
	checked  bool
	nonEmpty bool
}

func CompileExact(pattern string) (*Exact, error) {
	m, err := compileExactMachine(pattern)
	if err != nil {
		return nil, err
	}
	return &Exact{m: m}, nil
}

func (e *Exact) Subset(other *Exact) bool {
	if e == nil || other == nil {
		return false
	}
	if e == other {
		return e.hasMatch()
	}
	_, escaped, complete := search(e.m, other.m)
	if !complete || escaped {
		return false
	}
	return e.hasMatch()
}

func (e *Exact) hasMatch() bool {
	if !e.checked {
		_, found, _ := search(e.m, nil)
		e.nonEmpty = found
		e.checked = true
	}
	return e.nonEmpty
}

func SubsetWitness(a, b string) (Verdict, string) {
	ma, err := compileExactMachine(a)
	if err != nil {
		return Escapes, ""
	}
	mb, err := compileExactMachine(b)
	if err != nil {
		return Escapes, ""
	}
	_, escaped, complete := search(ma, mb)
	if !complete {
		return Undecided, ""
	}
	if escaped {
		return Escapes, ""
	}
	witness, found, _ := search(ma, nil)
	if !found {
		return Escapes, ""
	}
	return Clashes, witness
}
