package path

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestContains(t *testing.T) {
	cases := []struct {
		name string
		a, b []string
		want bool
	}{
		{"a file glob lies inside a recursive folder glob", []string{"src/*.go"}, []string{"src/**"}, true},
		{"a recursive folder glob does not lie inside a file glob", []string{"src/**"}, []string{"src/*.go"}, false},
		{"a deep extension glob lies inside a recursive folder glob", []string{"src/**/*.go"}, []string{"src/**"}, true},
		{"a single literal file lies inside itself", []string{"src/a.go"}, []string{"src/a.go"}, true},
		{"two distinct literal files do not lie inside each other", []string{"a.go"}, []string{"b.go"}, false},
		{"a wildcard plus literal does not lie inside the literal alone", []string{"*.go", "a.go"}, []string{"a.go"}, false},
		{"multiple globs inside a folder lie inside the folder glob", []string{"src/*.go", "src/sub/b.go"}, []string{"src/**"}, true},
		{"one-char wildcard lies inside any-char wildcard", []string{"a?.go"}, []string{"a*.go"}, true},
		{"any-char wildcard does not lie inside one-char wildcard", []string{"a*.go"}, []string{"a?.go"}, false},
		{"disjoint extension globs do not lie inside each other", []string{"**/*.go"}, []string{"**/*.md"}, false},
		{"literal list lies inside union of literal and folder glob", []string{"README.md", "src/a.go"}, []string{"README.md", "src/**"}, true},
		{"literal list with outside file does not lie inside folder glob", []string{"README.md", "src/a.go"}, []string{"src/**"}, false},
		{"non-exact target with repeated capture is not contained", []string{"src/a/a.go"}, []string{"src/{x}/{x}.go"}, false},
		{"non-exact target with constrained capture is not contained", []string{"src/openai"}, []string{"src/{p:matches(ai$)}"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Contains(tc.a, tc.b); got != tc.want {
				t.Fatalf("Contains(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
			sa, errA := ParseScope(tc.a)
			sb, errB := ParseScope(tc.b)
			if errA != nil || errB != nil {
				t.Fatalf("ParseScope err: %v, %v", errA, errB)
			}
			if got := sa.Contains(sb); got != tc.want {
				t.Fatalf("Scope.Contains(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

func TestTemplateMatchesFastPaths(t *testing.T) {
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

func TestHasNegationAndGoverns(t *testing.T) {
	t.Run("detects a ! negation pattern", func(t *testing.T) {
		if !HasNegation([]string{"src/**", "!src/gen/**"}) {
			t.Fatal("HasNegation = false, want true")
		}
		if HasNegation([]string{"src/**"}) {
			t.Fatal("HasNegation = true, want false")
		}
	})

	t.Run("governs matches positive patterns and excludes ! patterns", func(t *testing.T) {
		if !Governs([]string{"src/**", "!src/gen/**"}, []string{"src/a.go"}) {
			t.Fatal("Governs = false for src/a.go, want true")
		}
		if Governs([]string{"src/**", "!src/gen/**"}, []string{"src/gen/a.go"}) {
			t.Fatal("Governs = true for excluded path, want false")
		}
		if !Governs([]string{"src/**"}, []string{"src"}) {
			t.Fatal("Governs = false for src matching src/**, want true")
		}
		if !Governs([]string{"src/{name}.go"}, []string{"src/a.go"}) {
			t.Fatal("Governs = false for src/a.go matching capture, want true")
		}
	})
}

func TestGlobVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.FromSlash("../../../fixtures/glob/vectors.tsv"))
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

func TestExpand(t *testing.T) {
	cases := []struct {
		name, target string
		captures     map[string]string
		want         string
		wantErr      bool
	}{
		{"replaces ${name}", "src/${area}/${name}.test.ts", map[string]string{"area": "ui", "name": "card"}, "src/ui/card.test.ts", false},
		{"transforms ${name:pascal} from kebab-case", "src/nav/${name:pascal}Nav.tsx", map[string]string{"name": "user-card"}, "src/nav/UserCardNav.tsx", false},
		{"transforms ${name:pascal} from snake_case", "src/nav/${name:pascal}Nav.tsx", map[string]string{"name": "open_ai"}, "src/nav/OpenAiNav.tsx", false},
		{"transforms ${name:pascal} from single word", "src/nav/${name:pascal}Nav.tsx", map[string]string{"name": "openai"}, "src/nav/OpenaiNav.tsx", false},
		{"errors on unbound capture", "src/${missing}.ts", map[string]string{"name": "card"}, "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Expand(c.target, c.captures)
			if (err != nil) != c.wantErr {
				t.Fatalf("Expand err = %v, wantErr %v", err, c.wantErr)
			}
			if !c.wantErr && got != c.want {
				t.Fatalf("Expand = %q, want %q", got, c.want)
			}
		})
	}
}

func TestTemplateExactAndErrors(t *testing.T) {
	t.Run("reports exactness for plain, repeated and constrained captures", func(t *testing.T) {
		for _, c := range []struct {
			pattern string
			exact   bool
		}{
			{"src/{name}.ts", true},
			{"{a}/{a}.ts", false},
			{"pkg/{p:matches(ai$)}", false},
		} {
			tmpl, err := Parse(c.pattern)
			if err != nil {
				t.Fatalf("Parse(%q): %v", c.pattern, err)
			}
			if tmpl.Exact() != c.exact {
				t.Fatalf("%q Exact = %v, want %v", c.pattern, tmpl.Exact(), c.exact)
			}
		}
	})

	t.Run("refuses a reference in a scope pattern", func(t *testing.T) {
		if _, err := Parse("src/${name}.ts"); err == nil {
			t.Fatal("Parse succeeded on scope with ${name}")
		}
	})

	t.Run("refuses an invalid capture regex", func(t *testing.T) {
		if _, err := Parse("pkg/{p:matches(()}"); err == nil {
			t.Fatal("Parse succeeded on invalid capture regex")
		}
	})
}

func language(t *testing.T, lang string) *regexp.Regexp {
	t.Helper()
	re, err := regexp.Compile("^(?:" + lang + ")$")
	if err != nil {
		t.Fatalf("language %q does not compile: %v", lang, err)
	}
	return re
}

func TestTemplateMatch(t *testing.T) {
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

func TestLanguages(t *testing.T) {
	t.Run("a template's language holds the paths it matches and no others", func(t *testing.T) {
		tmpl, err := Parse("src/{area}/{name}.tsx")
		if err != nil {
			t.Fatal(err)
		}

		re := language(t, tmpl.Language())

		if !re.MatchString("src/ui/card.tsx") || re.MatchString("src/card.tsx") {
			t.Fatalf("language %q", tmpl.Language())
		}
	})

	t.Run("a target with plain captures names one segment per capture, exactly", func(t *testing.T) {
		lang, exact, err := TargetLanguage("src/${area}/${name}.test.ts", nil)
		if err != nil {
			t.Fatal(err)
		}

		re := language(t, lang)

		if !exact || !re.MatchString("src/ui/card.test.ts") || re.MatchString("src/ui/x/card.test.ts") {
			t.Fatalf("lang %q exact %v", lang, exact)
		}
	})

	t.Run("a target with a pascal capture is widened to any segment, not exactly", func(t *testing.T) {
		lang, exact, err := TargetLanguage("src/nav/${name:pascal}Nav.tsx", nil)
		if err != nil {
			t.Fatal(err)
		}

		if exact || !language(t, lang).MatchString("src/nav/anythingNav.tsx") {
			t.Fatalf("lang %q exact %v", lang, exact)
		}
	})

	t.Run("a scope's language unions its positive patterns and reports a ! pattern", func(t *testing.T) {
		scope, err := ParseScope([]string{"src/*.go", "lib/**", "!src/gen.go"})
		if err != nil {
			t.Fatal(err)
		}
		lang, negated := scope.Language, scope.Negated

		re := language(t, lang)

		if !negated || !re.MatchString("src/a.go") || !re.MatchString("lib/x/y.go") || re.MatchString("docs/a.go") {
			t.Fatalf("lang %q negated %v", lang, negated)
		}
	})

	t.Run("a scope with no ! pattern and plain globs is exact", func(t *testing.T) {
		scope, err := ParseScope([]string{"src/*.go"})

		if err != nil || scope.Negated || !scope.Exact {
			t.Fatalf("scope %+v err %v", scope, err)
		}
	})

	t.Run("a target treats *, ? and ** as literal characters rather than globs", func(t *testing.T) {
		for _, c := range []struct {
			target, match, reject string
		}{
			{"src/*.test.ts", "src/*.test.ts", "src/a.test.ts"},
			{"src/a?.ts", "src/a?.ts", "src/ab.ts"},
			{"src/**/a.ts", "src/**/a.ts", "src/x/a.ts"},
		} {
			lang, exact, err := TargetLanguage(c.target, nil)
			if err != nil {
				t.Fatalf("TargetLanguage(%q, nil): %v", c.target, err)
			}
			re := language(t, lang)
			if !exact || !re.MatchString(c.match) || re.MatchString(c.reject) {
				t.Fatalf("target %q lang %q exact %v: match=%v reject=%v", c.target, lang, exact, re.MatchString(c.match), re.MatchString(c.reject))
			}
		}
	})
}

func TestScopeOverlaps(t *testing.T) {
	cases := []struct {
		a, b []string
		want bool
	}{
		{[]string{"lib/*/*_test.go"}, []string{"lib/pool/**"}, true},
		{[]string{"src/**/*.go"}, []string{"src/**/*_test.go"}, true},
		{[]string{"src/{name}.go"}, []string{"src/a?.go"}, true},
		{[]string{"src/**/*.go"}, []string{"docs/**"}, false},
		{[]string{"src/*.go"}, []string{"src/*.md"}, false},
		{[]string{"a.go"}, []string{"b.go"}, false},
		{[]string{"src/**", "!src/gen/**"}, []string{"src/a.go"}, false},
	}
	for _, c := range cases {
		a, errA := ParseScope(c.a)
		b, errB := ParseScope(c.b)
		if errA != nil || errB != nil {
			t.Fatal(errA, errB)
		}
		if got := a.Overlaps(b); got != c.want {
			t.Errorf("%v overlaps %v = %v, want %v", c.a, c.b, got, c.want)
		}
		if got := b.Overlaps(a); got != c.want {
			t.Errorf("%v overlaps %v = %v, want %v", c.b, c.a, got, c.want)
		}
	}
}
