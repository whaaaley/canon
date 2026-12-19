package code

import (
	"strings"
	"testing"
)

func TestR4R8ClashOnlyTheAutomataProve(t *testing.T) {
	p, f := mustCompile(t, "$$$A + 1"), mustCompile(t, "$X + 1")
	if covered(f.root, p.root) {
		t.Fatal("covering already proves it")
	}
	if v, example := Clash(p, f); v != Clashes || example != "$$$A + 1" {
		t.Fatalf("got %v %q", v, example)
	}
}

func TestR8RequiredPairWithNoTreeClashes(t *testing.T) {
	f, g := &node{nodeType: "identifier", named: true, text: "f"}, &node{nodeType: "identifier", named: true, text: "g"}
	impossible := &Pattern{language: "go", root: &node{nodeType: "call_expression", named: true, kids: []*node{f, g}}}
	if v, _ := Coexist(impossible, mustCompile(t, "x")); v != Clashes {
		t.Fatalf("got %v", v)
	}
}

func TestR9TooManyNodes(t *testing.T) {
	long := "f(1" + strings.Repeat(", 1", nodeLimit) + ")"
	if v, reason := Coexist(mustCompile(t, long), mustCompile(t, "$$$A + 1")); v != Undecided || reason != Limit {
		t.Fatalf("got %v %q", v, reason)
	}
}

func TestR5SearchFindsARequiredPair(t *testing.T) {
	if v, _ := Coexist(mustCompile(t, "$$$A + 1"), mustCompile(t, "x")); v != Escapes {
		t.Fatalf("got %v", v)
	}
}

func TestR5R7NoClashHasAParsedExample(t *testing.T) {
	p, f := mustCompile(t, "$$$A + 1"), mustCompile(t, "f($B)")
	witness, result := decide([]*Pattern{p, f}, 2, 1)
	if result != foundTree {
		t.Fatalf("result %v", result)
	}
	hitP, parsed := p.Match([]byte(witness))
	hitF, _ := f.Match([]byte(witness))
	if !parsed || !hitP || hitF {
		t.Fatalf("witness %q", witness)
	}
	if v, _ := Clash(p, f); v != Escapes {
		t.Fatalf("Clash = %v", v)
	}
}

func TestR6CoveringComesFirst(t *testing.T) {
	v, example := Clash(mustCompile(t, "log.Fatal($$$A)"), mustCompile(t, "$PKG.Fatal($$$A)"))
	if v != Clashes || example != "log.Fatal()" {
		t.Fatalf("got %v %q", v, example)
	}
}

func TestR4RequiredPairs(t *testing.T) {
	if v, _ := Coexist(mustCompile(t, "log.Fatal($$$A)"), mustCompile(t, "panic($$$A)")); v != Escapes {
		t.Fatalf("got %v", v)
	}
	if v, reason := Coexist(mustCompile(t, "$$$A + 1"), mustCompile(t, "panic($$$A)")); v != Undecided || reason != NoParse {
		t.Fatalf("got %v %q", v, reason)
	}
}

func TestR9SearchLimit(t *testing.T) {
	saved := workLimit
	workLimit = 10
	defer func() { workLimit = saved }()
	if v, reason := Clash(mustCompile(t, "$$$A + 1"), mustCompile(t, "f($B)")); v != Undecided || reason != Limit {
		t.Fatalf("Clash got %v %q", v, reason)
	}
	if v, reason := Coexist(mustCompile(t, "$$$A + 1"), mustCompile(t, "panic($$$A)")); v != Undecided || reason != Limit {
		t.Fatalf("Coexist got %v %q", v, reason)
	}
}

func TestR5RootHole(t *testing.T) {
	if v, _ := Coexist(mustCompile(t, "$X"), mustCompile(t, "$$$A + 1")); v != Escapes {
		t.Fatalf("got %v", v)
	}
}

func TestR2StringPatternsStayReachable(t *testing.T) {
	for _, required := range []string{`$$$A + "a"`, "$$$A + `r`", `$$$A + 'c'`} {
		if v, d := Clash(mustCompile(t, required), mustCompile(t, "zzz")); v != Escapes {
			t.Errorf("%s: got %v %q", required, v, d)
		}
	}
}

func TestR9StateLimit(t *testing.T) {
	saved := stateLimit
	stateLimit = 1
	defer func() { stateLimit = saved }()
	if v, reason := Clash(mustCompile(t, "$$$A + 1"), mustCompile(t, "f($B)")); v != Undecided || reason != Limit {
		t.Fatalf("got %v %q", v, reason)
	}
}

func TestRootBitsAllocates(t *testing.T) {
	s, _ := newSearch(languages["go"].model(), []*node{mustCompile(t, "f($A)").root}, 0)
	if n := testing.AllocsPerRun(10, func() { s.rootBits(0, 1) }); n != 0 {
		t.Fatalf("rootBits allocates %v times", n)
	}
}

func TestR10EveryUndecidedHasAReason(t *testing.T) {
	_, reason := Clash(mustCompile(t, "log.Fatal($A)"), mustCompile(t, "$X == $X"))
	if !strings.Contains(reason, "placeholder") {
		t.Fatalf("reason %q", reason)
	}
}

func TestR3RepeatedRequiredPlaceholderIsNotSearched(t *testing.T) {
	if v, reason := Clash(mustCompile(t, "$X == $X"), mustCompile(t, "f($A)")); v != Undecided || reason != Repeated {
		t.Fatalf("Clash got %v %q", v, reason)
	}
	if v, _ := Clash(mustCompile(t, "$X == $X"), mustCompile(t, "$A == $B")); v != Clashes {
		t.Fatalf("covering should still prove %v", v)
	}
	if v, reason := Coexist(mustCompile(t, "f($A)"), mustCompile(t, "$X == $X")); v != Undecided || reason != Repeated {
		t.Fatalf("Coexist got %v %q", v, reason)
	}
}

func TestR7RepeatedPlaceholderExampleHoldsThePattern(t *testing.T) {
	if instance, ok := mustCompile(t, "$X == $X").instance(); !ok || instance != "canonHoleX == canonHoleX" {
		t.Fatalf("got %q %v", instance, ok)
	}
}

func TestR3SearchRefusesRepeatedPlaceholders(t *testing.T) {
	if _, result := decide([]*Pattern{mustCompile(t, "$X == $X"), mustCompile(t, "f($A)")}, 2, 1); result != refused {
		t.Fatalf("got %v", result)
	}
}
