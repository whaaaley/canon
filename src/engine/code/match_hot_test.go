package code

import "testing"

func TestFindEachAllocatesNothing(t *testing.T) {
	source := []byte("package p\nfunc f() { g(a, b, a, b); h(x == x); panic(1) }\n")
	ps := []*Pattern{
		mustCompile(t, "g($$$A, $$$A)"),
		mustCompile(t, "$X == $X"),
		mustCompile(t, "panic($$$A)"),
		mustCompile(t, "log.Fatal($X)"),
	}
	parser := NewParser("go")
	defer parser.Close()
	found := make([]bool, len(ps))
	if !parser.FindEach(source, ps, found) || !found[0] || !found[1] || !found[2] || found[3] {
		t.Fatalf("found %v", found)
	}
	if n := testing.AllocsPerRun(20, func() { clear(found); parser.FindEach(source, ps, found) }); n != 0 {
		t.Fatalf("FindEach allocates %v times", n)
	}
}

func TestRepeatedRunsCompareNodeByNode(t *testing.T) {
	p := mustCompile(t, "g($$$A, $$$A)")
	for source, want := range map[string]bool{
		"package p\nvar _ = g(a, b, a, b)\n":   true,
		"package p\nvar _ = g(a, b, a, c)\n":   false,
		"package p\nvar _ = g(a, b, a)\n":      false,
		"package p\nvar _ = g(a /* c */, a)\n": true,
	} {
		if hit, parsed := p.Match([]byte(source)); hit != want || !parsed {
			t.Fatalf("%q: hit %v parsed %v, want %v", source, hit, parsed, want)
		}
	}
}

func BenchmarkFindEach(b *testing.B) {
	source := []byte("package p\nfunc f() { g(a, b, a, b); h(x == x); panic(1) }\n")
	var ps []*Pattern
	for _, code := range []string{"g($$$A, $$$A)", "$X == $X", "panic($$$A)", "log.Fatal($X)"} {
		p, err := Compile("go", code)
		if err != nil {
			b.Fatal(err)
		}
		ps = append(ps, p)
	}
	parser := NewParser("go")
	defer parser.Close()
	found := make([]bool, len(ps))
	b.ReportAllocs()
	for b.Loop() {
		clear(found)
		parser.FindEach(source, ps, found)
	}
}
