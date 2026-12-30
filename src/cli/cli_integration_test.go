package cli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/whaaaley/canon/src/testtree"
)

const header = `version = 4
ignore = []
uses = []

[keys]
"code.layout" = { scope = "file" }
"code.lines" = { scope = "file" }
`

type place struct {
	root string
}

func project(t *testing.T, files map[string]string) place {
	t.Helper()
	return place{root: testtree.With(t, files)}
}

func (at place) run(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	code := Run(args, at.root, &out)
	return code, out.String()
}

func run(t *testing.T, files map[string]string, args ...string) (int, string) {
	t.Helper()
	return project(t, files).run(t, args...)
}

func rulesWith(tables ...string) map[string]string {
	return map[string]string{
		"canon.toml": header + strings.Join(tables, "\n"),
		"src/a.go":   "package a\n",
		"src/b.go":   "package b\n",
		"README.md":  "# readme\n",
	}
}

func rule(title, paths string, extra ...string) string {
	lines := []string{
		"[[rule]]",
		`title = "` + title + `"`,
		"paths = " + paths,
	}
	hasWhy := false
	for _, line := range extra {
		if strings.HasPrefix(line, "why ") || strings.HasPrefix(line, "why=") {
			hasWhy = true
		}
	}
	if !hasWhy {
		lines = append(lines, `why = "reason"`)
	}
	lines = append(lines, extra...)
	return strings.Join(lines, "\n") + "\n"
}

func expect(t *testing.T, code int, out string, wantCode int, wantText ...string) {
	t.Helper()
	if code != wantCode {
		t.Fatalf("exit %d, want %d; output:\n%s", code, wantCode, out)
	}
	for _, text := range wantText {
		if !strings.Contains(out, text) {
			t.Fatalf("output lacks %q:\n%s", text, out)
		}
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) < 2 || !strings.HasPrefix(lines[len(lines)-2], "hint: ") || !strings.HasPrefix(lines[len(lines)-1], "next: ") {
		t.Fatalf("output does not end with hint: and next: lines:\n%s", out)
	}
	if strings.Contains(out, "don't:") {
		t.Fatalf("output holds a don't: line:\n%s", out)
	}
}

type runCase struct {
	name    string
	project map[string]string
	args    []string
	code    int
	want    []string
}

func runCases(t *testing.T, cases []runCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out := run(t, c.project, c.args...)

			expect(t, code, out, c.code, c.want...)
		})
	}
}

func expectLine(t *testing.T, out string, parts ...string) {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		holdsAll := true
		for _, part := range parts {
			if !strings.Contains(line, part) {
				holdsAll = false
			}
		}
		if holdsAll {
			return
		}
	}
	t.Fatalf("no line holds all of %q:\n%s", parts, out)
}

func TestHelp(t *testing.T) {
	for _, arg := range []string{"help", "--help"} {
		t.Run("prints the README's Usage page for "+arg, func(t *testing.T) {
			readme, err := os.ReadFile("../../README.md")
			if err != nil {
				t.Fatal(err)
			}
			_, usage, _ := strings.Cut(string(readme), "\n## Usage\n")
			_, block, _ := strings.Cut(usage, "```\n")
			block, _, _ = strings.Cut(block, "```\n")

			code, out := project(t, map[string]string{}).run(t, arg)

			want := block + "hint: canon takes check, show with paths, uncovered, --version, or help\nnext: run canon check\n"
			if code != 0 || out != want {
				t.Fatalf("exit %d, output differs from the README's Usage block with guidance:\n%s", code, out)
			}
		})
	}
}

func TestVersion(t *testing.T) {
	for _, arg := range []string{"--version", "-v"} {
		t.Run("prints the build's version for "+arg, func(t *testing.T) {
			code, out := project(t, map[string]string{}).run(t, arg)

			expect(t, code, out, 0, "canon (devel)\nhint: go install github.com/whaaaley/canon@latest installs the newest release\nnext: run canon check\n")
		})
	}
}

func TestRefusals(t *testing.T) {
	runCases(t, []runCase{
		{"refuses an unknown command with the usage line", rulesWith(), []string{"list"}, 2, []string{usage}},
		{"refuses no command with the usage line", rulesWith(), []string{}, 2, []string{usage}},
		{"refuses an extra argument with the usage line", rulesWith(), []string{"check", "now"}, 2, []string{usage}},
		{"refuses a folder with no canon.toml", map[string]string{"a.txt": ""}, []string{"check"}, 2, []string{"canon: canon.toml not found"}},
	})

	for _, c := range []struct{ name, old, new, want string }{
		{"refuses a version 2 file", "version = 4", "version = 2", "canon: canon.toml has version 2, and this canon reads version 4"},
		{"refuses a file whose version is not an integer", "version = 4", `version = "4"`, "and this canon reads version 4"},
		{"refuses a file with no version", "version = 4\n", "", "and this canon reads version 4"},
		{"refuses a shared rules file that is missing", "uses = []", `uses = ["shared.toml"]`, "canon: shared.toml not found"},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := rulesWith()
			files["canon.toml"] = strings.Replace(files["canon.toml"], c.old, c.new, 1)

			code, out := run(t, files, "check")

			expect(t, code, out, 2, c.want)
		})
	}
}

func TestCheckPasses(t *testing.T) {
	t.Run("passes consistent rules", func(t *testing.T) {
		code, out := run(t, rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`)), "check")

		expect(t, code, out, 0)
	})

	t.Run("prints an undecided pair as a warning and still passes", func(t *testing.T) {
		wide := strings.Repeat("(a|b)", 24)
		files := rulesWith(
			rule("Rule one", `["src/c.txt"]`, `claims = [{ op = "matches", pattern = "one" }]`),
			rule("Rule two", `["src/c.txt"]`, `claims = [{ op = "not matches", pattern = "two" }]`),
			patternTable("one", "(a|b)*a"+wide, strings.Repeat("a", 25), "b"),
			patternTable("two", "(a|b)*b"+wide, "b"+strings.Repeat("a", 24), "a"),
		)
		files["src/c.txt"] = strings.Repeat("a", 25)

		code, out := run(t, files, "check")

		expect(t, code, out, 0)
		expectLine(t, out, `warning: "Rule one" and "Rule two" were not decided within the search limit`)
	})
}

func readFrom(t *testing.T, root, path string) (string, error) {
	t.Helper()
	reader, err := newGovernedReader(root)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	content, err := reader.Read(path)
	return string(content), err
}

func TestCheckReads(t *testing.T) {
	t.Run("checks multiple claims before reusing each file buffer", func(t *testing.T) {
		files := rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "required" }, { op = "not matches", pattern = "pastry" }, { op = "not contains", value = "stale tail" }]`), patternTable("pastry", "(?i)pastry", "PASTRY", "past"))
		files["src/a.txt"] = "required Paſtry stale tail"
		files["src/b.txt"] = "short"

		code, out := run(t, files, "check")

		expect(t, code, out, 1)
		expectLine(t, out, `"Rule one": not matches pastry ('(?i)pastry') is held by src/a.txt`)
		expectLine(t, out, `"Rule one": not contains "stale tail" is held by src/a.txt`)
		if strings.Contains(out, "held by no governed file") || strings.Contains(out, "src/b.txt") {
			t.Fatal(out)
		}
	})

	for _, c := range []struct {
		name, file, target, link, read string
	}{
		{"refuses a governed path whose folder is a symlink", "real/a.txt", "real", "src", "src/a.txt"},
		{"refuses a nested symlinked subfolder", "real/c.txt", "real", "a/sub", "a/sub/c.txt"},
		{"refuses a governed file replaced by a symlink", "secret.txt", "secret.txt", "a.txt", "a.txt"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := testtree.With(t, map[string]string{c.file: "x", "a/ok.txt": "ok"})
			testtree.Symlink(t, filepath.Join(root, c.target), filepath.Join(root, c.link))

			if _, err := readFrom(t, root, c.read); err == nil {
				t.Fatalf("read %s through a symlink", c.read)
			}
		})
	}

	t.Run("reads multiple nested files under one check", func(t *testing.T) {
		files := rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "deep" }, { op = "not contains", value = "bad" }]`))
		files["src/nested/deep/file.go"] = "package deep\n"
		code, out := run(t, files, "check")
		expect(t, code, out, 0)
	})
}

func TestCheckSchema(t *testing.T) {
	t.Run("reports a file that is not valid TOML", func(t *testing.T) {
		files := rulesWith()
		files["canon.toml"] = header + "[[rule]\n"

		code, out := run(t, files, "check")

		expect(t, code, out, 1, "line")
	})

	runCases(t, []runCase{
		{"reports an unknown key in a rule with its quoted title", rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`, `owner = "x"`)), []string{"check"}, 1, []string{`"Rule one"`, "owner"}},
		{"reports a value of the wrong type", rulesWith(rule("Rule one", `"src/**"`, `claims = [{ op = "contains", value = "package" }]`)), []string{"check"}, 1, []string{"paths"}},
		{"reports an empty title", rulesWith(rule("", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`)), []string{"check"}, 1, []string{"title must not be empty"}},
		{"reports a pattern that does not compile", rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "matches", pattern = "open" }]`), patternTable("open", "(", "x", "y")), []string{"check"}, 1, []string{"patterns.open: regex does not compile"}},
	})

	t.Run("reports an unknown top-level key", func(t *testing.T) {
		files := rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`))
		files["canon.toml"] = "colour = \"red\"\n" + files["canon.toml"]

		code, out := run(t, files, "check")

		expect(t, code, out, 1, "colour")
	})

	for _, c := range []struct {
		name, title, without string
		want                 []string
	}{
		{"reports a missing required field with the rule number", "Rule one", "title = \"Rule one\"\n", []string{"rule 1", "title"}},
		{"reports missing why as a schema problem", "No why", "why = \"reason\"\n", []string{`"No why": missing why`}},
	} {
		t.Run(c.name, func(t *testing.T) {
			table := strings.Replace(rule(c.title, `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`), c.without, "", 1)

			code, out := run(t, rulesWith(table), "check")

			expect(t, code, out, 1, c.want...)
		})
	}

	for _, c := range []struct{ name, old, new, want string }{
		{"reports a missing top-level list", "[keys]\n\"code.layout\" = { scope = \"file\" }\n\"code.lines\" = { scope = \"file\" }\n", "", "keys"},
		{"reports a top-level list that is not an array of strings", "ignore = []", "ignore = [1]", "ignore"},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`))
			files["canon.toml"] = strings.Replace(files["canon.toml"], c.old, c.new, 1)

			code, out := run(t, files, "check")

			expect(t, code, out, 1, c.want)
		})
	}

	t.Run("reports two rules with the same title", func(t *testing.T) {
		one := rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`)

		code, out := run(t, rulesWith(one, one), "check")

		expect(t, code, out, 1, `"Rule one"`, "used by 2 rules")
	})
}

func TestCheckLists(t *testing.T) {
	runCases(t, []runCase{
		{"reports a setting key missing from keys", rulesWith(rule("Rule one", `["src/**"]`, `rules = [{ key = "code.colour", op = "=", value = "red" }]`)), []string{"check"}, 1, []string{`"Rule one"`, "code.colour"}},
	})
}

func TestCheckGlobs(t *testing.T) {
	t.Run("reports a glob matching no file", func(t *testing.T) {
		code, out := run(t, rulesWith(rule("Rule one", `["docs/**"]`, `claims = [{ op = "contains", value = "x" }]`)), "check")

		expect(t, code, out, 1, `"Rule one"`, "docs/**")
	})

	t.Run("reports a glob matching only ignored files", func(t *testing.T) {
		files := rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`))
		files["canon.toml"] = strings.Replace(files["canon.toml"], "ignore = []", `ignore = ["src/**"]`, 1)

		code, out := run(t, files, "check")

		expect(t, code, out, 1, `"Rule one"`, "src/**")
	})
}

func TestCheckConflicts(t *testing.T) {
	cases := []struct {
		name     string
		claimA   string
		claimB   string
		conflict bool
	}{
		{"reports = of two different values on one key", `rules = [{ key = "code.layout", op = "=", value = "one" }]`, `rules = [{ key = "code.layout", op = "=", value = "split" }]`, true},
		{"passes = of one value twice", `rules = [{ key = "code.layout", op = "=", value = "split" }]`, `rules = [{ key = "code.layout", op = "=", value = "split" }]`, false},
		{"reports >= above <=", `rules = [{ key = "code.lines", op = "<=", value = 3 }]`, `rules = [{ key = "code.lines", op = ">=", value = 5 }]`, true},
		{"passes >= below <=", `rules = [{ key = "code.lines", op = "<=", value = 5 }]`, `rules = [{ key = "code.lines", op = ">=", value = 3 }]`, false},
		{"reports = above <=", `rules = [{ key = "code.lines", op = "=", value = 7 }]`, `rules = [{ key = "code.lines", op = "<=", value = 3 }]`, true},
		{"passes = under <=", `rules = [{ key = "code.lines", op = "=", value = 2 }]`, `rules = [{ key = "code.lines", op = "<=", value = 3 }]`, false},
		{"reports = below >=", `rules = [{ key = "code.lines", op = "=", value = 2 }]`, `rules = [{ key = "code.lines", op = ">=", value = 3 }]`, true},
		{"reports a text claimed contained and not contained", `claims = [{ op = "contains", value = "package" }]`, `claims = [{ op = "not contains", value = "package" }]`, true},
		{"reports a pattern claimed matched and not matched", `claims = [{ op = "matches", pattern = "package" }]`, `claims = [{ op = "not matches", pattern = "package" }]`, true},
		{"reports >= one above <= past float precision", `rules = [{ key = "code.lines", op = "<=", value = 9007199254740992 }]`, `rules = [{ key = "code.lines", op = ">=", value = 9007199254740993 }]`, true},
		{"reports an integer >= one above a float <= past float precision", `rules = [{ key = "code.lines", op = "<=", value = 9007199254740992.0 }]`, `rules = [{ key = "code.lines", op = ">=", value = 9007199254740993 }]`, true},
		{"passes contains and not contains of different text", `claims = [{ op = "contains", value = "package" }]`, `claims = [{ op = "not contains", value = "panic(" }]`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tables := []string{rule("Rule one", `["src/*.go"]`, c.claimA), rule("Rule two", `["src/**"]`, c.claimB)}
			if strings.Contains(c.claimA, "pattern") {
				tables = append(tables, packagePattern)
			}
			code, out := run(t, rulesWith(tables...), "check")

			if !c.conflict {
				expect(t, code, out, 0)
				return
			}
			expect(t, code, out, 1)
			expectLine(t, out, "Conflict:", `"Rule one"`, `"Rule two"`, "src/a.go", "src/b.go")
		})
	}

	t.Run("reports a text clash by glob even with no matching file on disk", func(t *testing.T) {
		files := rulesWith(
			rule("Rule one", `["src/*.ts"]`, `claims = [{ op = "contains", value = "export" }]`),
			rule("Rule two", `["src/**"]`, `claims = [{ op = "not contains", value = "export" }]`),
		)

		code, out := run(t, files, "check")

		expect(t, code, out, 1)
		expectLine(t, out, "Conflict:", `"Rule one"`, `"Rule two"`, "src/*.ts")
	})

	runCases(t, []runCase{
		{"reports text and number rules on one key as a type problem", rulesWith(rule("Rule one", `["src/**"]`, `rules = [{ key = "code.layout", op = "=", value = 1 }]`), rule("Rule two", `["src/*.go"]`, `rules = [{ key = "code.layout", op = "=", value = "1" }]`)), []string{"check"}, 1, []string{"code.layout: rules mix text and number values"}},
		{"passes opposing pattern claims on rules sharing no file", rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "matches", pattern = "package" }]`), rule("Rule two", `["README.md"]`, `claims = [{ op = "not matches", pattern = "package" }]`), packagePattern), []string{"check"}, 0, nil},
	})

	for _, c := range []struct{ name, one, two string }{
		{"passes clashing value rules on rules sharing no file", `rules = [{ key = "code.layout", op = "=", value = "one" }]`, `rules = [{ key = "code.layout", op = "=", value = "split" }]`},
		{"passes opposing text claims on rules sharing no file", `claims = [{ op = "contains", value = "package" }]`, `claims = [{ op = "not contains", value = "package" }]`},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, out := run(t, rulesWith(rule("Rule one", `["src/**"]`, c.one), rule("Rule two", `["README.md"]`, c.two)), "check")

			expect(t, code, out, 0)
		})
	}
}

func TestCheckFailureGuidance(t *testing.T) {
	t.Run("ends a failed check with a next line telling to fix each problem", func(t *testing.T) {
		code, out := run(t, rulesWith(rule("Rule one", `["docs/**"]`, `claims = [{ op = "contains", value = "x" }]`)), "check")

		expect(t, code, out, 1)
		expectLine(t, out, "next: ", "fix each problem")
	})

	t.Run("uses singular problem in the hint when one problem is found", func(t *testing.T) {
		code, out := run(t, rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "missing" }]`)), "check")

		expect(t, code, out, 1)
		expectLine(t, out, "hint: 1 problem")
		if strings.Contains(out, "hint: 1 problems") {
			t.Fatalf("output used plural for one problem:\n%s", out)
		}
	})

	t.Run("uses plural problems in the hint when two problems are found", func(t *testing.T) {
		code, out := run(t, rulesWith(
			rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "missing1" }]`),
			rule("Rule two", `["src/**"]`, `claims = [{ op = "contains", value = "missing2" }]`),
		), "check")

		expect(t, code, out, 1)
		expectLine(t, out, "hint: 2 problems")
	})
}

func TestShow(t *testing.T) {
	one := rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`)
	two := rule("Rule two", `["README.md"]`, `claims = [{ op = "contains", value = "readme" }]`)
	oneShown := "\"Rule one\"\n  why: reason\nhint: 1 matching rule\nnext: follow the rule printed above, then run canon check\n"
	bothShown := "\"Rule one\"\n  why: reason\n\"Rule two\"\n  why: reason\nhint: 2 matching rules\nnext: follow each rule printed above, then run canon check\n"
	for _, c := range []struct {
		name  string
		rules []string
		paths []string
		want  string
	}{
		{"prints each rule whose paths match a given path, as its quoted title and why", []string{one, two}, []string{"src/a.go"}, oneShown},
		{"matches a path written with a leading ./", []string{one}, []string{"./src/a.go"}, oneShown},
		{"leaves out a rule whose ! pattern removes the path", []string{rule("Rule one", `["src/**", "!src/a.go"]`, `claims = [{ op = "contains", value = "package" }]`)}, []string{"src/a.go"}, "hint: no matching rules\nnext: run canon check after editing\n"},
		{"prints a rule once when several given paths match it", []string{one, two}, []string{"src/a.go", "src/b.go", "README.md"}, bothShown},
		{"matches src/** against src itself and {name} captures in show", []string{rule("Rule one", `["src/**"]`, `forbidden = true`), rule("Rule two", `["src/{name}.go"]`, `exists = ["src/${name}_test.go"]`)}, []string{"src", "src/a.go"}, bothShown},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, out := project(t, rulesWith(c.rules...)).run(t, append([]string{"show"}, c.paths...)...)

			if code != 0 || out != c.want {
				t.Fatalf("exit %d, output %q, want %q", code, out, c.want)
			}
		})
	}

	t.Run("leaves the caller's arguments as given", func(t *testing.T) {
		at := project(t, rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`)))
		args := []string{"show", "./src/a.go"}

		Run(args, at.root, io.Discard)

		if args[1] != "./src/a.go" {
			t.Fatalf("args[1] = %q, want ./src/a.go", args[1])
		}
	})

	t.Run("refuses a show with no path with the usage line", func(t *testing.T) {
		code, out := project(t, rulesWith()).run(t, "show")

		expect(t, code, out, 2, usage)
	})

}

func TestCheckPathRules(t *testing.T) {
	t.Run("checks exists, absent, unless and pascal case end-to-end", func(t *testing.T) {
		files := rulesWith(
			rule("Rule one", `["src/providers/{provider:matches(ai$)}"]`, `kind = "dir"`, `exists = ["src/nav/${provider:pascal}Nav.tsx"]`),
			rule("Rule two", `["src/{name}"]`, `kind = "dir"`, `unless = ["src/${name}/schema.ts"]`, `absent = ["src/${name}/migrations"]`),
		)
		delete(files, "src/a.go")
		delete(files, "src/b.go")
		files["src/providers/open-ai/index.ts"] = ""
		files["src/billing/migrations/001.sql"] = ""

		code, out := project(t, files).run(t, "check")

		expect(t, code, out, 1,
			`"Rule one": src/providers/open-ai needs src/nav/OpenAiNav.tsx`,
			`"Rule two": src/billing needs src/billing/migrations absent`,
		)
	})
}

func TestCheckForbiddenAndIf(t *testing.T) {
	t.Run("reports a forbidden path and an if-gated rule end-to-end", func(t *testing.T) {
		files := rulesWith(
			rule("Rule one", `[".github/workflows/*.yml"]`, `forbidden = true`),
			rule("Rule two", `["src/{name}.go"]`, `if = ["src/${name}.gate"]`, `exists = ["src/${name}_test.go"]`),
		)
		files[".github/workflows/ci.yml"] = ""
		files["src/a.gate"] = ""

		code, out := project(t, files).run(t, "check")

		expect(t, code, out, 1, `"Rule one": .github/workflows/ci.yml is forbidden`, `"Rule two": src/a.go needs src/a_test.go`)
		if strings.Contains(out, "src/b.go needs") {
			t.Fatalf("the rule applied to src/b.go, which has no gate:\n%s", out)
		}
	})

	t.Run("prints a path clash warning for a forbidden rule with a ! pattern", func(t *testing.T) {
		files := rulesWith(
			rule("Rule one", `["src/{name}.go"]`, `exists = ["src/${name}_test.go"]`),
			rule("Rule two", `["src/*_test.go", "!src/keep_test.go"]`, `forbidden = true`),
		)
		files["src/a_test.go"] = "package a\n"
		files["src/b_test.go"] = "package b\n"

		_, out := project(t, files).run(t, "check")

		expectLine(t, out, "warning: ", `"Rule two"`)
	})
}

func TestRuleWhyOutput(t *testing.T) {
	for _, c := range []struct{ name, title, why, want string }{
		{"prints single-line why beneath a violated rule", "No panic", `why = "Return errors instead of panicking."`, "\n  why: Return errors instead of panicking.\n"},
		{"prints multi-line why beneath a violated rule whose title contains a colon", "Errors: no panic", "why = \"\"\"\nFirst line.\n\nSecond line.\n\"\"\"", "\n  why: First line.\n\n  Second line.\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := rulesWith(rule(c.title, `["src/**"]`, `claims = [{ op = "not contains", value = "package" }]`, c.why))

			code, out := run(t, files, "check")

			expect(t, code, out, 1, `"`+c.title+`": not contains "package" is held by src/a.go, src/b.go`, c.want)
		})
	}

	t.Run("prints each clashing rule's why beneath a conflict", func(t *testing.T) {
		files := rulesWith(
			rule("High", `["src/**"]`, `rules = [{ key = "code.lines", op = ">=", value = 80 }]`, `why = "Core stays high."`),
			rule("Low", `["src/*.go"]`, `rules = [{ key = "code.lines", op = "<=", value = 50 }]`, `why = "Generated stays low."`),
		)

		code, out := run(t, files, "check")

		expect(t, code, out, 1,
			`Conflict: "High" and "Low" cannot both hold`,
			"\n  \"High\": Core stays high.\n  \"Low\": Generated stays low.\n",
		)
	})

	t.Run("prints why and rejected options beneath a matching rule in show", func(t *testing.T) {
		files := rulesWith(rule("Rule one", `["src/**"]`,
			`claims = [{ op = "contains", value = "package" }]`,
			`why = "Keep package lines."`,
			"[[rule.rejected]]\noption = \"Drop headers\"\nwhy = \"\"\"\nFirst line.\nSecond line.\n\"\"\"",
		))

		code, out := project(t, files).run(t, "show", "src/a.go")

		want := "\"Rule one\"\n  why: Keep package lines.\n  rejected \"Drop headers\": First line.\n  Second line.\nhint: 1 matching rule\nnext: follow the rule printed above, then run canon check\n"
		if code != 0 || out != want {
			t.Fatalf("exit %d, output %q, want %q", code, out, want)
		}
	})
}

type failingWriter struct{ calls int }

func (w *failingWriter) Write([]byte) (int, error) {
	w.calls++
	return 0, errors.New("no space left on device")
}

func TestRunRefusesWhenItsOutputCannotBeWritten(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"check"}} {
		at := project(t, rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`)))
		out := &failingWriter{}
		if code := Run(args, at.root, out); code != 2 || out.calls != 1 {
			t.Errorf("canon %s with a failing stdout exits %d after %d writes, want 2 after one", args[0], code, out.calls)
		}
	}
}

func TestUncovered(t *testing.T) {
	t.Run("lists each file no rule governs, with a count, leaving out governed, ignored and rules files", func(t *testing.T) {
		files := rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`))
		files["canon.toml"] = strings.Replace(files["canon.toml"], "ignore = []", `ignore = ["build/**"]`, 1)
		files["build/out.o"] = "x"
		files["docs/b.md"] = "x"

		code, out := project(t, files).run(t, "uncovered")

		want := "README.md\ndocs/b.md\n2 files no rule governs\nhint: each file above is one to cover with a rule or delete\nnext: add a rule for each file that belongs, delete the rest, then run canon uncovered again\n"
		if code != 0 || out != want {
			t.Fatalf("exit %d, output %q, want %q", code, out, want)
		}
	})

	t.Run("names no file above when every file is governed", func(t *testing.T) {
		files := rulesWith(rule("Rule one", `["**"]`, `claims = [{ op = "contains", value = "package" }]`))

		code, out := project(t, files).run(t, "uncovered")

		want := "0 files no rule governs\nhint: a rule governs every file\nnext: run canon uncovered again once files are added or rules change\n"
		if code != 0 || out != want {
			t.Fatalf("exit %d, output %q, want %q", code, out, want)
		}
	})

	t.Run("refuses when the rules cannot be read", func(t *testing.T) {
		code, _ := project(t, map[string]string{"src/a.go": "package a\n"}).run(t, "uncovered")

		if code != 2 {
			t.Fatalf("exit %d, want 2", code)
		}
	})
}

func TestGitIgnoreSetting(t *testing.T) {
	t.Run("uncovered skips what .gitignore ignores only when gitignore is on", func(t *testing.T) {
		on := rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`))
		on["canon.toml"] = strings.Replace(on["canon.toml"], "uses = []", "uses = []\ngitignore = true", 1)
		on[".gitignore"] = "*.md\n"
		off := rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`))
		off[".gitignore"] = "*.md\n"

		_, onOut := project(t, on).run(t, "uncovered")
		_, offOut := project(t, off).run(t, "uncovered")

		if !strings.HasPrefix(onOut, ".gitignore\n1 file no rule governs\n") {
			t.Fatalf("with gitignore on, output %q", onOut)
		}
		if !strings.HasPrefix(offOut, ".gitignore\nREADME.md\n2 files no rule governs\n") {
			t.Fatalf("with gitignore off, output %q", offOut)
		}
	})
}

func linkedCheckout(t *testing.T, submodule bool) (at place, gitDir, common string) {
	files := rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`))
	files["canon.toml"] = strings.Replace(files["canon.toml"], "uses = []", "uses = []\ngitignore = true", 1)
	files["canon.toml"] = strings.Replace(files["canon.toml"], "ignore = []", `ignore = [".git"]`, 1)
	files["local.txt"] = "x"
	at = project(t, files)
	common = t.TempDir()
	gitDir = filepath.Join(common, "worktrees", "linked")
	pointer := gitDir
	if submodule {
		common = gitDir
		pointer, _ = filepath.Rel(at.root, gitDir)
	}
	write := func(path, content string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(common, "info", "exclude"), "*.txt\n")
	if !submodule {
		write(filepath.Join(gitDir, "commondir"), "../..\n")
	}
	write(filepath.Join(at.root, ".git"), "gitdir: "+pointer+"\n")
	return at, gitDir, common
}

func TestGitIgnoreReadsLinkedExclude(t *testing.T) {
	for name, submodule := range map[string]bool{"worktree with an absolute gitdir and commondir": false, "submodule with a relative gitdir": true} {
		t.Run(name, func(t *testing.T) {
			at, _, _ := linkedCheckout(t, submodule)

			code, out := at.run(t, "uncovered")

			if code != 0 || !strings.HasPrefix(out, "README.md\n1 file no rule governs\n") {
				t.Fatalf("exit %d, output %q, want local.txt ignored through the linked exclude", code, out)
			}
		})
	}
}

func TestGitIgnoreLinkedGitDirectory(t *testing.T) {
	t.Run("a missing git directory refuses", func(t *testing.T) {
		at, gitDir, _ := linkedCheckout(t, true)
		if err := os.RemoveAll(gitDir); err != nil {
			t.Fatal(err)
		}

		code, out := at.run(t, "uncovered")

		expect(t, code, out, 2, "canon could not read .gitignore", "git directory")
	})

	t.Run("an empty gitdir pointer refuses", func(t *testing.T) {
		at, _, _ := linkedCheckout(t, true)
		if err := os.WriteFile(filepath.Join(at.root, ".git"), []byte("gitdir: \n"), 0o644); err != nil {
			t.Fatal(err)
		}

		code, out := at.run(t, "uncovered")

		expect(t, code, out, 2, "canon could not read .gitignore", ".git names no git directory")
	})

	t.Run("a git directory with no exclude file skips it", func(t *testing.T) {
		at, _, common := linkedCheckout(t, false)
		if err := os.Remove(filepath.Join(common, "info", "exclude")); err != nil {
			t.Fatal(err)
		}

		code, out := at.run(t, "uncovered")

		if code != 0 || !strings.HasPrefix(out, "README.md\nlocal.txt\n2 files no rule governs\n") {
			t.Fatalf("exit %d, output %q, want local.txt listed", code, out)
		}
	})
}

func TestGitIgnoreReadsInfoExclude(t *testing.T) {
	files := rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`))
	files["canon.toml"] = strings.Replace(files["canon.toml"], "uses = []", "uses = []\ngitignore = true", 1)
	files["canon.toml"] = strings.Replace(files["canon.toml"], "ignore = []", `ignore = [".git/**"]`, 1)
	files[".git/info/exclude"] = "\ufeff*.txt\nREADME.md\n"
	files[".gitignore"] = "\ufeff!keep.txt\n"
	files["local.txt"] = "x"
	files["keep.txt"] = "x"

	_, out := project(t, files).run(t, "uncovered")

	if !strings.HasPrefix(out, ".gitignore\nkeep.txt\n2 files no rule governs\n") {
		t.Fatalf("output %q, want .gitignore and keep.txt only", out)
	}
}

func TestUncoveredRefusesRulesWithSchemaProblems(t *testing.T) {
	files := rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "has", value = "x" }]`))

	code, out := project(t, files).run(t, "uncovered")

	expect(t, code, out, 2, `canon: "Rule one": claim 1 op has is not a claim operator`, "uncovered needs a rules file with no schema problems")
}

func TestCheckPassesOverABinaryFileOverTheLimit(t *testing.T) {
	big := "\x89PNG\x00" + strings.Repeat("x", fileLimit)
	for _, c := range []struct {
		name   string
		claims string
		code   int
		want   []string
	}{
		{"a forbidding pattern passes over it", `[{ op = "not matches", pattern = "word" }]`, 0, nil},
		{"a required pattern says it is binary", `[{ op = "matches", pattern = "word" }]`, 1, []string{"and a file is binary: src/big.png"}},
		{"a literal beside the pattern needs the whole file", `[{ op = "not matches", pattern = "word" }, { op = "not contains", value = "other" }]`, 1, []string{"src/big.png: cannot read: larger than the file limit"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := rulesWith(rule("Rule one", `["src/**"]`, "claims = "+c.claims), patternTable("word", "word", "a word", "none"))
			files["src/big.png"] = big

			code, out := project(t, files).run(t, "check")

			expect(t, code, out, c.code, c.want...)
		})
	}
}

func TestCheckRefusesAFileOverTheLimit(t *testing.T) {
	for size, want := range map[int]int{fileLimit: 0, fileLimit + 1: 1} {
		files := rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "not contains", value = "panic(" }]`))
		files["src/big.go"] = strings.Repeat("x", size)

		code, out := project(t, files).run(t, "check")

		if want == 0 {
			expect(t, code, out, 0)
			continue
		}
		expect(t, code, out, 1)
		expectLine(t, out, "src/big.go: cannot read: larger than the file limit")
	}
}
