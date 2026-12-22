package code

import (
	"github.com/whaaaley/canon/src/engine/code/grammars"
	"github.com/whaaaley/treescan"
)

type Parser struct {
	language string
	parser   *treescan.Parser
	roots    []bool
	descend  []bool
	binds    binds
}

func NewParser(language string) *Parser {
	keepHeapsSmall()
	n := languages[language].language().Symbols()
	return &Parser{language: language, parser: treescan.NewParser(languages[language].language()), roots: make([]bool, n), descend: make([]bool, n)}
}

func (p *Parser) Close() { p.parser.Close() }

type file struct {
	lang   *treescan.Language
	nodes  []treescan.Node
	source []byte
}

type span struct{ from, to int }

type binds struct {
	names []string
	spans []span
}

func (b *binds) add(name string, s span) {
	b.names = append(b.names, name)
	b.spans = append(b.spans, s)
}

func tables(g *grammar, root *node) ([]bool, []bool) {
	lang, kinds, index := g.language(), g.reach, g.reachIndex()
	target, known := index[symbol{root.nodeType, root.named}]
	known = known && root.hole == none
	roots := make([]bool, lang.Symbols())
	descend := make([]bool, lang.Symbols())
	for sym := range lang.Symbols() {
		name, named := lang.Name(uint16(sym)), lang.Named(uint16(sym))
		roots[sym] = named && (root.hole == one || name == root.nodeType && root.named) || !named && name == root.nodeType && !root.named
		k, ok := index[symbol{name, named}]
		descend[sym] = !known || !ok || kinds[k].Leaf || kinds[k].Holds[target/64]&(1<<(target%64)) != 0
	}
	return roots, descend
}

type reachKind = grammars.Kind

func (g *grammar) reachIndex() map[symbol]int {
	g.reachOnce.Do(func() {
		g.reachIdx = make(map[symbol]int, len(g.reach))
		for i, k := range g.reach {
			g.reachIdx[symbol{k.Name, k.Named}] = i
		}
	})
	return g.reachIdx
}
