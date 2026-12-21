package prefilter

import "testing"

func TestMatchAllocatesNothing(t *testing.T) {
	text := []byte("package main\n\nfunc main() {\n\tprintln(\"hello\")\n}\n")
	for _, pattern := range []string{"absent", "println", "(?m)^func main", "(?m)^type \\w+ struct", "(?i)nothere", "(?m)(Kind|kind) ?== ?\""} {
		r := mustCompile(pattern)
		r.Match(text)
		if n := testing.AllocsPerRun(100, func() { r.Match(text) }); n != 0 {
			t.Fatalf("%q: Match allocates %v times", pattern, n)
		}
	}
}

func BenchmarkMatch(b *testing.B) {
	text := []byte("package main\n\nfunc main() {\n\tprintln(\"hello\")\n}\n")
	r := mustCompile(`(?m)^type \w+ struct`)
	b.ReportAllocs()
	for b.Loop() {
		r.Match(text)
	}
}
