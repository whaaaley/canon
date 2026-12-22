package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func shared(rules string, own ...string) map[string]string {
	return map[string]string{
		"canon.toml":   strings.Replace(header, "uses = []", `uses = ["team/go.toml"]`, 1) + strings.Join(own, ""),
		"team/go.toml": "version = 4\n" + rules,
		"src/a.go":     "package a\n",
	}
}

func TestUses(t *testing.T) {
	t.Run("a shared rule the project breaks is a problem naming its file", func(t *testing.T) {
		code, out := run(t, shared(rule("Team rule", `["src/**"]`, `claims = [{ op = "not contains", value = "package" }]`)), "check")
		if code != 1 || !strings.Contains(out, `"Team rule": not contains "package" is held by src/a.go`) || !strings.Contains(out, "why (team/go.toml):") {
			t.Fatalf("exit %d, output %q", code, out)
		}
	})

	t.Run("a shared rule clashing with the project's own is a problem", func(t *testing.T) {
		code, out := run(t, shared(
			rule("Team rule", `["src/**"]`, `claims = [{ op = "not contains", value = "package" }]`),
			rule("Own rule", `["src/a.go"]`, `claims = [{ op = "contains", value = "package a" }]`),
		), "check")
		if code != 1 || !strings.Contains(out, "Conflict: ") || !strings.Contains(out, `"Team rule" (team/go.toml):`) || !strings.Contains(out, `"Own rule" (canon.toml):`) {
			t.Fatalf("exit %d, output %q", code, out)
		}
	})

	t.Run("a shared rule or pattern the project has no use for is no problem", func(t *testing.T) {
		unused := "[patterns.word]\nregex = \"x+\"\nhits = [\"x\"]\nmisses = [\"y\"]\n" +
			rule("Team text", `["**/*.rs"]`, `claims = [{ op = "contains", value = "fn", each = true }]`) +
			rule("Team sync", `["**/*.rs"]`, `sync = [{ path = "Cargo.toml", source = '(a)', target = '(a)', relation = "equal" }]`) +
			rule("Team folders", `["crates/*"]`, "kind = \"dir\"\nexists = [\"Cargo.toml\"]")
		if code, out := run(t, shared(unused), "check"); code != 0 {
			t.Fatalf("exit %d, output %q", code, out)
		}
		own := map[string]string{"canon.toml": header + unused, "src/a.go": "package a\n"}
		if code, out := run(t, own, "check"); code != 1 || !strings.Contains(out, "matches no file") || !strings.Contains(out, "no claim uses it") {
			t.Fatalf("the project's own unused rules: exit %d, output %q", code, out)
		}
	})

	t.Run("a shared pattern's samples are still tested", func(t *testing.T) {
		code, out := run(t, shared("[patterns.word]\nregex = \"x+\"\nhits = [\"y\"]\nmisses = [\"z\"]\n"), "check")
		if code != 1 || !strings.Contains(out, `patterns.word: regex does not match its hits sample "y"`) {
			t.Fatalf("exit %d, output %q", code, out)
		}
	})

	t.Run("uncovered leaves out shared rules files", func(t *testing.T) {
		code, out := run(t, shared(rule("Team rule", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`)), "uncovered")
		if code != 0 || !strings.HasPrefix(out, "0 files no rule governs\n") {
			t.Fatalf("exit %d, output %q", code, out)
		}
	})

	t.Run("uncovered leaves out a shared rules file whose name differs only in case", func(t *testing.T) {
		files := shared(rule("Team rule", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`))
		files["canon.toml"] = strings.Replace(files["canon.toml"], "team/go.toml", "team/GO.toml", 1)
		at := project(t, files)
		upper := filepath.Join(at.root, "team", "GO.toml")
		if _, err := os.Stat(upper); err != nil {
			if err := os.Link(filepath.Join(at.root, "team", "go.toml"), upper); err != nil {
				t.Fatal(err)
			}
		}

		if code, out := at.run(t, "uncovered"); code != 0 || !strings.HasPrefix(out, "0 files no rule governs\n") {
			t.Fatalf("the same file: exit %d, output %q", code, out)
		}
	})

	t.Run("uncovered lists another file whose name differs only in case", func(t *testing.T) {
		files := shared(rule("Team rule", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`))
		at := project(t, files)
		upper := filepath.Join(at.root, "team", "GO.toml")
		if _, err := os.Stat(upper); err == nil {
			t.Skip("this volume ignores case, so there is no second file")
		}
		if err := os.WriteFile(upper, nil, 0o644); err != nil {
			t.Fatal(err)
		}

		if code, out := at.run(t, "uncovered"); code != 0 || !strings.HasPrefix(out, "team/GO.toml\n1 file no rule governs\n") {
			t.Fatalf("exit %d, output %q", code, out)
		}
	})
}
