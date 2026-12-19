package shown

import "testing"

func TestPath(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"src/a b.go", "src/a b.go"},
		{"naïve.go", "naïve.go"},
		{"a\nb", `"a\nb"`},
		{"tab\there", `"tab\there"`},
		{"bad\xffbyte", `"bad\xffbyte"`},
	} {
		if got := Path(c.in); got != c.want {
			t.Errorf("Path(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestPaths(t *testing.T) {
	if got := Paths([]string{"a.go", "b\nc"}); got != `a.go, "b\nc"` {
		t.Errorf("Paths = %s", got)
	}
	if got := Paths(nil); got != "" {
		t.Errorf("Paths(nil) = %q", got)
	}
}

func TestPathAllocatesNothingWhenPrintable(t *testing.T) {
	if n := testing.AllocsPerRun(100, func() { _ = Path("src/engine/engine.go") }); n != 0 {
		t.Errorf("Path allocated %v times", n)
	}
}
