package code

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

type languageCase struct {
	pattern, hit, miss  string
	required, forbidden string
	sample              string
}

var languageCases = map[string]languageCase{
	"bash": {"echo $X", "echo hi", "printf hi", "[[ $$$A -eq 1 ]]", "[[ $X -eq 1 ]]",
		"#!/bin/bash\nset -eu\nfor f in *.go; do\n  if [[ -f \"$f\" ]]; then\n    echo \"$f\" | wc -l\n  fi\ndone\nx=$((1 + 2))\nf() { local a=${1:-x}; return 0; }\n"},
	"c": {"free($X);", "free(p);", "malloc(p);", "void f() { $$$A + 1; }", "void f() { $X + 1; }",
		"#include <stdio.h>\nstruct s { int a; char *b; };\nstatic int f(int x) {\n  for (int i = 0; i < x; i++) { x += i; }\n  return x > 0 ? x : -x;\n}\nint main(void) { printf(\"%d\\n\", f(2)); return 0; }\n"},
	"css": {"a { color: $X; }", "a { color: red; }", "a { width: 1px; }", "a { width: calc($$$A + 1px); }", "a { width: calc($X + 1px); }",
		"@import url(\"a.css\");\n:root { --gap: 4px; }\n.card > h1, .card:hover { color: #fff; margin: 0 auto !important; }\n@media (max-width: 600px) { .card { width: calc(100% - var(--gap)); } }\n"},
	"go": {"panic($X)", "panic(1)", "print(1)", "$$$A + 1", "$X + 1",
		"package p\n\nimport \"fmt\"\n\ntype T struct{ A int }\n\nfunc (t *T) F(xs []int) (int, error) {\n\tfor _, x := range xs {\n\t\tt.A += x\n\t}\n\tswitch {\n\tcase t.A > 1:\n\t\treturn 0, fmt.Errorf(\"big %d\", t.A)\n\t}\n\treturn t.A, nil\n}\n"},
	"html": {"<b>$X</b>", "<b>hi</b>", "<i>hi</i>", "<p a=$$$V></p>", "<p a=$V></p>",
		"<!DOCTYPE html>\n<html lang=\"en\">\n<head><meta charset=\"utf-8\"><title>T</title></head>\n<body>\n<!-- c -->\n<ul class=\"x\"><li><a href=\"/a\">A</a></li></ul>\n<br>\n</body>\n</html>\n"},
	"json": {"{\"debug\": true}", "{\"debug\": true}", "{\"debug\": false}", "{\"a\": [1]}", "[1]",
		"{\n  \"name\": \"x\",\n  \"list\": [1, 2.5, -3e2, true, null],\n  \"nested\": {\"a\": {\"b\": \"c\\n\"}}\n}\n"},
	"python": {"eval($X)", "eval(1)", "run(1)", "$$$A + 1", "$X + 1",
		"import os\nfrom typing import List\n\n\nclass C:\n    def f(self, xs: List[int]) -> int:\n        total = 0\n        for x in xs:\n            if x > 0:\n                total += x\n        return total\n\n\nprint(f\"{os.sep}\", [x * 2 for x in range(3)])\n"},
	"rust": {"unwrap($X);", "unwrap(1);", "expect(1);", "$$$A + 1;", "$X + 1;",
		"use std::collections::HashMap;\n\n#[derive(Debug)]\nstruct S<'a> { name: &'a str }\n\nimpl<'a> S<'a> {\n    fn f(&self, xs: &[i32]) -> Option<i32> {\n        let m: HashMap<i32, i32> = xs.iter().map(|x| (*x, x * 2)).collect();\n        match m.get(&1) { Some(v) => Some(*v), None => None }\n    }\n}\n"},
	"tsx": {"eval($X)", "eval(1)", "run(1)", "$$$A + 1", "$X + 1",
		"import React from 'react';\ntype Props = { name: string };\nexport function Hi({ name }: Props): JSX.Element {\n  const [n, setN] = React.useState<number>(0);\n  return <div onClick={() => setN(n + 1)}>Hi {name}</div>;\n}\n"},
	"typescript": {"eval($X)", "eval(1)", "run(1)", "$$$A + 1", "$X + 1",
		"import { a } from './a';\ninterface I<T> { x: T; f?(y: number): void }\nexport abstract class C<T> implements I<T> {\n  constructor(public x: T) {}\n  f(y: number = 1): void { const z = <const>[y]; }\n}\nenum E { A = 1, B }\n"},
	"yaml": {"debug: $X", "debug: true", "trace: true", "a: *$$$A", "a: *$A",
		"name: x\nlist:\n  - 1\n  - two: 2\n    three: [3, 4]\nanchors:\n  base: &b {a: 1}\n  use: *b\ntext: |\n  line one\n  line two\n"},
}

func (m *model) accepts(f file, at int) error {
	n := f.nodes[at]
	name := f.lang.Name(n.Symbol)
	k, ok := m.index[symbol{name, n.Named}]
	if !ok {
		return fmt.Errorf("the model has no kind %q (named %v)", name, n.Named)
	}
	kd := m.kinds[k]
	if kd.leaf {
		if !kd.free && !slices.Contains(kd.texts, strings.TrimSpace(string(f.bytes(at)))) {
			return fmt.Errorf("leaf %s cannot read %q", name, string(f.bytes(at)))
		}
		return nil
	}
	a := kd.children
	states := a.closure([]int{a.start})
	for kid := range n.Kids(f.nodes, at) {
		kn := f.nodes[kid]
		if kn.Extra {
			continue
		}
		kidName := f.lang.Name(kn.Symbol)
		kk, ok := m.index[symbol{kidName, kn.Named}]
		if !ok {
			return fmt.Errorf("the model has no kind %q (named %v) inside %s", kidName, kn.Named, name)
		}
		var next []int
		for _, s := range states {
			for _, e := range a.edges[s] {
				if e.on == kk {
					next = append(next, e.to)
				}
			}
		}
		if len(next) == 0 {
			return fmt.Errorf("%s cannot hold %s at %q", name, kidName, string(f.bytes(kid)))
		}
		states = a.closure(next)
		if err := m.accepts(f, kid); err != nil {
			return err
		}
	}
	if !slices.Contains(states, a.accept) {
		return fmt.Errorf("%s cannot end after %q", name, string(f.bytes(at)))
	}
	return nil
}

func TestEveryLanguageHasCases(t *testing.T) {
	for name := range languages {
		if _, ok := languageCases[name]; !ok {
			t.Errorf("%s has no test cases", name)
		}
	}
}

func TestEveryLanguage(t *testing.T) {
	for _, name := range slices.Sorted(maps.Keys(languages)) {
		c := languageCases[name]
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if languages[name].load == nil {
				t.Skip("built without cgo")
			}
			g := languages[name]
			p, err := Compile(name, c.pattern)
			if err != nil {
				t.Fatalf("Compile(%q): %v", c.pattern, err)
			}
			if hit, parsed := p.MatchSnippet(c.hit); !hit || !parsed {
				t.Errorf("%q misses %q", c.pattern, c.hit)
			}
			if hit, parsed := p.MatchSnippet(c.miss); hit || !parsed {
				t.Errorf("%q hits %q", c.pattern, c.miss)
			}
			if !Accepts(name, "a."+g.suffixes[0]) {
				t.Errorf("%s does not accept its own suffix", name)
			}
			f, ok := g.parse([]byte(c.sample))
			if !ok {
				t.Fatal("the sample does not parse")
			}
			if err := g.model().accepts(f, 0); err != nil {
				t.Errorf("the model refuses the sample: %v", err)
			}
			required, err := Compile(name, c.required)
			if err != nil {
				t.Fatalf("Compile(%q): %v", c.required, err)
			}
			forbidden, err := Compile(name, c.forbidden)
			if err != nil {
				t.Fatalf("Compile(%q): %v", c.forbidden, err)
			}
			if _, result := decide([]*Pattern{required, forbidden}, 2, 1); result != noTree {
				t.Errorf("the automata find a file with %q and without %q", c.required, c.forbidden)
			}
			if v, _ := Clash(required, forbidden); v != Clashes {
				t.Errorf("Clash(%q, %q) = %v", c.required, c.forbidden, v)
			}
			witness, result := decide([]*Pattern{required}, 0, 1)
			if result != foundTree {
				t.Fatalf("the automata build no file holding %q: %v", c.required, result)
			}
			if wf, ok := g.parse([]byte(witness)); ok {
				if err := g.model().accepts(wf, 0); err != nil {
					t.Errorf("the model refuses its own example %q: %v", witness, err)
				}
			}
		})
	}
}
