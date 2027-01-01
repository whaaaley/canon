package text

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/whaaaley/canon/lib/prefilter"
	"github.com/whaaaley/canon/src/engine/code"
)

type Claim struct {
	Op               Op
	Value            string
	Pattern          string
	Hits             []string
	Each             bool
	source           string
	filter           *prefilter.Regexp
	tree             *code.Pattern
	machine          *machine
	literal          bool
	shortestChecked  bool
	shortestText     string
	shortestFound    bool
	shortestComplete bool
}

func Compile(op Op, value string) (*Claim, error) {
	if op.literal() && !strings.ContainsRune(value, utf8.RuneError) {
		return &Claim{Op: op, Value: value, source: regexp.QuoteMeta(value), filter: prefilter.Literal(value), literal: true}, nil
	}
	source := "(?m)" + value
	if op.literal() {
		source = regexp.QuoteMeta(value)
	}
	filter, err := prefilter.Compile(source)
	if err != nil {
		return nil, err
	}
	return &Claim{Op: op, Value: value, source: source, filter: filter}, nil
}

func CompileTree(op Op, language, source string) (*Claim, error) {
	tree, err := code.Compile(language, source)
	if err != nil {
		return nil, err
	}
	return &Claim{Op: op, Value: source, tree: tree}, nil
}

func (c *Claim) Tree() bool { return c.tree != nil }

func (c *Claim) Accepts(path string) bool {
	return c.tree == nil || code.Accepts(c.tree.Language(), path)
}

func (c *Claim) states() *machine {
	if c.machine == nil {
		if compiled, err := compileMachine(c.source); err == nil {
			c.machine = compiled
		}
	}
	return c.machine
}

func (c *Claim) Required() bool {
	return c.Op == Contains || c.Op == Matches
}

func (c *Claim) Holds(text string) bool {
	return c.HoldsBytes([]byte(text))
}

func (c *Claim) HoldsBytes(text []byte) bool {
	if c.tree != nil {
		holds, _ := c.tree.Match(text)
		return holds
	}
	return c.filter.Match(text)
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
	if c.literal || c.tree != nil {
		return false
	}
	_, found, complete := c.shortestMatch()
	return complete && !found
}

func Clash(required, forbidden *Claim) (Verdict, string) {
	if required.tree != nil || forbidden.tree != nil {
		return treeClash(required, forbidden)
	}
	if required.literal && forbidden.literal {
		if strings.Contains(required.Value, forbidden.Value) {
			return Clashes, required.Value
		}
		return Escapes, ""
	}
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

func (e *Exact) Meets(other *Exact) (witness string, meets, decided bool) {
	if e == nil || other == nil {
		return "", false, false
	}
	witness, found, complete := seek(e.m, other.m, meet)
	return witness, found, found || complete
}

func (c *Claim) Literal() bool { return c.literal }

func (c *Claim) TextOnly() bool { return !c.Op.literal() }

func (c *Claim) samples() []string {
	shortest, found, _ := c.shortestMatch()
	if !found {
		return c.Hits
	}
	return append([]string{shortest}, c.Hits...)
}

func meetInSample(a, b *Claim, ofA, ofB []string) bool {
	both := func(text string) bool { return a.Holds(text) && b.Holds(text) }
	if slices.ContainsFunc(ofA, both) || slices.ContainsFunc(ofB, both) {
		return true
	}
	for _, sa := range ofA {
		for _, sb := range ofB {
			if both(sa+"\n"+sb) || both(sb+"\n"+sa) {
				return true
			}
		}
	}
	return false
}

func Coexist(a, b *Claim) Verdict {
	if a.tree != nil || b.tree != nil {
		return treeCoexist(a, b)
	}
	if a.literal && b.literal {
		return Escapes
	}
	if meetInSample(a, b, a.samples(), b.samples()) {
		return Escapes
	}
	_, found, complete := seek(a.states(), b.states(), meet)
	switch {
	case found:
		return Escapes
	case complete:
		return Clashes
	}
	return Undecided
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

func (c *Claim) ShownValue() string {
	if c.Pattern == "" {
		return strconv.Quote(c.Value)
	}
	if strings.ContainsAny(c.Value, "'\n") {
		return c.Pattern + " (" + strconv.Quote(c.Value) + ")"
	}
	return c.Pattern + " ('" + c.Value + "')"
}
