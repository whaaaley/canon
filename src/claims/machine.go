package claims

import (
	"encoding/binary"
	"regexp/syntax"
	"slices"
	"strings"
	"unicode"
)

// The most product states one search visits before it reports the pair as undecided.
const stateLimit = 200000

// workLimit caps the steps a search takes, summed as the machine states each step advances, since a few states holding many threads each can cost more than stateLimit allows.
const workLimit = 20000000

// machine runs a claim's pattern wrapped in .* on both sides, so it accepts exactly the texts the pattern matches inside.
// It numbers each state set it reaches and keeps every step and acceptance it has worked out, since a search reaches the same set again and again.
type machine struct {
	prog      *syntax.Prog
	sets      [][]uint32
	ids       map[string]int
	steps     map[move]int
	accepting map[move]bool
}

// move names one state set read after a rune of class prev, then rune r.
type move struct {
	set     int
	prev, r rune
}

func compileMachine(source string) (*machine, error) {
	inner, err := syntax.Parse(source, syntax.Perl)
	if err != nil {
		return nil, err
	}
	anything := &syntax.Regexp{Op: syntax.OpStar, Flags: syntax.Perl, Sub: []*syntax.Regexp{{Op: syntax.OpAnyChar}}}
	parsed := &syntax.Regexp{Op: syntax.OpConcat, Sub: []*syntax.Regexp{anything, inner, anything}}
	prog, err := syntax.Compile(parsed.Simplify())
	if err != nil {
		return nil, err
	}
	return &machine{prog: prog, ids: map[string]int{}, steps: map[move]int{}, accepting: map[move]bool{}}, nil
}

// Follows every instruction that consumes nothing and asserts nothing, keeping rune, match and empty-width instructions.
func (m *machine) follow(pcs []uint32) []uint32 {
	seen := map[uint32]bool{}
	var out []uint32
	var visit func(uint32)
	visit = func(pc uint32) {
		if seen[pc] {
			return
		}
		seen[pc] = true
		inst := m.prog.Inst[pc]
		switch inst.Op {
		case syntax.InstAlt, syntax.InstAltMatch:
			visit(inst.Out)
			visit(inst.Arg)
		case syntax.InstCapture, syntax.InstNop:
			visit(inst.Out)
		case syntax.InstFail:
		default:
			out = append(out, pc)
		}
	}
	for _, pc := range pcs {
		visit(pc)
	}
	slices.Sort(out)
	return out
}

// Passes each empty-width instruction whose assertion holds between prev and next, where -1 stands for the text's start or end, visiting each instruction once so a cycle of assertions ends.
func (m *machine) resolve(pcs []uint32, prev, next rune) []uint32 {
	context := syntax.EmptyOpContext(prev, next)
	seen := map[uint32]bool{}
	var kept []uint32
	queue := slices.Clone(pcs)
	for len(queue) > 0 {
		pc := queue[0]
		queue = queue[1:]
		if seen[pc] {
			continue
		}
		seen[pc] = true
		inst := m.prog.Inst[pc]
		if inst.Op != syntax.InstEmptyWidth {
			kept = append(kept, pc)
			continue
		}
		if syntax.EmptyOp(inst.Arg)&^context == 0 {
			queue = append(queue, m.follow([]uint32{inst.Out})...)
		}
	}
	slices.Sort(kept)
	return kept
}

// Numbers a sorted state set, giving the same set the same number every time.
func (m *machine) intern(pcs []uint32) int {
	key := make([]byte, 0, 4*len(pcs))
	for _, pc := range pcs {
		key = binary.LittleEndian.AppendUint32(key, pc)
	}
	if id, ok := m.ids[string(key)]; ok {
		return id
	}
	m.sets = append(m.sets, pcs)
	m.ids[string(key)] = len(m.sets) - 1
	return len(m.sets) - 1
}

func (m *machine) start() int {
	return m.intern(m.follow([]uint32{uint32(m.prog.Start)}))
}

func (m *machine) step(set int, prev, r rune) int {
	key := move{set, prev, r}
	if next, ok := m.steps[key]; ok {
		return next
	}
	var next []uint32
	for _, pc := range m.resolve(m.sets[set], prev, r) {
		inst := m.prog.Inst[pc]
		if inst.Op != syntax.InstMatch && inst.MatchRune(r) {
			next = append(next, inst.Out)
		}
	}
	id := m.intern(m.follow(next))
	m.steps[key] = id
	return id
}

func (m *machine) accepts(set int, prev rune) bool {
	key := move{set, prev, 0}
	if accepted, ok := m.accepting[key]; ok {
		return accepted
	}
	accepted := false
	for _, pc := range m.resolve(m.sets[set], prev, -1) {
		if m.prog.Inst[pc].Op == syntax.InstMatch {
			accepted = true
			break
		}
	}
	m.accepting[key] = accepted
	return accepted
}

// Adds the edges of every rune range the machine reads, case folds included, so each interval between edges reads alike.
func (m *machine) cuts(into map[rune]bool) {
	for _, inst := range m.prog.Inst {
		if inst.Op != syntax.InstRune && inst.Op != syntax.InstRune1 {
			continue
		}
		ranges := inst.Rune
		if len(ranges) == 1 {
			ranges = []rune{ranges[0], ranges[0]}
		}
		for i := 0; i+1 < len(ranges); i += 2 {
			into[ranges[i]], into[ranges[i+1]+1] = true, true
			if syntax.Flags(inst.Arg)&syntax.FoldCase == 0 {
				continue
			}
			for _, edge := range []rune{ranges[i], ranges[i+1]} {
				for folded := unicode.SimpleFold(edge); folded != edge; folded = unicode.SimpleFold(folded) {
					into[folded], into[folded+1] = true, true
				}
			}
		}
	}
}

// Picks one rune standing for every rune in [low, high), preferring a printable one so an example reads as text.
func representative(low, high rune) rune {
	for r := low; r < high && r < low+128; r++ {
		if unicode.IsPrint(r) {
			return r
		}
	}
	return low
}

// Reduces a rune to the one class its assertions read: a newline, a word rune or any other.
func class(r rune) rune {
	switch {
	case r == '\n':
		return '\n'
	case r == '_' || ('0' <= r && r <= '9') || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z'):
		return 'a'
	}
	return ' '
}

// Lists one representative rune per interval that a and b, when given, read alike, the newline and word edges included.
func alphabet(a, b *machine) []rune {
	edges := map[rune]bool{0: true, '\n': true, '\n' + 1: true, '0': true, '9' + 1: true, 'A': true, 'Z' + 1: true, '_': true, '_' + 1: true, 'a': true, 'z' + 1: true}
	a.cuts(edges)
	if b != nil {
		b.cuts(edges)
	}
	var sorted []rune
	for edge := range edges {
		if edge >= 0 && edge <= unicode.MaxRune {
			sorted = append(sorted, edge)
		}
	}
	slices.Sort(sorted)
	sorted = append(sorted, unicode.MaxRune+1)
	out := make([]rune, 0, len(sorted)-1)
	for i := 0; i+1 < len(sorted); i++ {
		out = append(out, representative(sorted[i], sorted[i+1]))
	}
	return out
}

// state is one product state: a's set, b's set and the previous rune's class.
type state struct {
	a, b int
	prev rune
}

type node struct {
	state
	parent int
	r      rune
}

// Searches breadth-first for the shortest text a accepts and b, when given, does not, reporting whether one was found and whether the search finished within stateLimit and workLimit.
func search(a, b *machine) (string, bool, bool) {
	runes := alphabet(a, b)
	first := state{a: a.start(), prev: -1}
	if b != nil {
		first.b = b.start()
	}
	nodes := []node{{state: first, parent: -1}}
	seen := map[state]bool{first: true}
	work := 0
	for i := 0; i < len(nodes); i++ {
		n := nodes[i]
		if a.accepts(n.a, n.prev) && (b == nil || !b.accepts(n.b, n.prev)) {
			return path(nodes, i), true, true
		}
		// work counts the states each step advances, cached or not, so a pair runs out of work at the same step it always did.
		cost := len(a.sets[n.a])
		if b != nil {
			cost += len(b.sets[n.b])
		}
		for _, r := range runes {
			na := a.step(n.a, n.prev, r)
			if len(a.sets[na]) == 0 {
				continue
			}
			next := node{state: state{a: na, prev: class(r)}, parent: i, r: r}
			if b != nil {
				next.b = b.step(n.b, n.prev, r)
			}
			work += cost
			if work >= workLimit {
				return "", false, false
			}
			if seen[next.state] {
				continue
			}
			if len(seen) >= stateLimit {
				return "", false, false
			}
			seen[next.state] = true
			nodes = append(nodes, next)
		}
	}
	return "", false, true
}

func path(nodes []node, i int) string {
	var runes []rune
	for ; nodes[i].parent >= 0; i = nodes[i].parent {
		runes = append(runes, nodes[i].r)
	}
	slices.Reverse(runes)
	var text strings.Builder
	for _, r := range runes {
		text.WriteRune(r)
	}
	return text.String()
}
