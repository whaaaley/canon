package claims

import (
	"regexp"
	"regexp/syntax"
	"strings"
	"unicode/utf8"

	"github.com/whaaaley/decide/src/decisions"
)

// Verdict says how a required claim and a forbidden claim stand together.
type Verdict int

const (
	// Escapes means some text satisfies the required claim and avoids the forbidden one.
	Escapes Verdict = iota
	// Contradicts means every text the required claim accepts is one the forbidden claim forbids.
	Contradicts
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
}

// Compiles a claim, reading a matches pattern with ^ and $ at every line boundary as README.md states.
func Compile(c decisions.Claim) (*Claim, error) {
	source := "(?m)" + c.Value
	if strings.HasSuffix(c.Op, "contains") {
		source = regexp.QuoteMeta(c.Value)
	}
	claim := &Claim{Op: c.Op, Value: c.Value, source: source}
	// Go regexp reads each invalid byte of a text as U+FFFD, so a value holding U+FFFD keeps the regexp to match the same texts.
	claim.literal = strings.HasSuffix(c.Op, "contains") && !strings.ContainsRune(c.Value, utf8.RuneError)
	// A literal is tested with strings.Contains and searched only against a pattern, so its machine waits until a search needs it.
	if claim.literal {
		return claim, nil
	}
	pattern, err := regexp.Compile(source)
	if err != nil {
		return nil, err
	}
	m, err := compileMachine(source)
	if err != nil {
		return nil, err
	}
	claim.pattern, claim.machine = pattern, m
	parsed, err := syntax.Parse(source, syntax.Perl)
	if err != nil {
		return nil, err
	}
	claim.need, claim.fold = needed(parsed.Simplify())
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

// Reports whether text holds need, comparing ASCII letters ignoring case, where need is lowercase ASCII.
// It lowercases the text's ASCII letters once and searches with strings.Contains, so a long need costs linear time rather than a retry at every byte.
func containsFold(text, need string) bool {
	lower := []byte(text)
	for i, b := range lower {
		if 'A' <= b && b <= 'Z' {
			lower[i] = b + 'a' - 'A'
		}
	}
	return strings.Contains(string(lower), need)
}

// Returns the claim's machine, compiling a literal's on first use, which cannot fail since a quoted text always parses.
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
	if c.fold && !containsFold(text, c.need) || !c.fold && !strings.Contains(text, c.need) {
		return false
	}
	return c.pattern.MatchString(text)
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

// Decides whether required and forbidden contradict, returning a text the required claim accepts as the example when they do.
func Contradiction(required, forbidden *Claim) (Verdict, string) {
	// Every text holding the required text holds the forbidden one exactly when the forbidden text is part of the required one, so two literals need no search.
	if required.literal && forbidden.literal {
		if strings.Contains(required.Value, forbidden.Value) {
			return Contradicts, required.Value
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
	return Contradicts, witness
}
