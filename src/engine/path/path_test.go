package path

import (
	"regexp"
	"slices"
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
		{"errors on an unknown modifier", "src/${name:camel}.ts", map[string]string{"name": "card"}, "", true},
		{"errors on a ${ left open", "src/${name}/${", map[string]string{"name": "card"}, "", true},
		{"errors on a malformed reference before a good one", "src/${bad!}/${name}", map[string]string{"name": "card"}, "", true},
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
		lang, negated := scope.Language, scope.negative != nil

		re := language(t, lang)

		if !negated || !re.MatchString("src/a.go") || !re.MatchString("lib/x/y.go") || re.MatchString("docs/a.go") {
			t.Fatalf("lang %q negated %v", lang, negated)
		}
	})

	t.Run("a scope with no ! pattern and plain globs is exact", func(t *testing.T) {
		scope, err := ParseScope([]string{"src/*.go"})

		if err != nil || scope.negative != nil || !scope.Exact {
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

func overlaps(a, b *Scope) bool {
	_, ok := a.Overlap(b)
	return ok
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
		{[]string{"src/**", "!src/gen/**"}, []string{"src/a.go"}, true},
		{[]string{"src/**", "!src/*.go"}, []string{"src/a.go"}, false},
	}
	for _, c := range cases {
		a, errA := ParseScope(c.a)
		b, errB := ParseScope(c.b)
		if errA != nil || errB != nil {
			t.Fatal(errA, errB)
		}
		if got := overlaps(a, b); got != c.want {
			t.Errorf("%v overlaps %v = %v, want %v", c.a, c.b, got, c.want)
		}
		if got := overlaps(b, a); got != c.want {
			t.Errorf("%v overlaps %v = %v, want %v", c.b, c.a, got, c.want)
		}
	}
}

func TestScopesAgreeWithTheirPaths(t *testing.T) {
	var paths []string
	for _, dir := range []string{"", "src/", "src/gen/", "src/gen/x/", "docs/"} {
		for _, name := range []string{"a.go", "b.go", "a_test.go", "a.md", "gen"} {
			paths = append(paths, dir+name)
		}
	}
	lists := [][]string{{"**"}, {"src/**"}, {"src/*.go"}, {"src/a.go"}, {"docs/**"}, {"**/*.go"}, {"src/{name}.go"}, {"src/gen/**", "docs/*"}}
	excluded := []string{"!src/gen/**", "!src/gen/x/**", "!src/a.go", "!**/*_test.go", "!docs/**", "!**"}
	var all [][]string
	for _, list := range lists {
		all = append(all, list)
		for _, one := range excluded {
			all = append(all, slices.Concat(list, []string{one}))
		}
	}
	contained, shared := 0, 0
	for _, a := range all {
		for _, b := range all {
			from, _ := ParseScope(a)
			to, _ := ParseScope(b)
			if from.Contains(to) {
				contained++
				if !Governs(a, paths) {
					t.Errorf("%v is said to lie in %v and matches nothing", a, b)
				}
				for _, p := range paths {
					if Governs(a, []string{p}) && !Governs(b, []string{p}) {
						t.Errorf("%v is said to lie in %v, which leaves out %s", a, b, p)
					}
				}
			}
			witness, meets, decided := from.Decide(to)
			if meets {
				shared++
				if !Governs(a, []string{witness}) || !Governs(b, []string{witness}) {
					t.Errorf("%v and %v are said to share %s", a, b, witness)
				}
			}
			if !meets && decided {
				for _, p := range paths {
					if Governs(a, []string{p}) && Governs(b, []string{p}) {
						t.Errorf("%v and %v are said to share nothing, and share %s", a, b, p)
					}
				}
			}
		}
	}
	if contained < 200 || shared < 1000 {
		t.Fatalf("only %d pairs contained and %d sharing, so little was tested", contained, shared)
	}
}

func TestApartOnlyWhereNoPathMatchesBoth(t *testing.T) {
	sources := []string{
		"src", "src/", "src/a.go", "a.go", "go", "**", "*", "**/*.go", "**/a.go", "src/**", "src/**/", "src/**/a.go", "src/**a.go", "src/***", "s*c",
		"src/*.go", "src/*/a.go", "src/a.??", "src/{name}.go", "{name}", "{name}.go", "src/{name}", "src{", "src}/a.go", "lib/**", "lib/{a}/{b}_test.go", "*_test.go", "src*", "src/a", "**/src",
	}
	apartPairs := 0
	for _, a := range sources {
		for _, b := range sources {
			sa, sb := scopeOf([]*Template{parse(t, a)}), scopeOf([]*Template{parse(t, b)})
			_, meets, decided := sa.exactMachine().Meets(sb.exactMachine())
			got := apart(sa.positive[0], sb.positive)

			if got && (meets || !decided) {
				t.Errorf("%s and %s are called apart, but a path matches both", a, b)
			}
			if got {
				apartPairs++
			}
		}
	}

	if apartPairs < 200 {
		t.Errorf("only %d pairs are called apart, so the search still runs for most", apartPairs)
	}
}

func parse(t *testing.T, source string) *Template {
	t.Helper()
	tmpl, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	return tmpl
}

func TestScopeIsNotContainedWhenAnExclusionIsUndecided(t *testing.T) {
	from, _ := ParseScope([]string{"src/b?/bc"})
	excluded, _ := ParseScope([]string{"src/{x}/{x}"})
	to, _ := ParseScope([]string{"src/**", "!src/{x}/{x}"})

	if _, _, decided := from.Decide(excluded); decided {
		t.Fatal("the overlap was decided, so this tests nothing")
	}
	if from.Contains(to) {
		t.Fatal("src/b?/bc is said to lie in src/** without src/{x}/{x}, which leaves out src/bc/bc")
	}
}
