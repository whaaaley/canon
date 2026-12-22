package cli

import (
	"strings"
	"testing"
)

func TestClashesAcrossDomainsAndExclusions(t *testing.T) {
	const holds = `claims = [{ op = "contains", value = "package" }]`
	const lacks = `claims = [{ op = "not contains", value = "package" }]`
	const each = `claims = [{ op = "contains", value = "package", each = true }]`
	const patterns = "[patterns.main]\nregex = '\\Apackage main'\nhits = [\"package main\"]\nmisses = [\"x\"]\n[patterns.lib]\nregex = '\\Apackage lib'\nhits = [\"package lib\"]\nmisses = [\"x\"]\n"
	for _, c := range []struct {
		name  string
		rules []string
		want  string
	}{
		{"text on a forbidden path", []string{rule("Needs", `["src/*.go"]`, holds), rule("Bans", `["src/**"]`, "forbidden = true")}, `Conflict: "Needs" and "Bans" cannot both hold: "Needs" needs a path matching src/*.go, which "Bans" forbids`},
		{"a value on a forbidden path", []string{rule("Needs", `["docs/**", "src/a.go"]`, `rules = [{ key = "code.lines", op = "=", value = 1 }]`), rule("Bans", `["src/**"]`, "forbidden = true")}, `"Needs" needs a path matching src/a.go, which "Bans" forbids`},
		{"a forbidden path of the same kind", []string{rule("Needs", `["src/*.go"]`, `kind = "file"`, holds), rule("Bans", `["src/**"]`, `kind = "file"`, "forbidden = true")}, `"Needs" needs a path matching src/*.go`},
		{"no ban of another kind", []string{rule("Needs", `["src/**"]`, holds), rule("Bans", `["src/**"]`, `kind = "dir"`, "forbidden = true")}, ""},
		{"no ban that excludes the path", []string{rule("Needs", `["src/a.go"]`, holds), rule("Bans", `["src/**", "!src/a.go"]`, "forbidden = true")}, ""},
		{"no ban behind a gate", []string{rule("Needs", `["src/a.go"]`, holds), rule("Bans", `["src/**"]`, `if = ["nowhere"]`, "forbidden = true")}, ""},
		{"no rule that needs no path", []string{rule("Needs", `["src/**"]`, `absent = ["nowhere"]`), rule("Bans", `["src/**"]`, "forbidden = true")}, ""},

		{"text when both exclude the same paths", []string{rule("Needs", `["src/**", "!src/gen/**"]`, holds), rule("Bans", `["src/**", "!src/gen/**"]`, lacks)}, `Conflict: "Needs" and "Bans"`},
		{"text when the ban excludes less", []string{rule("Needs", `["src/**", "!src/gen/**"]`, holds), rule("Bans", `["src/**", "!src/gen/x/**"]`, lacks)}, `Conflict: "Needs" and "Bans"`},
		{"text when the ban excludes other paths", []string{rule("Needs", `["src/**"]`, holds), rule("Bans", `["**", "!docs/**"]`, lacks)}, `Conflict: "Needs" and "Bans"`},
		{"no text when the excluded paths could hold it", []string{rule("Needs", `["src/**"]`, holds), rule("Bans", `["src/**", "!src/gen/**"]`, lacks)}, ""},
		{"text in every file where a shared path is excluded by neither", []string{rule("Needs", `["src/*.go", "!src/z.go"]`, each), rule("Bans", `["src/a.go", "docs/**", "!docs/z/**"]`, lacks)}, `Conflict: "Needs" and "Bans"`},
		{"no text in every file where the shared path is excluded", []string{rule("Needs", `["src/*.go", "!src/a.go"]`, each), rule("Bans", `["src/a.go"]`, lacks)}, ""},

		{"a target the ban's exclusions cannot reach", []string{rule("Needs", `["src/a.go"]`, `exists = ["docs/a.md"]`), rule("Bans", `["docs/**", "!docs/keep/**"]`, "forbidden = true")}, `Conflict: "Needs" and "Bans" cannot both hold: "Needs" needs docs/a.md, which "Bans" forbids`},
		{"no target the ban excludes", []string{rule("Needs", `["src/a.go"]`, `exists = ["docs/keep/a.md"]`), rule("Bans", `["docs/**", "!docs/keep/**"]`, "forbidden = true")}, ""},

		{"no target of a rule that excludes its own paths", []string{rule("Needs", `["src/a.go", "!src/a.go"]`, `exists = ["docs/a.md"]`), rule("Bans", `["docs/**", "!docs/keep/**"]`, "forbidden = true")}, ""},
		{"a target of a rule that excludes some of its paths", []string{rule("Needs", `["src/*.go", "!src/a.go"]`, `exists = ["docs/a.md"]`), rule("Bans", `["docs/**"]`, "forbidden = true")}, `"Needs" needs docs/a.md, which "Bans" forbids`},
		{"a target of a rule that still governs a folder past its skip", []string{rule("Needs", `["src", "src/a.go"]`, `exists = ["docs/a.md"]`), rule("Bans", `["docs/**"]`, "forbidden = true"), skip("Needs", `["src/a.go"]`, "x")}, `"Needs" needs docs/a.md, which "Bans" forbids`},
		{"two texts one file cannot both hold, past an exclusion that misses it", []string{patterns, rule("One", `["src/a.go", "!docs/a.md"]`, `claims = [{ op = "matches", pattern = "main" }]`), rule("Two", `["src/a.go"]`, `claims = [{ op = "matches", pattern = "lib" }]`)}, `Conflict: "One" and "Two" cannot both hold on src/a.go`},
		{"no two texts when one rule excludes the only file", []string{patterns, rule("One", `["src/a.go"]`, `claims = [{ op = "matches", pattern = "main" }]`), rule("Two", `["src/a.go", "!src/a.go"]`, `claims = [{ op = "matches", pattern = "lib" }]`)}, ""},
		{"no target of a rule skipped everywhere", []string{rule("Needs", `["src/a.go"]`, `exists = ["docs/a.md"]`), rule("Bans", `["docs/**"]`, "forbidden = true"), skip("Needs", `["src/**"]`, "x")}, ""},
		{"text outside a skip", []string{rule("Needs", `["src/**"]`, holds), rule("Bans", `["src/**"]`, lacks), skip("Needs", `["src/a.go"]`, "x")}, `Conflict: "Needs" and "Bans"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, out := run(t, rulesWith(c.rules...), "check")
			if c.want == "" && strings.Contains(out, "Conflict: ") || !strings.Contains(out, c.want) {
				t.Fatalf("output %q, want %q", out, c.want)
			}
		})
	}

	t.Run("no project value of a rule skipped everywhere", func(t *testing.T) {
		files := rulesWith(rule("One", `["src/**"]`, `rules = [{ key = "db", op = "=", value = 1 }]`), rule("Two", `["src/**"]`, `rules = [{ key = "db", op = "=", value = 2 }]`), skip("Two", `["**"]`, "x"))
		files["canon.toml"] = strings.Replace(files["canon.toml"], "[keys]\n", "[keys]\ndb = { scope = \"project\" }\n", 1)
		if code, out := run(t, files, "check"); code != 0 {
			t.Fatalf("exit %d, output %q", code, out)
		}
	})

	t.Run("no path a shared rule may lack", func(t *testing.T) {
		files := shared(rule("Team", `["crates/**"]`, holds), rule("Bans", `["crates/**"]`, "forbidden = true"))
		if code, out := run(t, files, "check"); code != 0 {
			t.Fatalf("exit %d, output %q", code, out)
		}
	})
}
