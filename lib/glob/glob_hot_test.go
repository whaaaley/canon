package glob

import "testing"

func TestMatchesAllocatesNothing(t *testing.T) {
	for _, source := range []string{"README.md", "src/**", "**/*.go", "src/*.go", "lib/*/*_test.go"} {
		p, err := Parse(source)
		if err != nil {
			t.Fatal(err)
		}
		if n := testing.AllocsPerRun(100, func() { p.Matches("lib/pool/pool_test.go") }); n != 0 {
			t.Fatalf("%s: Matches allocates %v times", source, n)
		}
	}
}

func BenchmarkMatches(b *testing.B) {
	p, err := Parse("lib/*/*_test.go")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		p.Matches("lib/pool/pool_test.go")
	}
}
