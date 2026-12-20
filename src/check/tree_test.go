package check

import (
	"slices"
	"strings"
	"testing"

	"github.com/whaaaley/canon/src/engine/text"
	"github.com/whaaaley/canon/src/rules"
)

func codeClaim(op, name, value string) rules.Claim {
	return rules.Claim{Op: text.Op(op), Value: value, Pattern: name, Language: "go"}
}

func TestTreeClaims(t *testing.T) {
	files := map[string]string{
		"lib/a.go":         "package lib\nfunc F() { panic(1) }\n",
		"lib/b.go":         "package lib\nfunc G( { panic(1)\n",
		"lib/README.md":    "panic(1)\n",
		"cmd/tool/main.go": "package main\nfunc main() { log.Fatal(run()) }\n",
	}
	paths := slices.Sorted(func(yield func(string) bool) {
		for p := range files {
			if !yield(p) {
				return
			}
		}
	})

	t.Run("matches only files of the pattern's language and reports a file that does not parse", func(t *testing.T) {
		file := rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"lib/**"}, Claims: []rules.Claim{codeClaim("not matches", "panic-call", "panic($$$A)")}},
		}}
		problems, _, _ := Run(file, paths, holding(files))
		want := []string{
			"lib/b.go: does not parse as go",
			"r1: not matches panic-call ('panic($$$A)') is held by lib/a.go",
		}
		same(t, problems, want...)
	})

	t.Run("names the language of the pattern a file does not parse under", func(t *testing.T) {
		broken := map[string]string{"a.go": "package p\nfunc ( { panic(1)\n", "b.py": "eval(x)\ndef (\n", "c.ts": "eval(x)\nfunction (\n"}
		python, typescript := codeClaim("not matches", "eval-py", "eval($$$A)"), codeClaim("not matches", "eval-ts", "eval($$$A)")
		python.Language, typescript.Language = "python", "typescript"
		file := rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"*"}, Claims: []rules.Claim{codeClaim("not matches", "panic-call", "panic($$$A)"), python, typescript}},
		}}
		problems, _, _ := Run(file, []string{"a.go", "b.py", "c.ts"}, holding(broken))
		same(t, problems, "a.go: does not parse as go", "b.py: does not parse as python", "c.ts: does not parse as typescript")
	})

	t.Run("proves a clash between two code patterns from the rules alone", func(t *testing.T) {
		file := rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"cmd/*/main.go"}, Claims: []rules.Claim{codeClaim("matches", "log-fatal", "log.Fatal($$$A)")}},
			{Name: "r2", Paths: []string{"cmd/**"}, Claims: []rules.Claim{codeClaim("not matches", "fatal-call", "$P.Fatal($$$A)")}},
		}}
		problems, _, _ := Run(file, paths, holding(files))
		if len(problems) == 0 || problems[0] != `Conflict: r1 and r2 cannot both hold on cmd/tool/main.go: r1 matches log-fatal ('log.Fatal($$$A)') requires "log.Fatal()", which r2 not matches fatal-call ('$P.Fatal($$$A)') forbids` {
			t.Fatalf("problems = %v", problems)
		}
	})

	t.Run("warns instead of comparing code with text", func(t *testing.T) {
		file := rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"cmd/*/main.go"}, Claims: []rules.Claim{codeClaim("matches", "log-fatal", "log.Fatal($$$A)")}},
			{Name: "r2", Paths: []string{"cmd/**"}, Claims: []rules.Claim{{Op: "not contains", Value: "Fatal"}}},
			{Name: "r3", Paths: []string{"cmd/*/main.go"}, Claims: []rules.Claim{{Op: "contains", Value: "x", Each: true}}},
			{Name: "r4", Paths: []string{"cmd/**"}, Forbidden: true},
		}}
		_, warnings, _ := Run(file, paths, holding(files))
		want := []string{
			"warning: r1 and r2 were not compared, since one states code and the other text",
			"warning: r1 and r3 were not compared, since one states code and the other text",
			"warning: r1 and r4 were not compared, since one states code and the other bans paths",
		}
		if !slices.Equal(warnings, want) {
			t.Fatalf("warnings = %v, want %v", warnings, want)
		}
	})

	t.Run("warns with its reason on each pair the search leaves undecided", func(t *testing.T) {
		long := "f(1" + strings.Repeat(", 1", 70) + ")"
		each := func(c rules.Claim) rules.Claim { c.Each = true; return c }
		file := rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"cmd/*/main.go"}, Claims: []rules.Claim{each(codeClaim("matches", "long", long)), each(codeClaim("matches", "sum", "$$$A + 1"))}},
			{Name: "r2", Paths: []string{"cmd/*/main.go"}, Claims: []rules.Claim{each(codeClaim("matches", "panic-call", "panic($$$A)"))}},
			{Name: "r3", Paths: []string{"cmd/*/main.go"}, Claims: []rules.Claim{codeClaim("not matches", "same", "$X == $X")}},
			{Name: "r4", Paths: []string{"cmd/*/main.go"}, Claims: []rules.Claim{each(codeClaim("matches", "twice", "$Y + $Y"))}},
			{Name: "r5", Paths: []string{"cmd/*/main.go"}, Claims: []rules.Claim{codeClaim("not matches", "zed", "zed($A)")}},
		}}
		_, warnings, _ := Run(file, paths, holding(files))
		want := []string{
			"warning: r1 and r3 were not compared, since same ('$X == $X') uses the same placeholder twice",
			"warning: r1 and r3 were not compared, since same ('$X == $X') uses the same placeholder twice",
			"warning: r1 and r5 were not decided within the search limit",
			"warning: r2 and r3 were not compared, since same ('$X == $X') uses the same placeholder twice",
			"warning: r4 and r3 were not compared, since same ('$X == $X') uses the same placeholder twice",
			"warning: r4 and r5 were not compared, since twice ('$Y + $Y') uses the same placeholder twice",
			"warning: r1 and r1 were not decided within the search limit",
			"warning: r1 and r2 were not decided within the search limit",
			"warning: r1 and r4 were not compared, since twice ('$Y + $Y') uses the same placeholder twice",
			"warning: r1 and r2 were not compared, since the example file the search built does not parse back",
			"warning: r1 and r4 were not compared, since twice ('$Y + $Y') uses the same placeholder twice",
			"warning: r2 and r4 were not compared, since twice ('$Y + $Y') uses the same placeholder twice",
		}
		if !slices.Equal(warnings, want) {
			t.Fatalf("warnings = %q, want %q", warnings, want)
		}
	})
}

func TestCodePatternSamples(t *testing.T) {
	file := rules.File{
		Patterns: map[string]rules.Pattern{"p": {Name: "p", Language: "go", Code: "panic($$$A)", Hits: []string{"func f() { recover() }", "func ("}, Misses: []string{"func f() { panic(1) }"}}},
		Rules:    []rules.Rule{{Name: "r1", Paths: []string{"a.go"}, Claims: []rules.Claim{codeClaim("not matches", "p", "panic($$$A)")}}},
	}
	problems, _, _ := Run(file, []string{"a.go"}, holding(map[string]string{"a.go": "package a\n"}))
	want := []string{
		`patterns.p: code does not match its hits sample "func f() { recover() }"`,
		`patterns.p: hits sample "func (" does not parse as go`,
		`patterns.p: code matches its misses sample "func f() { panic(1) }"`,
	}
	same(t, problems, want...)
}

func TestCodePairsWarnWhenOverlapIsUndecided(t *testing.T) {
	each := func(name string, paths []string, op, value string) rules.Rule {
		c := codeClaim(op, name, value)
		c.Each = true
		return rules.Rule{Name: name, Paths: paths, Claims: []rules.Claim{c}}
	}
	file := rules.File{Rules: []rules.Rule{
		each("r1", []string{"cmd/{a}/main.go"}, "matches", "f($A)"),
		each("r2", []string{"cmd/{a}/x/{a}.go"}, "not matches", "g($A)"),
		each("r3", []string{"cmd/{a}/x/{a}.go"}, "matches", "h($A)"),
		{Name: "r4", Paths: []string{"cmd/{a}/x/{a}.go"}, Claims: []rules.Claim{{Op: "not contains", Value: "x"}}},
		{Name: "r5", Paths: []string{"cmd/{a}/x/{a}.go"}, Claims: []rules.Claim{{Op: "contains", Value: "y", Each: true}}},
	}}
	_, warnings, _ := Run(file, nil, holding(map[string]string{}))
	want := []string{
		"warning: r1 and r2 were not compared, since canon could not tell whether their paths overlap",
		"warning: r1 and r4 were not compared, since one states code and the other text",
		"warning: r3 and r4 were not compared, since one states code and the other text",
		"warning: r5 and r2 were not compared, since one states code and the other text",
		"warning: r1 and r3 were not compared, since canon could not tell whether their paths overlap",
		"warning: r1 and r5 were not compared, since one states code and the other text",
		"warning: r3 and r5 were not compared, since one states code and the other text",
	}
	if !slices.Equal(warnings, want) {
		t.Fatalf("warnings = %q, want %q", warnings, want)
	}
}

func TestCodeWarnsWhenAPathBanOverlapIsUndecided(t *testing.T) {
	c := codeClaim("matches", "f-call", "f($A)")
	file := rules.File{Rules: []rules.Rule{
		{Name: "r1", Paths: []string{"cmd/{a}/main.go"}, Claims: []rules.Claim{c}},
		{Name: "r2", Paths: []string{"cmd/{a}/x/{a}.go"}, Forbidden: true},
	}}
	_, warnings, _ := Run(file, nil, holding(map[string]string{}))
	want := []string{"warning: r1 and r2 were not compared, since one states code and the other bans paths"}
	if !slices.Equal(warnings, want) {
		t.Fatalf("warnings = %q, want %q", warnings, want)
	}
}
