package text

import (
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
	prog *syntax.Prog
	sets [][]uint32
	// ids finds a set by the hash of its instructions, chaining sets that share a hash through later, so a set is kept once rather than again as a map key.
	ids   map[uint64]int32
	later []int32
	// rows numbers, per set and previous class, that pair's row in steps plus one, or 0 while no step has read it, so a set costs four numbers until a step reads it.
	// A row holds one entry per alphabet rune: the next set's number plus one, or 0 while not yet worked out.
	rows  [][classes]int32
	steps [][]int32
	// accepting holds, per set, one entry per previous class: 0 while not yet worked out, 1 for rejecting and 2 for accepting.
	accepting [][classes]int8
	runes     int
	// followed and resolved mark the instructions one follow or resolve call has visited by that call's generation, so no call allocates a set of its own.
	followed, resolved    []uint32
	followGen, resolveGen uint32
	// The buffers below are reused by every call, so follow and resolve return slices valid only until their next call, and intern copies a set before keeping it.
	pending, followOut, queue, kept, next []uint32
}

// classes counts the previous-rune classes a step reads: the text's start, a newline, a word rune and any other.
const classes = 4

// Numbers the class of the previous rune as an index into a set's tables.
func classIndex(prev rune) int {
	switch prev {
	case -1:
		return 0
	case '\n':
		return 1
	case 'a':
		return 2
	}
	return 3
}

func compileMachine(source string) (*machine, error) {
	inner, err := syntax.Parse(source, syntax.Perl)
	if err != nil {
		return nil, err
	}
	anything := &syntax.Regexp{Op: syntax.OpStar, Flags: syntax.Perl, Sub: []*syntax.Regexp{{Op: syntax.OpAnyChar}}}
	parsed := &syntax.Regexp{Op: syntax.OpConcat, Sub: []*syntax.Regexp{anything, inner, anything}}
	return buildMachine(parsed.Simplify())
}

func compileExactMachine(source string) (*machine, error) {
	parsed, err := syntax.Parse("(?s)\\A(?:"+source+")\\z", syntax.Perl)
	if err != nil {
		return nil, err
	}
	return buildMachine(parsed.Simplify())
}

func buildMachine(parsed *syntax.Regexp) (*machine, error) {
	prog, err := syntax.Compile(parsed)
	if err != nil {
		return nil, err
	}
	return &machine{
		prog:     prog,
		ids:      map[uint64]int32{},
		followed: make([]uint32, len(prog.Inst)),
		resolved: make([]uint32, len(prog.Inst)),
	}, nil
}

// Follows every instruction that consumes nothing and asserts nothing, keeping rune, match and empty-width instructions.
func (m *machine) follow(pcs []uint32) []uint32 {
	m.followGen++
	out := m.followOut[:0]
	pending := append(m.pending[:0], pcs...)
	for len(pending) > 0 {
		pc := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if m.followed[pc] == m.followGen {
			continue
		}
		m.followed[pc] = m.followGen
		inst := m.prog.Inst[pc]
		switch inst.Op {
		case syntax.InstAlt, syntax.InstAltMatch:
			pending = append(pending, inst.Arg, inst.Out)
		case syntax.InstCapture, syntax.InstNop:
			pending = append(pending, inst.Out)
		case syntax.InstFail:
		default:
			out = append(out, pc)
		}
	}
	m.pending = pending
	slices.Sort(out)
	m.followOut = out
	return out
}

// Passes each empty-width instruction whose assertion holds between prev and next, where -1 stands for the text's start or end, visiting each instruction once so a cycle of assertions ends.
func (m *machine) resolve(pcs []uint32, prev, next rune) []uint32 {
	context := syntax.EmptyOpContext(prev, next)
	m.resolveGen++
	gen := m.resolveGen
	kept := m.kept[:0]
	queue := append(m.queue[:0], pcs...)
	for head := 0; head < len(queue); head++ {
		pc := queue[head]
		if m.resolved[pc] == gen {
			continue
		}
		m.resolved[pc] = gen
		inst := m.prog.Inst[pc]
		if inst.Op != syntax.InstEmptyWidth {
			kept = append(kept, pc)
			continue
		}
		if syntax.EmptyOp(inst.Arg)&^context == 0 {
			queue = append(queue, m.follow([]uint32{inst.Out})...)
		}
	}
	m.queue = queue
	slices.Sort(kept)
	m.kept = kept
	return kept
}

// Drops every state set, step and acceptance worked out so far and sizes the step tables for a search over that many alphabet runes, so a machine holds only what its current search reached.
func (m *machine) forget(runes int) {
	m.sets = nil
	clear(m.ids)
	m.later = nil
	m.rows = nil
	m.steps = nil
	m.accepting = nil
	m.runes = runes
}

// Numbers a sorted state set, giving the same set the same number every time.
func (m *machine) intern(pcs []uint32) int {
	hash := uint64(14695981039346656037)
	for _, pc := range pcs {
		hash = (hash ^ uint64(pc)) * 1099511628211
	}
	first, found := m.ids[hash]
	if found {
		for id := first; id >= 0; id = m.later[id] {
			if slices.Equal(m.sets[id], pcs) {
				return int(id)
			}
		}
	}
	m.sets = append(m.sets, slices.Clone(pcs))
	m.rows = append(m.rows, [classes]int32{})
	m.accepting = append(m.accepting, [classes]int8{})
	next := int32(-1)
	if found {
		next = first
	}
	m.later = append(m.later, next)
	m.ids[hash] = int32(len(m.sets) - 1)
	return len(m.sets) - 1
}

func (m *machine) start() int {
	return m.intern(m.follow([]uint32{uint32(m.prog.Start)}))
}

// Steps set on rune r, the i-th rune of the search's alphabet, read after a rune of class prev.
func (m *machine) step(set int, prev rune, i int, r rune) int {
	at := &m.rows[set][classIndex(prev)]
	if *at == 0 {
		m.steps = append(m.steps, make([]int32, m.runes))
		*at = int32(len(m.steps))
	}
	row := m.steps[*at-1]
	if next := row[i]; next > 0 {
		return int(next - 1)
	}
	next := m.next[:0]
	for _, pc := range m.resolve(m.sets[set], prev, r) {
		inst := m.prog.Inst[pc]
		if inst.Op != syntax.InstMatch && inst.MatchRune(r) {
			next = append(next, inst.Out)
		}
	}
	m.next = next
	id := m.intern(m.follow(next))
	row[i] = int32(id + 1)
	return id
}

func (m *machine) accepts(set int, prev rune) bool {
	known := &m.accepting[set][classIndex(prev)]
	if *known > 0 {
		return *known == 2
	}
	accepted := false
	for _, pc := range m.resolve(m.sets[set], prev, -1) {
		if m.prog.Inst[pc].Op == syntax.InstMatch {
			accepted = true
			break
		}
	}
	*known = 1
	if accepted {
		*known = 2
	}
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
// state and node hold 32-bit fields, since a search keeps one of each per state it visits and stateLimit keeps every number in range.
type state struct {
	a, b int32
	prev rune
}

type node struct {
	state
	parent int32
	r      rune
}

// Searches breadth-first for the shortest text a accepts and b, when given, does not, reporting whether one was found and whether the search finished within stateLimit and workLimit.
func search(a, b *machine) (string, bool, bool) {
	runes := alphabet(a, b)
	a.forget(len(runes))
	if b != nil {
		b.forget(len(runes))
	}
	first := state{a: int32(a.start()), prev: -1}
	if b != nil {
		first.b = int32(b.start())
	}
	nodes := []node{{state: first, parent: -1}}
	seen := map[state]struct{}{first: {}}
	work := 0
	for i := 0; i < len(nodes); i++ {
		n := nodes[i]
		if a.accepts(int(n.a), n.prev) && (b == nil || !b.accepts(int(n.b), n.prev)) {
			return path(nodes, i), true, true
		}
		// work counts the states each step advances, cached or not, so a pair runs out of work at the same step it always did.
		cost := len(a.sets[n.a])
		if b != nil {
			cost += len(b.sets[n.b])
		}
		for k, r := range runes {
			na := a.step(int(n.a), n.prev, k, r)
			if len(a.sets[na]) == 0 {
				continue
			}
			next := node{state: state{a: int32(na), prev: class(r)}, parent: int32(i), r: r}
			if b != nil {
				next.b = int32(b.step(int(n.b), n.prev, k, r))
			}
			work += cost
			if work >= workLimit {
				return "", false, false
			}
			if _, ok := seen[next.state]; ok {
				continue
			}
			if len(seen) >= stateLimit {
				return "", false, false
			}
			seen[next.state] = struct{}{}
			nodes = append(nodes, next)
		}
	}
	return "", false, true
}

func path(nodes []node, i int) string {
	var runes []rune
	for ; nodes[i].parent >= 0; i = int(nodes[i].parent) {
		runes = append(runes, nodes[i].r)
	}
	slices.Reverse(runes)
	var text strings.Builder
	for _, r := range runes {
		text.WriteRune(r)
	}
	return text.String()
}
