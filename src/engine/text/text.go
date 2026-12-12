package text

import (
	"regexp"
	"regexp/syntax"
	"strings"
	"unicode/utf8"
)

// Verdict says how a required claim and a forbidden claim stand together.
type Verdict int

const (
	// Escapes means some text satisfies the required claim and avoids the forbidden one.
	Escapes Verdict = iota
	// Clashes means every text the required claim accepts is one the forbidden claim forbids.
	Clashes
	// Undecided means the search passed stateLimit or workLimit before settling either way.
	Undecided
)

// Claim is one claim compiled for reading files and for comparing with other claims.
type Claim struct {
	Op, Value string
	source    string
	pattern   *regexp.Regexp
	machine   *machine
	literal   bool
	// need is a text every match of the pattern holds, compared ignoring ASCII case when fold is set, so Holds skips the pattern on a text lacking it.
	need string
	fold bool
	// skips is need's KMP failure table, built once so a folded search runs in linear time without copying the text.
	skips []int
}

// Compile compiles a claim, reading a matches pattern with ^ and $ at every line boundary as README.md states.
func Compile(op, value string) (*Claim, error) {
	source := "(?m)" + value
	if strings.HasSuffix(op, "contains") {
		source = regexp.QuoteMeta(value)
	}
	claim := &Claim{Op: op, Value: value, source: source}
	// Go regexp reads each invalid byte of a text as U+FFFD, so a value holding U+FFFD keeps the regexp to match the same texts.
	claim.literal = strings.HasSuffix(op, "contains") && !strings.ContainsRune(value, utf8.RuneError)
	// A literal is tested with strings.Contains and searched only against a pattern, so its machine waits until a search needs it.
	if claim.literal {
		return claim, nil
	}
	// Parsing refuses every pattern regexp.Compile refuses, so the regexp and the machine wait until a file or a search needs them.
	parsed, err := syntax.Parse(source, syntax.Perl)
	if err != nil {
		return nil, err
	}
	claim.need, claim.fold = needed(parsed.Simplify())
	if claim.fold {
		claim.skips = failures(claim.need)
	}
	return claim, nil
}

// Finds the longest literal every match of re holds, reporting whether it is compared ignoring case.
// A case-folded literal counts only when it is ASCII without k or s, the only ASCII letters whose fold takes in a rune outside ASCII.
// A literal holding U+FFFD never counts, since the pattern reads an invalid byte of a text as U+FFFD.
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
		for _, r := range re.Rune {
			if r >= utf8.RuneSelf || strings.ContainsRune("kKsS", r) {
				return "", false
			}
		}
		return strings.ToLower(text), true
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

// Builds need's KMP failure table: for each prefix, the length of its longest proper prefix that is also its suffix.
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

// Reports whether text holds need, comparing ASCII letters ignoring case, where need is lowercase ASCII and skips its failure table.
func containsFold(text, need string, skips []int) bool {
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

// Required reports whether the claim needs some governed file to hold its text, as contains and matches do.
func (c *Claim) Required() bool {
	return !strings.HasPrefix(c.Op, "not ")
}

// Holds reports whether the text holds the claim's text or pattern, whichever side of the claim it is.
func (c *Claim) Holds(text string) bool {
	if c.literal {
		return strings.Contains(text, c.Value)
	}
	if c.fold && !containsFold(text, c.need, c.skips) || !c.fold && !strings.Contains(text, c.need) {
		return false
	}
	return c.matcher().MatchString(text)
}

// Empty reports whether no text at all holds the claim's pattern, as for ^a^, counting a search that passes stateLimit as not empty.
func (c *Claim) Empty() bool {
	// A literal is held by its own text, so it needs no search.
	if c.literal {
		return false
	}
	_, found, complete := search(c.states(), nil)
	return complete && !found
}

// Clash decides whether required and forbidden clash, returning a text the required claim accepts as the example when they do.
func Clash(required, forbidden *Claim) (Verdict, string) {
	// Every text holding the required text holds the forbidden one exactly when the forbidden text is part of the required one, so two literals need no search.
	if required.literal && forbidden.literal {
		if strings.Contains(required.Value, forbidden.Value) {
			return Clashes, required.Value
		}
		return Escapes, ""
	}
	// The required claim's own shortest text, when the forbidden claim does not hold it, already escapes, which a breadth-first search over a long literal may not reach within its limits.
	shortest, found := required.Value, true
	if !required.literal {
		shortest, found, _ = search(required.states(), nil)
	}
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
	witness, _, _ := search(required.states(), nil)
	return Clashes, witness
}

// Subset reports whether every whole string matched by pattern a is also matched by pattern b.
func Subset(a, b string) bool {
	verdict, _ := SubsetWitness(a, b)
	return verdict == Clashes
}

// SubsetWitness checks whether every whole string matched by pattern a is also matched by pattern b, returning an example accepted by a when so.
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
