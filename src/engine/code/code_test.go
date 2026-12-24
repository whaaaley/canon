package code

import (
	"fmt"
	"strings"
	"testing"
)

func mustCompile(t *testing.T, code string) *Pattern {
	t.Helper()
	p, err := Compile("go", code)
	if err != nil {
		t.Fatalf("Compile(%q): %v", code, err)
	}
	return p
}

func TestCompileRefuses(t *testing.T) {
	for _, tc := range []struct{ language, code string }{
		{"cobol", "panic($A)"},
		{"go", "µX"},
		{"go", "func ("},
		{"go", "a := 1\nb := 2"},
		{"go", "$$$A"},
		{"go", "f(\"$"},
		{"go", "f(/* $X"},
		{"go", "/* x */"},
		{"css", "._X { color: $X; }"},
	} {
		if _, err := Compile(tc.language, tc.code); err == nil {
			t.Errorf("Compile(%q, %q) succeeded", tc.language, tc.code)
		}
	}
}

func TestKnownAndAccepts(t *testing.T) {
	if !Known("go") || !Known("rust") || Known("cobol") {
		t.Fatal("Known")
	}
	if !Accepts("go", "lib/a.go") || Accepts("go", "README.md") || !Accepts("rust", "src/a.rs") || Accepts("rust", "a.rs/b") || Accepts("cobol", "a.cob") {
		t.Fatal("Accepts")
	}
}

func TestMatch(t *testing.T) {
	for _, tc := range []struct {
		code   string
		source string
		want   bool
	}{
		{"panic($$$ARGS)", "package p\nfunc f() { panic(1) }\n", true},
		{"panic($$$ARGS)", "package p\nfunc f() { panic() }\n", true},
		{"panic($$$ARGS)", "package p\nfunc f() { panic(fmt.Sprintf(\"%d\", n), 2) }\n", true},
		{"panic($$$ARGS)", "package p\nfunc f() { recover() }\n", false},
		{"panic($$$ARGS)", "package p\nvar panicked = true\n", false},
		{"panic($$$ARGS)", "package p\n/* panic(1) */\n", false},
		{"$PKG.Fatal($$$)", "package p\nfunc f() { log.Fatal(err) }\n", true},
		{"$PKG.Fatal($$$)", "package p\nfunc f() { log.Print(err) }\n", false},
		{"$X == $X", "package p\nfunc f() bool { return a == a }\n", true},
		{"$X == $X", "package p\nfunc f() bool { return a == b }\n", false},
		{"f($A, $_)", "package p\nfunc g() { f(1, 2) }\n", true},
		{"f($A, $_)", "package p\nfunc g() { f(1) }\n", false},
		{"g($$$A, x, $$$A)", "package p\nfunc h() { g(1, x, 1) }\n", true},
		{"g($$$A, x, $$$A)", "package p\nfunc h() { g(1, x, 2) }\n", false},
		{"g($$$, 1, 2)", "package p\nfunc h() { g(1) }\n", false},
		{"type $T struct{}", "package p\ntype A struct{}\n", true},
		{"$X", "package p\n", true},
		{"fmt.Print(\"$x\")", "package p\nfunc f() { fmt.Print(\"$x\") }\n", true},
		{"fmt.Print(\"$x\")", "package p\nfunc f() { fmt.Print(y) }\n", false},
		{"f(/* \" */ $X)", "package p\nfunc g() { f(1) }\n", true},
		{"f($X / 2) " + "// \"", "package p\nfunc g() { f(1 / 2) }\n", true},
		{"f($X / $Y)", "package p\nfunc g() { f(1 / 2) }\n", true},
		{"f($X) " + "// \"\n", "package p\nfunc g() { f(1) }\n", true},
		{"f('$', `$a`, \"\\\"$b\")", "package p\nfunc g() { f('$', `$a`, \"\\\"$b\") }\n", true},
		{"func $F() { $$$B }", "package p\nfunc g() { x(); y() }\n", true},
	} {
		got, parsed := mustCompile(t, tc.code).Match([]byte(tc.source))
		if !parsed || got != tc.want {
			t.Errorf("%q on %q = %v, %v; want %v", tc.code, tc.source, got, parsed, tc.want)
		}
	}
}

func TestMatchUnparsable(t *testing.T) {
	_, parsed := mustCompile(t, "panic($$$A)").Match([]byte("package p\nfunc f() { panic( }\n"))
	if parsed {
		t.Fatal("parsed a broken file")
	}
}

func TestMatchDeeplyNested(t *testing.T) {
	const depth = 200_000
	source := "package p\nvar x = " + strings.Repeat("(", depth) + "1" + strings.Repeat(")", depth) + "\nfunc f() { panic(1) }\n"
	if hit, parsed := mustCompile(t, "panic($$$A)").Match([]byte(source)); !hit || !parsed {
		t.Fatalf("hit %v, parsed %v", hit, parsed)
	}
}

func TestMatchInsideItsOwnKind(t *testing.T) {
	const depth = 20_000
	deep := strings.Repeat("g(", depth) + "%s" + strings.Repeat(")", depth)
	for call, want := range map[string]bool{"f(1)": true, "f(2)": false} {
		source := "package p\nvar x = " + fmt.Sprintf(deep, call) + "\n"
		if hit, parsed := mustCompile(t, "f(1)").Match([]byte(source)); hit != want || !parsed {
			t.Fatalf("%s: hit %v, parsed %v, want %v", call, hit, parsed, want)
		}
	}
}

func TestAccessors(t *testing.T) {
	p := mustCompile(t, "$X == $X")
	if p.Language() != "go" || !p.Repeated() {
		t.Fatal("accessors")
	}
	if mustCompile(t, "f($_, $_)").Repeated() {
		t.Fatal("$_ counted as repeated")
	}
}

func TestClash(t *testing.T) {
	for _, tc := range []struct {
		required, forbidden string
		want                Verdict
	}{
		{"log.Fatal($$$A)", "$PKG.Fatal($$$A)", Clashes},
		{"log.Fatal(err)", "$PKG.Fatal($$$A)", Clashes},
		{"f(panic(1))", "panic($$$A)", Clashes},
		{"log.Fatal($$$A)", "$X", Clashes},
		{"log.Fatal($$$A)", "panic($$$A)", Escapes},
		{"$PKG.Fatal($$$A)", "log.Fatal($$$A)", Escapes},
		{"log.Fatal($A)", "log.Fatal($A, $B)", Escapes},
		{"log.Fatal($A)", "$X == $X", Undecided},
		{"f($$$A)", "f($B)", Escapes},
		{"$$$A + 1", "f($B)", Escapes},
		{"f($$$X)", "f($A, $B)", Escapes},
		{"f(1, 2)", "f($$$A, 9)", Escapes},
		{"f($A)", "f(canonHoleX)", Escapes},
	} {
		got, _ := Clash(mustCompile(t, tc.required), mustCompile(t, tc.forbidden))
		if got != tc.want {
			t.Errorf("Clash(%q, %q) = %v, want %v", tc.required, tc.forbidden, got, tc.want)
		}
	}
}

func TestCoexist(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want Verdict
	}{
		{"log.Fatal($$$A)", "panic($$$A)", Escapes},
		{"type $T struct{}", "panic($$$A)", Escapes},
		{"$$$A + 1", "panic($$$A)", Undecided},
	} {
		if got, _ := Coexist(mustCompile(t, tc.a), mustCompile(t, tc.b)); got != tc.want {
			t.Errorf("Coexist(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestMatchSnippet(t *testing.T) {
	p := mustCompile(t, "panic($$$A)")
	if hit, parsed := p.MatchSnippet("var panicked = true"); hit || !parsed {
		t.Fatal("var snippet")
	}
	if hit, parsed := p.MatchSnippet("func f() { panic(1) }"); !hit || !parsed {
		t.Fatal("func snippet")
	}
	if _, parsed := p.MatchSnippet("func ("); parsed {
		t.Fatal("broken snippet parsed")
	}
}

func TestMatchSkipsTextLackingTheLiteralWithoutAllocating(t *testing.T) {
	p := mustCompile(t, "panic($$$A)")
	source := []byte("package p\nfunc f() { recover() }\n")
	if allocs := testing.AllocsPerRun(100, func() { p.Match(source) }); allocs != 0 {
		t.Fatalf("Match allocated %v times on text lacking its literal", allocs)
	}
}

func TestParseOnceFindMany(t *testing.T) {
	source := []byte("package p\nfunc f() { panic(1); log.Fatal(2) }\n")
	parser := NewParser("go")
	defer parser.Close()
	ps := []*Pattern{mustCompile(t, "panic($$$A)"), mustCompile(t, "$P.Fatal($$$A)"), mustCompile(t, "fmt.Print($$$A)")}
	found := make([]bool, len(ps))
	if !parser.FindEach(source, ps, found) || !found[0] || !found[1] || found[2] {
		t.Fatalf("found %v", found)
	}
	found = make([]bool, 1)
	if parser.FindEach([]byte("package p\nfunc ("), []*Pattern{mustCompile(t, "$X")}, found) || found[0] {
		t.Fatal("a broken tree matched")
	}
}

func TestUnderscoreNamesStayLiteral(t *testing.T) {
	p, err := Compile("css", "._card { color: $X; }")
	if err != nil {
		t.Fatal(err)
	}
	if hit, _ := p.MatchSnippet("._card { color: red; }"); !hit {
		t.Fatal("misses its own selector")
	}
	if hit, _ := p.MatchSnippet("._other { color: red; }"); hit {
		t.Fatal("_card matched as a placeholder")
	}
}
