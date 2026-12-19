package code

import (
	"bytes"
	"errors"
	"regexp"
	"strings"

	"github.com/whaaaley/treescan"
)

type node struct {
	nodeType string
	named    bool
	text     string
	hole     hole
	name     string
	kids     []*node
}

type Pattern struct {
	language string
	code     string
	root     *node
	literal  []byte
	repeated bool
	roots    []bool
	descend  []bool
}

var holeName = regexp.MustCompile(`\$(\$\$)?([A-Za-z_][A-Za-z0-9_]*)?`)

var placeholder = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var underscored = regexp.MustCompile(`(^|[^A-Za-z0-9_$])(_+[A-Za-z0-9_]*)`)

func Compile(language, code string) (*Pattern, error) {
	g, ok := languages[language]
	if !ok {
		return nil, errors.New("unknown language " + language)
	}
	if !treescan.Available || g.load == nil {
		return nil, errors.New(language + " code patterns need canon built with cgo")
	}
	marker := g.expando
	if marker != "$" && marker != "_" && strings.Contains(code, marker) {
		return nil, errors.New("code must not hold " + marker)
	}
	names := map[string]bool{}
	rewritten := outsideQuotes(code, func(h string) string {
		prefix, name := marker, strings.TrimLeft(h, "$")
		if strings.HasPrefix(h, "$$$") {
			prefix = marker + marker + marker
		}
		if name == "" {
			name = "_"
		}
		names[prefix+name] = true
		return prefix + name
	})
	if marker == "_" {
		for _, m := range underscored.FindAllStringSubmatch(outsideQuotes(code, func(string) string { return " " }), -1) {
			if names[m[2]] {
				return nil, errors.New("code names " + m[2] + ", which a placeholder becomes in " + language)
			}
		}
	}
	found, ok := g.pick(rewritten)
	if !ok {
		return nil, errors.New("code does not parse as one " + language + " declaration, statement or expression")
	}
	found = holes(found, marker, names)
	if found.hole == many {
		return nil, errors.New("code must hold more than a $$$ placeholder")
	}
	p := &Pattern{language: language, code: code, root: found}
	p.literal = []byte(longestLiteral(p.root))
	p.repeated = repeats(p.root, map[string]bool{})
	p.roots, p.descend = tables(g, p.root)
	return p, nil
}

func outsideQuotes(code string, replace func(string) string) string {
	var out strings.Builder
	for len(code) > 0 {
		start := strings.IndexAny(code, "\"'`/")
		for start >= 0 && code[start] == '/' && !strings.HasPrefix(code[start:], "//") && !strings.HasPrefix(code[start:], "/*") {
			next := strings.IndexAny(code[start+1:], "\"'`/")
			if next < 0 {
				start = -1
				break
			}
			start += 1 + next
		}
		if start < 0 {
			start = len(code)
		}
		out.WriteString(holeName.ReplaceAllStringFunc(code[:start], replace))
		code = code[start:]
		if code == "" {
			break
		}
		end := closing(code)
		out.WriteString(code[:end])
		code = code[end:]
	}
	return out.String()
}

func closing(code string) int {
	switch {
	case strings.HasPrefix(code, "//"):
		if end := strings.IndexByte(code, '\n'); end >= 0 {
			return end
		}
		return len(code)
	case strings.HasPrefix(code, "/*"):
		if end := strings.Index(code[2:], "*/"); end >= 0 {
			return end + 4
		}
		return len(code)
	}
	quote := code[0]
	for i := 1; i < len(code); i++ {
		switch {
		case code[i] == '\\' && quote != '`':
			i++
		case code[i] == quote:
			return i + 1
		}
	}
	return len(code)
}

func (g *grammar) wrap(code string) string {
	return g.prefix + code + "\n"
}

func (g *grammar) parse(source []byte) (file, bool) {
	nodes, ok := g.language().Scratch(source)
	return file{lang: g.language(), nodes: nodes, source: source}, ok && len(nodes) > 0
}

func (g *grammar) pick(code string) (*node, bool) {
	f, ok := g.parse([]byte(g.wrap(code)))
	if !ok {
		return nil, false
	}
	at := -1
	for kid := range f.nodes[0].Kids(f.nodes, 0) {
		k := f.nodes[kid]
		if k.Extra || k.Start < uint32(len(g.prefix)) || k.End == k.Start {
			continue
		}
		if at >= 0 {
			return nil, false
		}
		at = kid
	}
	if at < 0 {
		return nil, false
	}
	for {
		next := -1
		for kid := range f.nodes[at].Kids(f.nodes, at) {
			k := f.nodes[kid]
			if !k.Extra && k.Start == f.nodes[at].Start && k.End == f.nodes[at].End {
				next = kid
			}
		}
		if next < 0 {
			return build(f, at), true
		}
		at = next
	}
}

func build(f file, at int) *node {
	n := f.nodes[at]
	out := &node{nodeType: f.lang.Name(n.Symbol), named: n.Named, text: string(f.bytes(at))}
	for kid := range n.Kids(f.nodes, at) {
		if !f.nodes[kid].Extra {
			out.kids = append(out.kids, build(f, kid))
		}
	}
	return out
}

func holes(n *node, marker string, names map[string]bool) *node {
	if name, ok := strings.CutPrefix(n.text, marker+marker+marker); ok && names[n.text] && placeholder.MatchString(name) {
		n.hole, n.name, n.kids = many, name, nil
		return n
	}
	if name, ok := strings.CutPrefix(n.text, marker); ok && names[n.text] && placeholder.MatchString(name) {
		n.hole, n.name, n.kids = one, name, nil
		return n
	}
	for i, kid := range n.kids {
		n.kids[i] = holes(kid, marker, names)
	}
	if len(n.kids) == 1 && n.kids[0].hole != none && n.kids[0].text == n.text {
		return n.kids[0]
	}
	return n
}

func longestLiteral(n *node) string {
	if n.hole != none {
		return ""
	}
	if len(n.kids) == 0 {
		return n.text
	}
	best := ""
	for _, kid := range n.kids {
		if s := longestLiteral(kid); len(s) > len(best) {
			best = s
		}
	}
	return best
}

func repeats(n *node, seen map[string]bool) bool {
	if n.hole != none {
		if n.name == "_" {
			return false
		}
		if seen[n.name] {
			return true
		}
		seen[n.name] = true
		return false
	}
	for _, kid := range n.kids {
		if repeats(kid, seen) {
			return true
		}
	}
	return false
}

func (p *Pattern) Language() string { return p.language }

func (p *Pattern) Repeated() bool { return p.repeated }

func (p *Pattern) Wants(source []byte) bool {
	return bytes.Contains(source, p.literal)
}

func (p *Pattern) MatchSnippet(code string) (matched, parsed bool) {
	return p.parseAndFind([]byte(languages[p.language].wrap(code)))
}

func (p *Pattern) Match(source []byte) (matched, parsed bool) {
	if !bytes.Contains(source, p.literal) {
		return false, true
	}
	return p.parseAndFind(source)
}

func (p *Pattern) parseAndFind(source []byte) (matched, parsed bool) {
	g := languages[p.language]
	g.mu.Lock()
	var parser *Parser
	if n := len(g.idle); n > 0 {
		parser, g.idle = g.idle[n-1], g.idle[:n-1]
	} else {
		parser = NewParser(p.language)
	}
	g.mu.Unlock()
	found := []bool{false}
	parsed = parser.FindEach(source, []*Pattern{p}, found)
	g.mu.Lock()
	g.idle = append(g.idle, parser)
	g.mu.Unlock()
	return found[0], parsed
}

func Clash(required, forbidden *Pattern) (Verdict, string) {
	if forbidden.repeated {
		return Undecided, Repeated
	}
	example := required.code
	if instance, ok := required.instance(); ok {
		example = instance
		if covered(forbidden.root, required.root) {
			return Clashes, example
		}
	}
	witness, result := decide([]*Pattern{required, forbidden}, 2, 1)
	return judge(witness, result, example, func(src []byte) bool {
		hitRequired, parsed := required.Match(src)
		hitForbidden, _ := forbidden.Match(src)
		return parsed && hitRequired && !hitForbidden
	})
}

func Coexist(a, b *Pattern) (Verdict, string) {
	witness, result := decide([]*Pattern{a, b}, 0, 3)
	return judge(witness, result, "", func(src []byte) bool {
		hitA, parsed := a.Match(src)
		hitB, _ := b.Match(src)
		return parsed && hitA && hitB
	})
}

func judge(witness string, result outcome, example string, holds func([]byte) bool) (Verdict, string) {
	switch result {
	case noTree:
		return Clashes, example
	case foundTree:
		if holds([]byte(witness)) {
			return Escapes, ""
		}
		return Undecided, NoParse
	case refused:
		return Undecided, Repeated
	case limited:
	}
	return Undecided, Limit
}

func decide(patterns []*Pattern, banned, goal uint8) (string, outcome) {
	var roots []*node
	for _, p := range patterns {
		if p.repeated {
			return "", refused
		}
		roots = append(roots, p.root)
	}
	s, ok := newSearch(languages[patterns[0].language].model(), roots, banned)
	if !ok {
		return "", limited
	}
	return s.run(goal)
}

func (p *Pattern) instance() (string, bool) {
	names := map[string]string{}
	code := outsideQuotes(p.code, func(h string) string {
		if strings.HasPrefix(h, "$$$") {
			return ""
		}
		if text, ok := names[h]; ok {
			return text
		}
		names[h] = "canonHole" + strings.Repeat("X", len(names)+1)
		return names[h]
	})
	hit, parsed := p.Match([]byte(languages[p.language].wrap(code)))
	return code, hit && parsed
}

func covered(f, p *node) bool {
	if cover(f, p) {
		return true
	}
	for _, kid := range p.kids {
		if covered(f, kid) {
			return true
		}
	}
	return false
}

func cover(f, p *node) bool {
	if f.hole == one {
		return p.hole == one || p.hole == none && p.named
	}
	if p.hole != none || f.nodeType != p.nodeType || f.named != p.named {
		return false
	}
	if len(f.kids) == 0 {
		return len(p.kids) == 0 && f.text == p.text
	}
	return coverSequence(f.kids, p.kids)
}

func coverSequence(fs, ps []*node) bool {
	if len(fs) == 0 {
		return len(ps) == 0
	}
	if fs[0].hole == many {
		for take := 0; take <= len(ps); take++ {
			if coverSequence(fs[1:], ps[take:]) {
				return true
			}
		}
		return false
	}
	if len(ps) == 0 || ps[0].hole == many {
		return false
	}
	return cover(fs[0], ps[0]) && coverSequence(fs[1:], ps[1:])
}
