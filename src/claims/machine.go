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
type machine struct {
	prog *syntax.Prog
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
	return &machine{prog}, nil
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

func (m *machine) start() []uint32 {
	return m.follow([]uint32{uint32(m.prog.Start)})
}

func (m *machine) step(pcs []uint32, prev, r rune) []uint32 {
	var next []uint32
	for _, pc := range m.resolve(pcs, prev, r) {
		inst := m.prog.Inst[pc]
		if inst.Op != syntax.InstMatch && inst.MatchRune(r) {
			next = append(next, inst.Out)
		}
	}
	return m.follow(next)
}

func (m *machine) accepts(pcs []uint32, prev rune) bool {
	for _, pc := range m.resolve(pcs, prev, -1) {
		if m.prog.Inst[pc].Op == syntax.InstMatch {
			return true
		}
	}
	return false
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

type node struct {
	a, b   []uint32
	prev   rune
	parent int
	r      rune
}

// Packs both machines' states and the previous rune's class into one string, a's length first so no two states share a key.
func (n node) key() string {
	out := make([]byte, 0, 4*(len(n.a)+len(n.b)+2))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(n.a)))
	for _, pc := range n.a {
		out = binary.LittleEndian.AppendUint32(out, pc)
	}
	for _, pc := range n.b {
		out = binary.LittleEndian.AppendUint32(out, pc)
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(n.prev))
	return string(out)
}

// Searches breadth-first for the shortest text a accepts and b, when given, does not, reporting whether one was found and whether the search finished within stateLimit and workLimit.
func search(a, b *machine) (string, bool, bool) {
	runes := alphabet(a, b)
	var bStart []uint32
	if b != nil {
		bStart = b.start()
	}
	nodes := []node{{a: a.start(), b: bStart, prev: -1, parent: -1}}
	seen := map[string]bool{nodes[0].key(): true}
	work := 0
	for i := 0; i < len(nodes); i++ {
		n := nodes[i]
		if a.accepts(n.a, n.prev) && (b == nil || !b.accepts(n.b, n.prev)) {
			return path(nodes, i), true, true
		}
		for _, r := range runes {
			na := a.step(n.a, n.prev, r)
			if len(na) == 0 {
				continue
			}
			next := node{a: na, prev: class(r), parent: i, r: r}
			if b != nil {
				next.b = b.step(n.b, n.prev, r)
			}
			work += len(n.a) + len(n.b)
			if work >= workLimit {
				return "", false, false
			}
			k := next.key()
			if seen[k] {
				continue
			}
			if len(seen) >= stateLimit {
				return "", false, false
			}
			seen[k] = true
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
