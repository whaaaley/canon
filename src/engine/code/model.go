package code

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"sync"
)

type rule struct {
	Type    string  `json:"type"`
	Members []*rule `json:"members"`
	Content *rule   `json:"content"`
	Name    string  `json:"name"`
	Value   any     `json:"value"`
	Named   bool    `json:"named"`
}

type symbol struct {
	name  string
	named bool
}

type edge struct {
	on, to int
}

type automaton struct {
	edges  [][]edge
	empty  [][]int
	start  int
	accept int
}

func (a *automaton) state() int {
	a.edges = append(a.edges, nil)
	a.empty = append(a.empty, nil)
	return len(a.edges) - 1
}

func (a *automaton) closure(states []int) []int {
	seen := map[int]bool{}
	stack := append([]int(nil), states...)
	for len(stack) > 0 {
		s := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[s] {
			continue
		}
		seen[s] = true
		stack = append(stack, a.empty[s]...)
	}
	out := make([]int, 0, len(seen))
	for s := range seen {
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

type kind struct {
	sym      symbol
	leaf     bool
	texts    []string
	free     bool
	children *automaton
}

type model struct {
	kinds     []*kind
	index     map[symbol]int
	root      int
	reach     [][]bool
	reachOnce sync.Once
}

type builder struct {
	rules   map[string]*rule
	inline  map[string]bool
	m       *model
	sources map[int][]*rule
	active  map[string]bool
	parents map[string]bool
	foreign map[int]bool
	done    map[int]bool
	dirty   map[int]bool
}

type data struct {
	Root    string           `json:"root"`
	Rules   map[string]*rule `json:"rules"`
	Inline  []string         `json:"inline"`
	Super   []string         `json:"supertypes"`
	Parents []string         `json:"parents"`
}

func buildModel(source string) *model {
	var g data
	_ = json.Unmarshal([]byte(source), &g)
	b := &builder{rules: g.Rules, inline: map[string]bool{}, m: &model{index: map[symbol]int{}}, sources: map[int][]*rule{}, active: map[string]bool{}, parents: map[string]bool{}, foreign: map[int]bool{}, done: map[int]bool{}, dirty: map[int]bool{}}
	for _, name := range g.Parents {
		b.parents[name] = true
	}
	for _, name := range append(g.Inline, g.Super...) {
		b.inline[name] = true
	}
	b.m.root = b.kind(symbol{g.Root, true})
	b.sources[b.m.root] = []*rule{g.Rules[g.Root]}
	for done := 0; done < len(b.m.kinds); done++ {
		b.finish(done)
	}
	for len(b.dirty) > 0 {
		for _, i := range slices.Sorted(maps.Keys(b.dirty)) {
			delete(b.dirty, i)
			b.finish(i)
		}
		for done := 0; done < len(b.m.kinds); done++ {
			if !b.done[done] {
				b.finish(done)
			}
		}
	}
	return b.m
}

func (b *builder) hidden(name string) bool {
	return strings.HasPrefix(name, "_") || b.inline[name]
}

func (b *builder) kind(s symbol) int {
	if i, ok := b.m.index[s]; ok {
		return i
	}
	b.m.kinds = append(b.m.kinds, &kind{sym: s})
	i := len(b.m.kinds) - 1
	b.m.index[s] = i
	if !s.named {
		b.m.kinds[i].leaf = true
		b.m.kinds[i].texts = []string{s.name}
	}
	return i
}

func (b *builder) finish(i int) {
	b.done[i] = true
	k := b.m.kinds[i]
	if !k.sym.named {
		return
	}
	k.leaf, k.texts, k.free, k.children = false, nil, false, nil
	if b.foreign[i] {
		k.leaf, k.free = true, true
		return
	}
	sources := b.sources[i]
	if r, ok := b.rules[k.sym.name]; ok && !slices.Contains(sources, r) {
		sources = append(sources, r)
	}
	if len(sources) == 0 {
		k.leaf, k.free = true, true
		return
	}
	if len(sources) > 0 && !slices.ContainsFunc(sources, func(r *rule) bool { return !tokenish(r) }) && !b.parents[k.sym.name] {
		k.leaf = true
		for _, r := range sources {
			texts, finite := fixedTexts(r)
			k.texts = append(k.texts, texts...)
			k.free = k.free || !finite
		}
		return
	}
	a := &automaton{}
	a.start, a.accept = a.state(), a.state()
	for _, r := range sources {
		from, to := b.compile(a, r)
		a.empty[a.start] = append(a.empty[a.start], from)
		a.empty[to] = append(a.empty[to], a.accept)
	}
	k.children = a
}

func tokenish(r *rule) bool {
	switch r.Type {
	case "STRING", "PATTERN", "TOKEN", "IMMEDIATE_TOKEN":
		return true
	case "PREC", "PREC_LEFT", "PREC_RIGHT", "PREC_DYNAMIC", "RESERVED":
		return tokenish(r.Content)
	case "CHOICE":
		for _, m := range r.Members {
			if m.Type != "BLANK" && !tokenish(m) {
				return false
			}
		}
		return true
	}
	return false
}

func fixedTexts(r *rule) ([]string, bool) {
	switch r.Type {
	case "STRING":
		return []string{r.Value.(string)}, true
	case "PREC", "PREC_LEFT", "PREC_RIGHT", "PREC_DYNAMIC", "RESERVED", "TOKEN", "IMMEDIATE_TOKEN":
		return fixedTexts(r.Content)
	case "CHOICE":
		var out []string
		for _, m := range r.Members {
			texts, finite := fixedTexts(m)
			if !finite {
				return nil, false
			}
			out = append(out, texts...)
		}
		return out, true
	}
	return nil, false
}

func (b *builder) compile(a *automaton, r *rule) (int, int) {
	switch r.Type {
	case "SEQ":
		from := a.state()
		at := from
		for _, m := range r.Members {
			s, e := b.compile(a, m)
			a.empty[at] = append(a.empty[at], s)
			at = e
		}
		return from, at
	case "CHOICE":
		from, to := a.state(), a.state()
		for _, m := range r.Members {
			s, e := b.compile(a, m)
			a.empty[from] = append(a.empty[from], s)
			a.empty[e] = append(a.empty[e], to)
		}
		return from, to
	case "REPEAT", "REPEAT1":
		from, to := a.state(), a.state()
		s, e := b.compile(a, r.Content)
		a.empty[from] = append(a.empty[from], s)
		a.empty[e] = append(a.empty[e], s, to)
		if r.Type == "REPEAT" {
			a.empty[from] = append(a.empty[from], to)
		}
		return from, to
	case "FIELD", "PREC", "PREC_LEFT", "PREC_RIGHT", "PREC_DYNAMIC", "RESERVED":
		return b.compile(a, r.Content)
	case "STRING":
		return b.step(a, b.kind(symbol{r.Value.(string), false}))
	case "TOKEN", "IMMEDIATE_TOKEN":
		if texts, finite := fixedTexts(r.Content); finite {
			from, to := a.state(), a.state()
			for _, text := range texts {
				s, e := b.step(a, b.kind(symbol{text, false}))
				a.empty[from] = append(a.empty[from], s)
				a.empty[e] = append(a.empty[e], to)
			}
			return from, to
		}
	case "ALIAS":
		if !r.Named {
			return b.step(a, b.plain(r))
		}
		return b.step(a, b.alias(r))
	case "SYMBOL":
		if !b.hidden(r.Name) {
			return b.step(a, b.kind(symbol{r.Name, true}))
		}
		if b.active[r.Name] {
			return b.anyOf(a, b.reachable(r.Name, map[string]bool{}))
		}
		if b.rules[r.Name] == nil {
			break
		}
		b.active[r.Name] = true
		defer delete(b.active, r.Name)
		return b.compile(a, b.rules[r.Name])
	}
	s := a.state()
	return s, s
}

func (b *builder) step(a *automaton, k int) (int, int) {
	from, to := a.state(), a.state()
	a.edges[from] = append(a.edges[from], edge{k, to})
	return from, to
}

func (b *builder) anyOf(a *automaton, kinds []int) (int, int) {
	hub := a.state()
	for _, k := range kinds {
		a.edges[hub] = append(a.edges[hub], edge{k, hub})
	}
	return hub, hub
}

func (b *builder) plain(r *rule) int {
	k := b.kind(symbol{r.Value.(string), false})
	kd := b.m.kinds[k]
	texts, finite := fixedTexts(r.Content)
	if !finite {
		kd.free = true
	}
	for _, text := range texts {
		if !slices.Contains(kd.texts, text) {
			kd.texts = append(kd.texts, text)
		}
	}
	return k
}

func (b *builder) alias(r *rule) int {
	i := b.kind(symbol{r.Value.(string), true})
	changed := false
	for _, content := range b.renamed(r.Content) {
		switch {
		case content == nil && !b.foreign[i]:
			b.foreign[i] = true
		case content != nil && !slices.Contains(b.sources[i], content):
			b.sources[i] = append(b.sources[i], content)
		default:
			continue
		}
		changed = true
	}
	if changed && b.done[i] {
		b.dirty[i] = true
	}
	return i
}

func (b *builder) renamed(r *rule) []*rule {
	switch r.Type {
	case "CHOICE":
		var out []*rule
		for _, m := range r.Members {
			if m.Type != "BLANK" {
				out = append(out, b.renamed(m)...)
			}
		}
		return out
	case "FIELD", "PREC", "PREC_LEFT", "PREC_RIGHT", "PREC_DYNAMIC", "RESERVED":
		return b.renamed(r.Content)
	case "SYMBOL":
		if !b.hidden(r.Name) || b.rules[r.Name] == nil {
			return []*rule{b.rules[r.Name]}
		}
	}
	return []*rule{r}
}

func (b *builder) reachable(name string, seen map[string]bool) []int {
	if seen[name] {
		return nil
	}
	seen[name] = true
	var out []int
	var walk func(r *rule)
	walk = func(r *rule) {
		switch r.Type {
		case "SYMBOL":
			if b.hidden(r.Name) {
				out = append(out, b.reachable(r.Name, seen)...)
				return
			}
			out = append(out, b.kind(symbol{r.Name, true}))
		case "STRING":
			out = append(out, b.kind(symbol{r.Value.(string), false}))
		case "ALIAS":
			if r.Named {
				out = append(out, b.alias(r))
				return
			}
			out = append(out, b.plain(r))
		case "TOKEN", "IMMEDIATE_TOKEN":
			if texts, finite := fixedTexts(r.Content); finite {
				for _, text := range texts {
					out = append(out, b.kind(symbol{text, false}))
				}
			}
		}
		for _, m := range r.Members {
			walk(m)
		}
		if r.Content != nil && r.Type != "TOKEN" && r.Type != "IMMEDIATE_TOKEN" {
			walk(r.Content)
		}
	}
	if r := b.rules[name]; r != nil {
		walk(r)
	}
	return out
}

func (m *model) holds(outer, inner int) bool {
	m.reachOnce.Do(m.reachAll)
	return m.reach[outer][inner]
}

func (m *model) reachAll() {
	m.reach = make([][]bool, len(m.kinds))
	for k := range m.kinds {
		seen := make([]bool, len(m.kinds))
		todo := []int{k}
		for len(todo) > 0 {
			at := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			a := m.kinds[at].children
			if a == nil {
				continue
			}
			for _, edges := range a.edges {
				for _, e := range edges {
					if !seen[e.on] {
						seen[e.on] = true
						todo = append(todo, e.on)
					}
				}
			}
		}
		m.reach[k] = seen
	}
}
