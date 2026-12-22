package cli

import (
	"strings"
	"testing"
)

func skip(title, paths, why string) string {
	return "[[skip]]\nrule = \"" + title + "\"\npaths = " + paths + "\nwhy = \"" + why + "\"\n"
}

const bans = `claims = [{ op = "not contains", value = "package a" }]`

func TestSkipPaths(t *testing.T) {
	for _, c := range []struct {
		name  string
		rules []string
		code  int
		want  []string
	}{
		{"leaves a claim's rule out for the named paths", []string{rule("Rule one", `["src/**"]`, bans), skip("Rule one", `["src/a.go"]`, "old code")}, 0, nil},
		{"still checks the paths it does not name", []string{rule("Rule one", `["src/**"]`, `claims = [{ op = "not contains", value = "package" }]`), skip("Rule one", `["src/a.go"]`, "old code")}, 1, []string{`"Rule one": not contains "package" is held by src/b.go`}},
		{"leaves a forbidden path, a target and an only holder out", []string{
			rule("Banned", `["src/a.go"]`, "forbidden = true"), skip("Banned", `["src/a.go"]`, "x"),
			rule("Tested", `["src/{name}.go"]`, `exists = ["src/${name}_test.go"]`), skip("Tested", `["src/*.go"]`, "x"),
			rule("Holds", `["src/a.go"]`, `claims = [{ op = "contains", value = "zzz" }]`), skip("Holds", `["src/a.go"]`, "x"),
		}, 0, nil},
		{"leaves a synced target out without calling its pattern stale", []string{
			rule("Synced", `["src/a.go", "src/b.go"]`, `sync = [{ path = "src/b.go", source = '^package (\w+)$', target = '^package (\w+)$', relation = "equal" }]`), skip("Synced", `["src/a.go"]`, "x"),
		}, 0, nil},
		{"reports a skip whose only path the rule's gate leaves out already", []string{rule("Rule one", `["src/{name}.go"]`, `if = ["docs/${name}.md"]`, bans), skip("Rule one", `["src/a.go"]`, "x")}, 1, []string{
			`"Rule one": skip src/a.go matches no path the rule governs`,
		}},
		{"reports a skip that leaves nothing out", []string{rule("Rule one", `["src/**", "!src/b.go"]`, `claims = [{ op = "contains", value = "package" }]`), skip("Rule one", `["docs/**", "src/b.go"]`, "x")}, 1, []string{
			`"Rule one": skip docs/** matches no path the rule governs`, `"Rule one": skip src/b.go matches no path the rule governs`,
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, out := run(t, rulesWith(c.rules...), "check")
			if code != c.code {
				t.Fatalf("exit %d, want %d, output %q", code, c.code, out)
			}
			for _, want := range c.want {
				if !strings.Contains(out, want+"\n") {
					t.Errorf("output %q lacks %q", out, want)
				}
			}
		})
	}

	t.Run("settles a clash on the paths it names", func(t *testing.T) {
		clash := []string{rule("Rule one", `["src/a.go"]`, bans), rule("Rule two", `["src/a.go"]`, `claims = [{ op = "contains", value = "package a" }]`)}
		if code, out := run(t, rulesWith(clash...), "check"); code != 1 || !strings.Contains(out, "Conflict: ") {
			t.Fatalf("no clash without the skip: exit %d, output %q", code, out)
		}
		if code, out := run(t, rulesWith(append(clash, skip("Rule one", `["src/a.go"]`, "x"))...), "check"); code != 0 {
			t.Fatalf("exit %d, output %q", code, out)
		}
	})

	t.Run("leaves out a shared rule", func(t *testing.T) {
		files := shared(rule("Team rule", `["src/**"]`, bans), skip("Team rule", `["src/a.go"]`, "x"))
		if code, out := run(t, files, "check"); code != 0 {
			t.Fatalf("exit %d, output %q", code, out)
		}
	})

	t.Run("show prints the rule with its skip and why", func(t *testing.T) {
		code, out := run(t, rulesWith(rule("Rule one", `["src/**"]`, bans), skip("Rule one", `["src/a.go", "src/c.go"]`, "old code")), "show", "src/a.go")
		if code != 0 || !strings.HasPrefix(out, "\"Rule one\"\n") || !strings.Contains(out, "  skipped for src/a.go, src/c.go: old code\n") {
			t.Fatalf("exit %d, output %q", code, out)
		}
	})

	t.Run("uncovered lists a file whose only rule is skipped", func(t *testing.T) {
		_, out := run(t, rulesWith(rule("Rule one", `["**"]`, bans), skip("Rule one", `["src/a.go"]`, "x")), "uncovered")
		if !strings.HasPrefix(out, "src/a.go\n1 file no rule governs\n") {
			t.Fatalf("output %q", out)
		}
	})
}

func TestSkipForOneRun(t *testing.T) {
	word := "[patterns.word]\nregex = \"package a\"\nhits = [\"package a\"]\nmisses = [\"b\"]\n"
	files := rulesWith(word, rule("Rule one", `["src/**"]`, `claims = [{ op = "not matches", pattern = "word" }]`), rule("Rule two", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`))

	t.Run("leaves out each named rule and says so", func(t *testing.T) {
		code, out := run(t, files, "check", "--skip", "Rule one", "--skip", "Rule two")
		want := "left out for this run: \"Rule one\"\nleft out for this run: \"Rule two\"\nhint: no problems, with 2 rules left out\nnext: run canon check without --skip before calling the work done\n"
		if code != 0 || out != want {
			t.Fatalf("exit %d, output %q, want %q", code, out, want)
		}
	})

	t.Run("still reports the other rules' problems", func(t *testing.T) {
		code, out := run(t, files, "check", "--skip", "Rule two")
		if code != 1 || !strings.Contains(out, `"Rule one": not matches`) || !strings.Contains(out, "left out for this run: \"Rule two\"\n") {
			t.Fatalf("exit %d, output %q", code, out)
		}
	})

	t.Run("still tests a pattern another rule uses", func(t *testing.T) {
		both := rulesWith(strings.Replace(word, `misses = ["b"]`, `misses = ["package a"]`, 1), rule("Rule one", `["src/**"]`, `claims = [{ op = "matches", pattern = "word" }]`), rule("Rule two", `["src/a.go"]`, `claims = [{ op = "matches", pattern = "word" }]`))
		if code, out := run(t, both, "check", "--skip", "Rule one"); code != 1 || !strings.Contains(out, "patterns.word: regex matches its misses sample") {
			t.Fatalf("exit %d, output %q", code, out)
		}
	})

	t.Run("claims no rule left out when the rules cannot be checked", func(t *testing.T) {
		code, out := run(t, rulesWith(rule("Rule one", `["src/**"]`, "odd = 1", bans)), "check", "--skip", "Rule one")
		if code != 1 || !strings.Contains(out, "unknown key odd") || strings.Contains(out, "left out for this run") {
			t.Fatalf("exit %d, output %q", code, out)
		}
	})

	t.Run("refuses a title no rule has and a missing title", func(t *testing.T) {
		code, out := run(t, files, "check", "--skip", "Rule three")
		expect(t, code, out, 2, `canon: --skip "Rule three" names no rule`)
		for _, args := range [][]string{{"check", "--skip"}, {"check", "Rule one"}, {"check", "--only", "Rule one"}} {
			code, out := run(t, files, args...)
			expect(t, code, out, 2, "usage: canon check")
		}
	})
}
