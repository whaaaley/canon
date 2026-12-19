package code

import (
	"slices"
	"strings"
	"sync"
	"unsafe"

	"github.com/whaaaley/canon/src/engine/code/grammars"
	"github.com/whaaaley/treescan"
)

type grammar struct {
	name     string
	suffixes []string
	expando  string
	prefix   string
	load     func() unsafe.Pointer
	data     string
	reach    []reachKind

	once      sync.Once
	modelOnce sync.Once
	lang      *treescan.Language
	m         *model
	mu        sync.Mutex
	idle      []*Parser

	reachOnce sync.Once
	reachIdx  map[symbol]int
}

func (g *grammar) language() *treescan.Language {
	g.once.Do(func() { g.lang = treescan.Load(g.load()) })
	return g.lang
}

func (g *grammar) model() *model {
	g.modelOnce.Do(func() { g.m = buildModel(g.data) })
	return g.m
}

var languages = map[string]*grammar{
	"bash":       {suffixes: []string{"bash", "bats", "cgi", "command", "env", "fcgi", "ksh", "sh", "tmux", "tool", "zsh"}, expando: "$"},
	"c":          {suffixes: []string{"c", "h"}, expando: "𐀀"},
	"css":        {suffixes: []string{"css", "scss"}, expando: "_"},
	"go":         {suffixes: []string{"go"}, expando: "µ", prefix: "package canon\n"},
	"html":       {suffixes: []string{"html", "htm", "xhtml"}, expando: "$"},
	"json":       {suffixes: []string{"json"}, expando: "$"},
	"python":     {suffixes: []string{"py", "py3", "pyi", "bzl", "bazel"}, expando: "µ"},
	"rust":       {suffixes: []string{"rs"}, expando: "µ"},
	"tsx":        {suffixes: []string{"tsx"}, expando: "$"},
	"typescript": {suffixes: []string{"ts", "cts", "mts"}, expando: "$"},
	"yaml":       {suffixes: []string{"yaml", "yml"}, expando: "$"},
}

func init() {
	for name, g := range languages {
		g.name = name
		if u, ok := grammars.All[name]; ok {
			g.load, g.data, g.reach = u.Load, u.Data, u.Reach
		}
	}
}

func Known(language string) bool {
	_, ok := languages[language]
	return ok
}

func Accepts(language, file string) bool {
	g, ok := languages[language]
	if !ok {
		return false
	}
	dot := strings.LastIndexByte(file, '.')
	return dot >= 0 && !strings.ContainsRune(file[dot:], '/') && slices.Contains(g.suffixes, file[dot+1:])
}
