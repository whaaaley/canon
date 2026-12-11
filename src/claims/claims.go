package claims

import (
	"regexp"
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
	return claim, nil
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
