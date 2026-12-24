package code

import "bytes"

func (p *Parser) FindEach(source []byte, ps []*Pattern, found []bool) bool {
	clear(p.roots)
	clear(p.descend)
	for _, pattern := range ps {
		for i, on := range pattern.roots {
			p.roots[i] = p.roots[i] || on
			p.descend[i] = p.descend[i] || pattern.descend[i]
		}
	}
	nodes, ok := p.parser.Scan(source, p.roots, p.descend)
	if !ok {
		return false
	}
	f := file{lang: languages[p.language].language(), nodes: nodes, source: source}
	for at := range nodes {
		if !p.roots[nodes[at].Symbol] {
			continue
		}
		for i, pattern := range ps {
			if !found[i] && pattern.roots[nodes[at].Symbol] && pattern.root.matches(at, f, p.start(pattern)) {
				found[i] = true
			}
		}
	}
	return true
}

func (p *Parser) start(pattern *Pattern) *binds {
	if !pattern.repeated {
		return nil
	}
	p.binds.reset(0)
	return &p.binds
}

func (f file) skip(at, end int) int {
	for at < end && f.nodes[at].Extra {
		at = int(f.nodes[at].Next)
	}
	return at
}

func (f file) bytes(at int) []byte {
	return f.source[f.nodes[at].Start:f.nodes[at].End]
}

func (f file) same(a, b span) bool {
	i, j := a.from, b.from
	for i < a.to && j < b.to {
		if !bytes.Equal(f.bytes(i), f.bytes(j)) {
			return false
		}
		i, j = f.skip(int(f.nodes[i].Next), a.to), f.skip(int(f.nodes[j].Next), b.to)
	}
	return i >= a.to && j >= b.to
}

func (p *node) matches(at int, f file, b *binds) bool {
	n := f.nodes[at]
	if p.hole == one {
		return n.Named && b.bind(p.name, span{at, int(n.Next)}, f)
	}
	if n.Named != p.named || f.lang.Name(n.Symbol) != p.nodeType {
		return false
	}
	end := int(n.Next)
	first := f.skip(at+1, end)
	if len(p.kids) == 0 {
		return first == end && string(f.bytes(at)) == p.text
	}
	mark := b.mark()
	if sequence(p.kids, first, end, f, b) {
		return true
	}
	b.reset(mark)
	return false
}

func sequence(ps []*node, at, end int, f file, b *binds) bool {
	if len(ps) == 0 {
		return at == end
	}
	mark := b.mark()
	if ps[0].hole == many {
		for stop := at; ; stop = f.skip(int(f.nodes[stop].Next), end) {
			if b.bind(ps[0].name, span{at, stop}, f) && sequence(ps[1:], stop, end, f, b) {
				return true
			}
			b.reset(mark)
			if stop == end {
				return false
			}
		}
	}
	if at == end {
		return false
	}
	if ps[0].matches(at, f, b) && sequence(ps[1:], f.skip(int(f.nodes[at].Next), end), end, f, b) {
		return true
	}
	b.reset(mark)
	return false
}

func (b *binds) bind(name string, s span, f file) bool {
	if b == nil || name == "_" {
		return true
	}
	for i, prior := range b.names {
		if prior == name {
			return f.same(b.spans[i], s)
		}
	}
	b.add(name, s)
	return true
}

func (b *binds) mark() int {
	if b == nil {
		return 0
	}
	return len(b.names)
}

func (b *binds) reset(mark int) {
	if b != nil {
		b.names, b.spans = b.names[:mark], b.spans[:mark]
	}
}
