package code

import (
	"strconv"
	"strings"
)

var (
	stateLimit = 200000
	workLimit  = 20000000
	nodeLimit  = 64
)

type profile struct {
	kind    int
	matched uint64
	has     uint8
}

type derivation struct {
	text     string
	children []int
}

type search struct {
	m        *model
	nodes    []*node
	ids      map[*node]int
	roots    []*node
	banned   uint8
	profiles []profile
	known    map[profile]int
	derived  []derivation
	states   int
	work     int
	byKind   map[int][]*node
}

func newSearch(m *model, roots []*node, banned uint8) (*search, bool) {
	s := &search{m: m, ids: map[*node]int{}, roots: roots, banned: banned, known: map[profile]int{}, byKind: map[int][]*node{}}
	for _, r := range roots {
		s.collect(r)
	}
	return s, len(s.nodes) <= nodeLimit
}

func (s *search) collect(n *node) {
	if n.hole != none {
		return
	}
	if _, ok := s.ids[n]; !ok {
		s.ids[n] = len(s.nodes)
		s.nodes = append(s.nodes, n)
		if k, ok := s.m.index[symbol{n.nodeType, n.named}]; ok {
			s.byKind[k] = append(s.byKind[k], n)
		}
	}
	for _, kid := range n.kids {
		s.collect(kid)
	}
}

func (s *search) rootBits(k int, matched uint64) uint8 {
	var bits uint8
	for i, r := range s.roots {
		switch {
		case r.hole == one && s.m.kinds[k].sym.named:
			bits |= 1 << i
		case r.hole == none && matched&(1<<s.ids[r]) != 0:
			bits |= 1 << i
		}
	}
	return bits
}

func (s *search) add(p profile, d derivation) bool {
	if p.has&s.banned != 0 {
		return false
	}
	if _, ok := s.known[p]; ok {
		return false
	}
	s.known[p] = len(s.profiles)
	s.profiles = append(s.profiles, p)
	s.derived = append(s.derived, d)
	return true
}

func otherText(name string) string {
	switch name {
	case "int_literal":
		return "1"
	case "float_literal":
		return "1.5"
	case "imaginary_literal":
		return "1i"
	case "rune_literal":
		return "'a'"
	case "escape_sequence":
		return `\n`
	case "interpreted_string_literal_content", "raw_string_literal_content":
		return "a"
	}
	return "canonx"
}

func (s *search) leaves() {
	for k, kd := range s.m.kinds {
		if !kd.leaf {
			s.literals(k)
			continue
		}
		texts := append([]string(nil), kd.texts...)
		if kd.free {
			for _, n := range s.byKind[k] {
				if len(n.kids) == 0 {
					texts = append(texts, n.text)
				}
			}
			texts = append(texts, otherText(kd.sym.name))
		}
		for _, text := range texts {
			var matched uint64
			for _, n := range s.byKind[k] {
				if len(n.kids) > 0 || n.text == text {
					matched |= 1 << s.ids[n]
				}
			}
			s.add(profile{k, matched, s.rootBits(k, matched)}, derivation{text: text})
		}
	}
}

func (s *search) literals(k int) {
	for _, n := range s.byKind[k] {
		if len(n.kids) > 0 || n.hole != none {
			continue
		}
		var matched uint64
		for _, other := range s.byKind[k] {
			if len(other.kids) == 0 && other.hole == none && other.text == n.text {
				matched |= 1 << s.ids[other]
			}
		}
		s.add(profile{k, matched, s.rootBits(k, matched)}, derivation{text: n.text})
	}
}

type product struct {
	at     int
	places []uint64
	has    uint8
}

func (p product) key() string {
	var b strings.Builder
	b.WriteString(strconv.Itoa(p.at))
	for _, x := range p.places {
		b.WriteByte(',')
		b.WriteString(strconv.FormatUint(x, 36))
	}
	b.WriteByte('/')
	b.WriteString(strconv.Itoa(int(p.has)))
	return b.String()
}

func advance(kids []*node, places uint64) uint64 {
	for i := 0; i < len(kids); i++ {
		if places&(1<<i) != 0 && kids[i].hole == many {
			places |= 1 << (i + 1)
		}
	}
	return places
}

func (s *search) step(kids []*node, places uint64, p profile) uint64 {
	var next uint64
	for i, kid := range kids {
		if places&(1<<i) == 0 {
			continue
		}
		switch {
		case kid.hole == many:
			next |= 1 << i
		case kid.hole == one:
			if s.m.kinds[p.kind].sym.named {
				next |= 1 << (i + 1)
			}
		case p.matched&(1<<s.ids[kid]) != 0:
			next |= 1 << (i + 1)
		}
	}
	return advance(kids, next)
}

type visit struct {
	state  product
	parent int
	via    int
}

func (s *search) inner(k int) (bool, bool) {
	a := s.m.kinds[k].children
	qs := s.byKind[k]
	start := product{at: a.start, places: make([]uint64, len(qs))}
	for i, q := range qs {
		start.places[i] = advance(q.kids, 1)
	}
	visits := []visit{{state: start, parent: -1, via: -1}}
	seen := map[string]bool{start.key(): true}
	grew := false
	for head := 0; head < len(visits); head++ {
		cur := visits[head]
		closed := a.closure([]int{cur.state.at})
		for _, st := range closed {
			if st == a.accept {
				var matched uint64
				for i, q := range qs {
					if len(q.kids) > 0 && cur.state.places[i]&(1<<len(q.kids)) != 0 {
						matched |= 1 << s.ids[q]
					}
				}
				p := profile{k, matched, cur.state.has | s.rootBits(k, matched)}
				if s.add(p, derivation{children: path(visits, head)}) {
					grew = true
				}
			}
			for _, e := range a.edges[st] {
				for id, p := range s.profiles {
					if p.kind != e.on {
						continue
					}
					s.work++
					if s.work > workLimit {
						return grew, false
					}
					next := product{at: e.to, places: make([]uint64, len(qs)), has: cur.state.has | p.has}
					for i, q := range qs {
						next.places[i] = s.step(q.kids, cur.state.places[i], p)
					}
					key := next.key()
					if seen[key] {
						continue
					}
					seen[key] = true
					s.states++
					if s.states > stateLimit {
						return grew, false
					}
					visits = append(visits, visit{state: next, parent: head, via: id})
				}
			}
		}
	}
	return grew, true
}

func path(visits []visit, at int) []int {
	var out []int
	for at > 0 {
		out = append(out, visits[at].via)
		at = visits[at].parent
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func (s *search) run(goal uint8) (string, outcome) {
	s.leaves()
	for {
		grew := false
		for k, kd := range s.m.kinds {
			if kd.leaf {
				continue
			}
			g, complete := s.inner(k)
			if !complete {
				return "", limited
			}
			grew = grew || g
		}
		for id, p := range s.profiles {
			if p.kind == s.m.root && p.has&goal == goal {
				return s.print(id), foundTree
			}
		}
		if !grew {
			return "", noTree
		}
	}
}

func (s *search) print(id int) string {
	var b strings.Builder
	var walk func(id int, tight bool)
	walk = func(id int, tight bool) {
		d := s.derived[id]
		if d.children == nil {
			b.WriteString(d.text)
			if !tight {
				b.WriteByte(' ')
			}
			return
		}
		kind := s.profiles[id].kind
		name := s.m.kinds[kind].sym.name
		inside := tight || strings.HasSuffix(name, "string_literal")
		for _, c := range d.children {
			walk(c, inside)
			if kind == s.m.root || name == "statement_list" {
				b.WriteByte('\n')
			}
		}
	}
	walk(id, false)
	return b.String()
}
