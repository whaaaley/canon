package glob

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPatternMatchesFastPaths(t *testing.T) {
	cases := []struct {
		pattern string
		path    string
		want    bool
	}{
		{"README.md", "README.md", true},
		{"README.md", "src/README.md", false},
		{"src/**", "src", true},
		{"src/**", "src/a/b.go", true},
		{"src/**", "src2/a.go", false},
		{"**", "a/b/c.go", true},
		{"**/*.go", "main.go", true},
		{"**/*.go", ".go", true},
		{"**/*.go", "a/b/c.go", true},
		{"**/*.go", "a/b\nc.go", true},
		{"**/*.go", "a/b.gox", false},
		{"src/**/*.go", "src/a.go", true},
		{"src/**/*.go", "src/x/y.go", true},
		{"src/**/*.go", "src2/a.go", false},
		{"src/*.go", "src/a.go", true},
		{"src/*.go", "src/sub/a.go", false},
		{"*.go", "main.go", true},
		{"*.go", "src/main.go", false},
		{"fixtures/*/rules.toml", "fixtures/case1/rules.toml", true},
		{"fixtures/*/rules.toml", "fixtures/a/b/rules.toml", false},
		{"**/x.go", "x.go", true},
		{"**/x.go", "a/x.go", true},
		{"**/x.go", "ax.go", false},
		{"a?.go", "ab.go", true},
		{"a?.go", "a/.go", false},
	}
	for _, tc := range cases {
		t.Run(tc.pattern+" on "+tc.path, func(t *testing.T) {
			tmpl, err := Parse(tc.pattern)
			if err != nil {
				t.Fatalf("Parse(%q): %v", tc.pattern, err)
			}
			if got := tmpl.Matches(tc.path); got != tc.want {
				t.Fatalf("Matches(%q) = %v, want %v", tc.path, got, tc.want)
			}
			if _, got := tmpl.Match(tc.path); got != tc.want {
				t.Fatalf("Match(%q) = %v, want %v", tc.path, got, tc.want)
			}
			if got := Compile(tc.pattern).MatchString(tc.path); got != tc.want {
				t.Fatalf("Compile(%q).MatchString(%q) = %v, want %v", tc.pattern, tc.path, got, tc.want)
			}
		})
	}
}

func TestCompile(t *testing.T) {
	cases := []struct {
		name, glob, path string
		want             bool
	}{
		{"matches a folder itself with a trailing /**", "src/**", "src", true},
		{"matches a file under a folder with a trailing /**", "src/**", "src/a/b.go", true},
		{"matches one character with ?", "a?.go", "ab.go", true},
		{"refuses a slash for ?", "a?.go", "a/.go", false},
		{"refuses two characters for ?", "a?.go", "abc.go", false},
		{"matches zero segments with a leading **/", "**/x.go", "x.go", true},
		{"matches several segments with a leading **/", "**/x.go", "a/b/x.go", true},
		{"refuses a slash for *", "src/*.go", "src/a/b.go", false},
		{"matches literal brackets as themselves", "a[b].go", "a[b].go", true},
		{"refuses brackets as a character class", "a[b].go", "ab.go", false},
		{"keeps spaces in a path", "my tools/**", "my tools/a.txt", true},
		{"matches a name holding a newline with **", "src/**", "src/a\nb.go", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Compile(tc.glob).MatchString(tc.path); got != tc.want {
				t.Fatalf("Compile(%q).MatchString(%q) = %v, want %v", tc.glob, tc.path, got, tc.want)
			}
		})
	}
}

func TestGlobVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.FromSlash("testdata/vectors.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) < 2 {
		t.Fatalf("vectors.tsv has %d lines", len(lines))
	}
	for _, line := range lines[1:] {
		fields := strings.Split(line, "\t")
		if len(fields) != 3 {
			t.Fatalf("bad vector line %q", line)
		}
		pattern, candidate, want := fields[0], fields[1], fields[2] == "true"
		t.Run(pattern+" on "+candidate, func(t *testing.T) {
			tmpl, err := Parse(pattern)
			if err != nil {
				t.Fatalf("Parse(%q): %v", pattern, err)
			}
			if _, got := tmpl.Match(candidate); got != want {
				t.Fatalf("Match(%q) = %v, want %v", candidate, got, want)
			}
		})
	}
}

func TestPatternMatch(t *testing.T) {
	t.Run("binds each capture to its segment", func(t *testing.T) {
		tmpl, err := Parse("src/{area}/{name}.tsx")
		if err != nil {
			t.Fatal(err)
		}

		got, ok := tmpl.Match("src/ui/card.tsx")

		if want := map[string]string{"area": "ui", "name": "card"}; !ok || !maps.Equal(got, want) {
			t.Fatalf("Match = %v, %v, want %v", got, ok, want)
		}
	})

	t.Run("refuses a repeated capture bound to two segments", func(t *testing.T) {
		tmpl, err := Parse("{a}/{a}.go")
		if err != nil {
			t.Fatal(err)
		}

		if _, ok := tmpl.Match("x/y.go"); ok {
			t.Fatal("Match = true, want false")
		}
	})

	t.Run("matches a repeated capture bound to one segment", func(t *testing.T) {
		tmpl, err := Parse("{a}/{a}.go")
		if err != nil {
			t.Fatal(err)
		}

		if got, ok := tmpl.Match("x/x.go"); !ok || got["a"] != "x" {
			t.Fatalf("Match = %v, %v, want a=x", got, ok)
		}
	})

	t.Run("binds a capture whose segment meets its limit", func(t *testing.T) {
		tmpl, err := Parse("src/providers/{p:matches(ai$)}")
		if err != nil {
			t.Fatal(err)
		}

		if got, ok := tmpl.Match("src/providers/openai"); !ok || got["p"] != "openai" {
			t.Fatalf("Match = %v, %v, want p=openai", got, ok)
		}
	})

	t.Run("refuses a segment outside its capture's limit", func(t *testing.T) {
		tmpl, err := Parse("src/providers/{p:matches(ai$)}")
		if err != nil {
			t.Fatal(err)
		}

		if _, ok := tmpl.Match("src/providers/stripe"); ok {
			t.Fatal("Match = true, want false")
		}
	})
}

func TestMatchesSegments(t *testing.T) {
	cases := []struct {
		pattern, path string
		want          bool
	}{
		{"lib/*/*_test.go", "lib/pool/pool_test.go", true},
		{"lib/*/*_test.go", "lib/pool/pool.go", false},
		{"lib/*/*_test.go", "lib/a/b/c_test.go", false},
		{"lib/*/*_test.go", "lib/_test.go", false},
		{"*/*", "a/b", true},
		{"*/*", "a/b/c", false},
		{"a*/b*c/d", "ax/bzc/d", true},
		{"a*/b*c/d", "ax/bz/d", false},
		{"a*/b*c/d", "ax/b\nc/d", true},
	}
	for _, tc := range cases {
		p, err := Parse(tc.pattern)
		if err != nil {
			t.Fatal(err)
		}
		if p.kind != matchSegments {
			t.Fatalf("%s: kind %d, want segments", tc.pattern, p.kind)
		}
		if got, re := p.Matches(tc.path), Compile(tc.pattern).MatchString(tc.path); got != tc.want || re != tc.want {
			t.Fatalf("%s on %q: fast %v, regexp %v, want %v", tc.pattern, tc.path, got, re, tc.want)
		}
		if sample, ok := p.Sample(); !ok || !p.Matches(sample) {
			t.Fatalf("%s: sample %q does not match", tc.pattern, sample)
		}
	}
}

func TestParseCaptures(t *testing.T) {
	cases := []struct {
		source, path string
		want         map[string]string
		matches      bool
	}{
		{"src/{name}.go", "src/main.go", map[string]string{"name": "main"}, true},
		{"{a}/{a}.go", "x/x.go", map[string]string{"a": "x"}, true},
		{"{a}/{a}.go", "x/y.go", nil, false},
		{"src/{p:matches(^a)}.go", "src/ab.go", map[string]string{"p": "ab"}, true},
		{"src/{p:matches(^a)}.go", "src/ba.go", nil, false},
		{"src/{p:matches((a|b)c)}", "src/bc", map[string]string{"p": "bc"}, true},
		{`src/{p:matches(a\)?)}`, "src/a", map[string]string{"p": "a"}, true},
		{"src/{1}.go", "src/{1}.go", nil, true},
		{"src/{", "src/{", nil, true},
		{"src/{ab", "src/{ab", nil, true},
		{"src/{a:b}", "src/{a:b}", nil, true},
		{"src/{a.go", "src/{a.go", nil, true},
	}
	for _, tc := range cases {
		p, err := Parse(tc.source)
		if err != nil {
			t.Fatalf("%s: %v", tc.source, err)
		}
		got, ok := p.Match(tc.path)
		if ok != tc.matches || !maps.Equal(got, tc.want) {
			t.Fatalf("%s on %q: Match = %v %v, want %v %v", tc.source, tc.path, got, ok, tc.want, tc.matches)
		}
		if p.Matches(tc.path) != tc.matches {
			t.Fatalf("%s on %q: Matches disagrees with Match", tc.source, tc.path)
		}
	}
}

func TestParseRefuses(t *testing.T) {
	for _, source := range []string{"src/{p:matches(a}", "src/{p:matches(a)", "src/{p:matches([)}"} {
		if _, err := Parse(source); err == nil || !strings.HasPrefix(err.Error(), source+": ") {
			t.Fatalf("Parse(%q) error = %v, want one naming the whole pattern", source, err)
		}
	}
}

func TestDescribe(t *testing.T) {
	cases := []struct {
		source           string
		captures         []string
		exact, literal   bool
		language, sample string
		sampled          bool
	}{
		{"README.md", nil, true, true, `README\.md`, "README.md", true},
		{"src/**", nil, true, false, `src(?:/.*)?`, "src", true},
		{"src/*.go", nil, true, false, `src/[^/]*\.go`, "src/.go", true},
		{"lib/*/*_test.go", nil, true, false, `lib/[^/]*/[^/]*_test\.go`, "lib/" + "/_test.go", true},
		{"a*b*c", nil, true, false, `a[^/]*b[^/]*c`, "", false},
		{"{a}/{b}/{a}", []string{"a", "b"}, false, false, `[a-zA-Z0-9_-]+/[a-zA-Z0-9_-]+/[a-zA-Z0-9_-]+`, "", false},
		{"{p:matches(x)}", []string{"p"}, false, false, `[a-zA-Z0-9_-]+`, "", false},
	}
	for _, tc := range cases {
		p, err := Parse(tc.source)
		if err != nil {
			t.Fatal(err)
		}
		sample, sampled := p.Sample()
		if !slices.Equal(p.Captures(), tc.captures) || p.Exact() != tc.exact || p.Literal() != tc.literal || p.Language() != tc.language || sample != tc.sample || sampled != tc.sampled {
			t.Fatalf("%s: captures %v exact %v literal %v language %q sample %q %v", tc.source, p.Captures(), p.Exact(), p.Literal(), p.Language(), sample, sampled)
		}
	}
}

func TestMatchAllocatesOnlyItsCaptures(t *testing.T) {
	p, err := Parse("lib/{part}/{name}.go")
	if err != nil {
		t.Fatal(err)
	}
	p.Match("lib/pool/pool.go")
	if n := testing.AllocsPerRun(100, func() { p.Match("lib/pool/pool.go") }); n != 4 {
		t.Fatalf("Match allocates %v times, want 4: the captures map and the regexp's submatches", n)
	}
}

func TestRepeatedCaptureHoldsEveryConstraint(t *testing.T) {
	for _, c := range []struct {
		pattern, path string
		want          bool
	}{
		{"{x:matches(^a$)}/{x:matches(^b$)}", "a/a", false},
		{"{x:matches(^a$)}/{x:matches(^b$)}", "b/b", false},
		{"{x:matches(^a)}/{x:matches(b$)}", "ab/ab", true},
		{"{x:matches(^a)}/{x}", "ab/ab", true},
		{"{x}/{x:matches(^a)}", "b/b", false},
	} {
		p, err := Parse(c.pattern)
		if err != nil {
			t.Fatal(err)
		}
		if _, got := p.Match(c.path); got != c.want {
			t.Errorf("%s on %s = %v, want %v", c.pattern, c.path, got, c.want)
		}
	}
}
