package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/whaaaley/decide/src/testtree"
)

const header = `version = 2
unclaimed = []
ignore = []

[keys]
"code.layout" = { scope = "file" }
"code.lines" = { scope = "file" }
`

// Runs decide in a new folder holding the given files, after the user accepts the log as first written, returning its exit code and output.
func run(t *testing.T, files map[string]string, args ...string) (int, string) {
	t.Helper()
	at := project(t, files)
	if code, _ := at.run(t, "", "check"); code == 2 {
		for _, request := range at.requests(t) {
			at.run(t, "", "decide", request.id, "accept", "--key", request.key)
		}
	}
	return at.run(t, "", args...)
}

// Builds a log from the header and the given decision tables, beside the files they govern.
func logWith(decisions ...string) map[string]string {
	return map[string]string{
		"decisions.toml": header + strings.Join(decisions, "\n"),
		"src/a.go":       "package a\n",
		"src/b.go":       "package b\n",
		"README.md":      "# readme\n",
	}
}

// Writes one decision table with the given extra lines after its required fields.
func decision(id, files string, extra ...string) string {
	lines := []string{
		"[[decision]]",
		`id = "` + id + `"`,
		`title = "A decision"`,
		"files = " + files,
		`decided_by = "Dustin"`,
		"date = 2026-12-08",
	}
	lines = append(lines, extra...)
	return strings.Join(lines, "\n") + "\n"
}

// Checks the exit code, that each text appears, and that every run ends with a hint: line then a next: line and prints no don't: line.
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

// Fails unless one line of the output holds every part.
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

			code, out := project(t, map[string]string{}).run(t, "", arg)

			if code != 0 || out != block {
				t.Fatalf("exit %d, output differs from the README's Usage block:\n%s", code, out)
			}
		})
	}
}

func TestRefusals(t *testing.T) {
	t.Run("refuses an unknown command with the usage line", func(t *testing.T) {
		code, out := run(t, logWith(), "list")

		expect(t, code, out, 2, "usage: decide check | decide lint | decide decide <id> accept|reject --key <k>")
	})

	t.Run("refuses no command with the usage line", func(t *testing.T) {
		code, out := run(t, logWith())

		expect(t, code, out, 2, "usage: decide check | decide lint | decide decide <id> accept|reject --key <k>")
	})

	t.Run("refuses an extra argument with the usage line", func(t *testing.T) {
		code, out := run(t, logWith(), "check", "now")

		expect(t, code, out, 2, "usage: decide check | decide lint | decide decide <id> accept|reject --key <k>")
	})

	t.Run("refuses a folder with no decisions.toml", func(t *testing.T) {
		code, out := run(t, map[string]string{"a.txt": ""}, "check")

		expect(t, code, out, 2, "decide: decisions.toml not found")
	})

	t.Run("refuses a log whose version is not 2", func(t *testing.T) {
		files := logWith()
		files["decisions.toml"] = strings.Replace(files["decisions.toml"], "version = 2", "version = 3", 1)

		code, out := run(t, files, "check")

		expect(t, code, out, 2, "decide: decisions.toml has version 3, and this decide reads version 2")
	})

	t.Run("refuses a log whose version is not an integer", func(t *testing.T) {
		files := logWith()
		files["decisions.toml"] = strings.Replace(files["decisions.toml"], "version = 2", `version = "2"`, 1)

		code, out := run(t, files, "check")

		expect(t, code, out, 2, "and this decide reads version 2")
	})

	t.Run("refuses a log with no version", func(t *testing.T) {
		files := logWith()
		files["decisions.toml"] = strings.Replace(files["decisions.toml"], "version = 2\n", "", 1)

		code, out := run(t, files, "check")

		expect(t, code, out, 2, "and this decide reads version 2")
	})

}

func TestCheckPasses(t *testing.T) {
	t.Run("passes a consistent log", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`)), "check")

		expect(t, code, out, 0)
		expectLine(t, out, "0 active decisions have no claim:", "none")
	})
	t.Run("prints an undecided pair as a warning and still passes", func(t *testing.T) {
		wide := strings.Repeat("(a|b)", 24)
		files := logWith(
			decision("D-0001", `["src/c.txt"]`, `claims = [{ op = "matches", value = "(a|b)*a`+wide+`" }]`),
			decision("D-0002", `["src/c.txt"]`, `claims = [{ op = "not matches", value = "(a|b)*b`+wide+`" }]`),
		)
		files["src/c.txt"] = strings.Repeat("a", 25)

		code, out := run(t, files, "check")

		expect(t, code, out, 0)
		expectLine(t, out, "warning: D-0001 and D-0002 were not decided within the search limit")
	})
}

func TestCheckReads(t *testing.T) {
	t.Run("reports a governed file larger than the file limit without reading it", func(t *testing.T) {
		// The check runs in a child test process capped at 4 GiB, so reading the whole sparse terabyte fails that child alone.
		if os.Getenv("DECIDE_SPARSE_CHILD") == "" {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			child := exec.CommandContext(ctx, os.Args[0], "-test.run", "^TestCheckReads$/^reports_a_governed_file_larger")
			child.Env = append(os.Environ(), "DECIDE_SPARSE_CHILD=1")
			if out, err := child.CombinedOutput(); err != nil {
				t.Fatalf("the check in a memory-capped child failed: %v\n%s", err, out)
			}
			return
		}
		limit := syscall.Rlimit{Cur: 4 << 30, Max: 4 << 30}
		if err := syscall.Setrlimit(syscall.RLIMIT_AS, &limit); err != nil {
			t.Fatal(err)
		}
		files := logWith(decision("D-0001", `["src/**"]`, `claims = [{ op = "not contains", value = "panic(" }]`))
		files["src/big.txt"] = ""
		at := project(t, files)
		if err := os.Truncate(filepath.Join(at.root, "src/big.txt"), 1<<40); err != nil {
			t.Fatal(err)
		}
		if code, _ := at.run(t, "", "check"); code == 2 {
			for _, request := range at.requests(t) {
				at.run(t, "", "decide", request.id, "accept", "--key", request.key)
			}
		}

		code, out := at.run(t, "", "check")

		expect(t, code, out, 1)
		expectLine(t, out, "src/big.txt: cannot read: larger than the file limit")
	})

	t.Run("refuses a governed path whose folder is a symlink", func(t *testing.T) {
		root := testtree.With(t, map[string]string{"real/a.txt": "x"})
		if err := os.Symlink(filepath.Join(root, "real"), filepath.Join(root, "src")); err != nil {
			t.Fatal(err)
		}

		_, err := readGoverned(root, "src/a.txt", make([]byte, 32<<10))

		if err == nil {
			t.Fatal("read through a symlinked folder")
		}
	})

	t.Run("refuses a governed file replaced by a symlink", func(t *testing.T) {
		root := testtree.With(t, map[string]string{"secret.txt": "x"})
		if err := os.Symlink(filepath.Join(root, "secret.txt"), filepath.Join(root, "a.txt")); err != nil {
			t.Fatal(err)
		}

		_, err := readGoverned(root, "a.txt", make([]byte, 32<<10))

		if err == nil {
			t.Fatal("read through a symlink")
		}
	})

	t.Run("refuses a governed file replaced by a FIFO without waiting on it", func(t *testing.T) {
		root := testtree.With(t, map[string]string{})
		if err := syscall.Mkfifo(filepath.Join(root, "a.txt"), 0o600); err != nil {
			t.Fatal(err)
		}

		_, err := readGoverned(root, "a.txt", make([]byte, 32<<10))

		if err == nil || err.Error() != "not a regular file" {
			t.Fatalf("err = %v, want not a regular file", err)
		}
	})

	t.Run("keeps an unreadable file's problem on one line when its name holds a newline", func(t *testing.T) {
		files := logWith(decision("D-0001", `["src/**"]`, `claims = [{ op = "not contains", value = "panic(" }]`))
		files["src/a\nb.go"] = "x"
		at := project(t, files)
		if err := os.Chmod(filepath.Join(at.root, "src/a\nb.go"), 0); err != nil {
			t.Fatal(err)
		}
		if code, _ := at.run(t, "", "check"); code == 2 {
			for _, request := range at.requests(t) {
				at.run(t, "", "decide", request.id, "accept", "--key", request.key)
			}
		}

		code, out := at.run(t, "", "check")

		expect(t, code, out, 1)
		expectLine(t, out, `"src/a\nb.go": cannot read: permission denied`)
	})
}

func TestCheckSchema(t *testing.T) {
	t.Run("reports a file that is not valid TOML", func(t *testing.T) {
		files := logWith()
		files["decisions.toml"] = header + "[[decision]\n"

		code, out := run(t, files, "check")

		expect(t, code, out, 1, "line")
	})

	t.Run("reports an unknown key in a decision with its id", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`, `owner = "x"`)), "check")

		expect(t, code, out, 1, "D-0001", "owner")
	})

	t.Run("reports an unknown top-level key", func(t *testing.T) {
		files := logWith(decision("D-0001", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`))
		files["decisions.toml"] = "colour = \"red\"\n" + files["decisions.toml"]

		code, out := run(t, files, "check")

		expect(t, code, out, 1, "colour")
	})

	t.Run("reports a value of the wrong type", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `"src/**"`, `claims = [{ op = "contains", value = "package" }]`)), "check")

		expect(t, code, out, 1, "files")
	})

	t.Run("reports a missing required field with the decision's id", func(t *testing.T) {
		table := strings.Replace(decision("D-0001", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`), "title = \"A decision\"\n", "", 1)

		code, out := run(t, logWith(table), "check")

		expect(t, code, out, 1, "D-0001", "title")
	})

	t.Run("reports a missing top-level list", func(t *testing.T) {
		files := logWith(decision("D-0001", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`))
		files["decisions.toml"] = strings.Replace(files["decisions.toml"], "[keys]\n\"code.layout\" = { scope = \"file\" }\n\"code.lines\" = { scope = \"file\" }\n", "", 1)

		code, out := run(t, files, "check")

		expect(t, code, out, 1, "keys")
	})

	t.Run("reports a top-level list that is not an array of strings", func(t *testing.T) {
		files := logWith(decision("D-0001", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`))
		files["decisions.toml"] = strings.Replace(files["decisions.toml"], "ignore = []", "ignore = [1]", 1)

		code, out := run(t, files, "check")

		expect(t, code, out, 1, "ignore")
	})

	t.Run("reports an id that is not D- and four digits", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-12", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`)), "check")

		expect(t, code, out, 1, "D-12")
	})

	t.Run("reports an empty id", func(t *testing.T) {
		code, out := run(t, logWith(decision("", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`)), "check")

		expect(t, code, out, 1, `""`)
	})

	t.Run("reports an empty supersede link", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `supersedes = ""`, `claims = [{ op = "contains", value = "package" }]`)), "check")

		expect(t, code, out, 1, "D-0001", "supersedes")
	})

	t.Run("reports a decision that supersedes itself", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `supersedes = "D-0001"`, `superseded_by = "D-0001"`)), "check")

		expect(t, code, out, 1, "D-0001", "itself")
	})

	t.Run("prints the unclaimed count as unknown while the log has schema problems", func(t *testing.T) {
		files := logWith(decision("D-0001", `["src/**"]`))
		files["decisions.toml"] = "colour = \"red\"\n" + files["decisions.toml"]

		code, out := run(t, files, "check")

		expect(t, code, out, 1, "unknown until the problems above are fixed")
	})

	t.Run("reports two decisions with the same id", func(t *testing.T) {
		one := decision("D-0001", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`)

		code, out := run(t, logWith(one, one), "check")

		expect(t, code, out, 1, "D-0001")
	})

	t.Run("reports a pattern that does not compile", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `claims = [{ op = "matches", value = "(" }]`)), "check")

		expect(t, code, out, 1, "D-0001", "(")
	})
}

func TestCheckLists(t *testing.T) {
	t.Run("reports a setting key missing from keys", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `rules = [{ key = "code.colour", op = "=", value = "red" }]`)), "check")

		expect(t, code, out, 1, "D-0001", "code.colour")
	})

	t.Run("reports an active decision with no claim that unclaimed does not list", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`)), "check")

		expect(t, code, out, 1, "D-0001")
	})

	t.Run("passes a decision with no claim that unclaimed lists, counting only active unclaimed ones", func(t *testing.T) {
		unclaimedOne := decision("D-0001", `["src/**"]`)
		claimed := decision("D-0002", `["src/**"]`, `supersedes = "D-0003"`, `claims = [{ op = "contains", value = "package" }]`)
		superseded := decision("D-0003", `["src/**"]`, `superseded_by = "D-0002"`)
		files := logWith(unclaimedOne, claimed, superseded)
		files["decisions.toml"] = strings.Replace(files["decisions.toml"], "unclaimed = []", `unclaimed = ["D-0001"]`, 1)

		code, out := run(t, files, "check")

		expect(t, code, out, 0)
		expectLine(t, out, "1 active decisions have no claim:", "D-0001")
	})
}

func TestCheckGlobs(t *testing.T) {
	t.Run("reports a glob matching no file", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["docs/**"]`, `claims = [{ op = "contains", value = "x" }]`)), "check")

		expect(t, code, out, 1, "D-0001", "docs/**")
	})

	t.Run("reports a glob matching only ignored files", func(t *testing.T) {
		files := logWith(decision("D-0001", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`))
		files["decisions.toml"] = strings.Replace(files["decisions.toml"], "ignore = []", `ignore = ["src/**"]`, 1)

		code, out := run(t, files, "check")

		expect(t, code, out, 1, "D-0001", "src/**")
	})
}

func TestCheckSupersede(t *testing.T) {
	t.Run("passes a supersede link both decisions state", func(t *testing.T) {
		older := decision("D-0001", `["src/**"]`, `superseded_by = "D-0002"`, `rules = [{ key = "code.layout", op = "=", value = "one" }]`)
		newer := decision("D-0002", `["src/**"]`, `supersedes = "D-0001"`, `rules = [{ key = "code.layout", op = "=", value = "split" }]`)

		code, out := run(t, logWith(older, newer), "check")

		expect(t, code, out, 0)
	})

	t.Run("reports a supersedes link the named decision does not answer", func(t *testing.T) {
		older := decision("D-0001", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`)
		newer := decision("D-0002", `["src/**"]`, `supersedes = "D-0001"`, `claims = [{ op = "contains", value = "package" }]`)

		code, out := run(t, logWith(older, newer), "check")

		expect(t, code, out, 1, "D-0002", "D-0001")
	})

	t.Run("reports a superseded_by link naming no decision", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `superseded_by = "D-0099"`, `claims = [{ op = "contains", value = "package" }]`)), "check")

		expect(t, code, out, 1, "D-0001", "D-0099")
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
		{"reports a pattern claimed matched and not matched", `claims = [{ op = "matches", value = "^package" }]`, `claims = [{ op = "not matches", value = "^package" }]`, true},
		{"reports >= one above <= past float precision", `rules = [{ key = "code.lines", op = "<=", value = 9007199254740992 }]`, `rules = [{ key = "code.lines", op = ">=", value = 9007199254740993 }]`, true},
		{"reports an integer >= one above a float <= past float precision", `rules = [{ key = "code.lines", op = "<=", value = 9007199254740992.0 }]`, `rules = [{ key = "code.lines", op = ">=", value = 9007199254740993 }]`, true},
		{"passes contains and not contains of different text", `claims = [{ op = "contains", value = "package" }]`, `claims = [{ op = "not contains", value = "panic(" }]`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out := run(t, logWith(decision("D-0001", `["src/**"]`, c.claimA), decision("D-0002", `["src/*.go"]`, c.claimB)), "check")

			if !c.conflict {
				expect(t, code, out, 0)
				return
			}
			expect(t, code, out, 1)
			expectLine(t, out, "D-0001", "D-0002", "src/a.go", "src/b.go")
		})
	}

	t.Run("reports text and number rules on one key as a type problem", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `rules = [{ key = "code.layout", op = "=", value = 1 }]`), decision("D-0002", `["src/*.go"]`, `rules = [{ key = "code.layout", op = "=", value = "1" }]`)), "check")

		expect(t, code, out, 1, "code.layout: rules mix text and number values")
	})

	t.Run("passes clashing claims on decisions sharing no file", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `rules = [{ key = "code.layout", op = "=", value = "one" }]`), decision("D-0002", `["README.md"]`, `rules = [{ key = "code.layout", op = "=", value = "split" }]`)), "check")

		expect(t, code, out, 0)
	})

	t.Run("passes opposing text claims on decisions sharing no file", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`), decision("D-0002", `["README.md"]`, `claims = [{ op = "not contains", value = "package" }]`)), "check")

		expect(t, code, out, 0)
	})

	t.Run("passes opposing pattern claims on decisions sharing no file", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["src/**"]`, `claims = [{ op = "matches", value = "^package" }]`), decision("D-0002", `["README.md"]`, `claims = [{ op = "not matches", value = "^package" }]`)), "check")

		expect(t, code, out, 0)
	})

	t.Run("passes clashing claims when one decision is superseded", func(t *testing.T) {
		older := decision("D-0001", `["src/**"]`, `superseded_by = "D-0002"`, `claims = [{ op = "not contains", value = "package" }]`)
		newer := decision("D-0002", `["src/**"]`, `supersedes = "D-0001"`, `claims = [{ op = "contains", value = "package" }]`)

		code, out := run(t, logWith(older, newer), "check")

		expect(t, code, out, 0)
	})
}

func TestCheckFailureGuidance(t *testing.T) {
	t.Run("ends a failed check with a next line telling to fix each problem", func(t *testing.T) {
		code, out := run(t, logWith(decision("D-0001", `["docs/**"]`, `claims = [{ op = "contains", value = "x" }]`)), "check")

		expect(t, code, out, 1)
		expectLine(t, out, "next: ", "fix each problem")
	})
}

func TestLint(t *testing.T) {
	t.Run("passes a consistent log nobody accepted, writing no state", func(t *testing.T) {
		at := project(t, logWith(decision("D-0001", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`)))

		code, out := at.run(t, "", "lint")

		expect(t, code, out, 0, "hint: the log is consistent, but lint skips the seal, so only decide check confirms the user accepted this log")
		expectLine(t, out, "0 active decisions have no claim:", "none")
		entries, err := os.ReadDir(at.state)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("lint wrote %d entries into the state folder", len(entries))
		}
	})

	t.Run("reports a broken claim as check does", func(t *testing.T) {
		at := project(t, logWith(decision("D-0001", `["src/**"]`, `claims = [{ op = "not contains", value = "package" }]`)))

		code, out := at.run(t, "", "lint")

		expect(t, code, out, 1, "hint: the log has 1 problems, and lint skips the seal", "next: fix each problem printed above, then run decide lint again")
		expectLine(t, out, "D-0001:", "not contains", "src/a.go")
	})

	t.Run("passes a log changed after the user accepted it, filing no request", func(t *testing.T) {
		at := pinnedProject(t, decision("D-0001", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`))
		at.edit(t, `title = "A decision"`, `title = "A changed decision"`)

		code, out := at.run(t, "", "lint")

		expect(t, code, out, 0)
		if pending := at.requests(t); len(pending) != 0 {
			t.Fatalf("lint filed %d requests", len(pending))
		}
		checkCode, checkOut := at.run(t, "", "check")
		expect(t, checkCode, checkOut, 2, "decisions.toml: decision D-0001 changed outside decide")
	})

	t.Run("refuses an extra argument with the usage line", func(t *testing.T) {
		code, out := project(t, logWith()).run(t, "", "lint", "now")

		expect(t, code, out, 2, "usage: decide check | decide lint | decide decide <id> accept|reject --key <k>")
	})

	t.Run("refuses a folder with no decisions.toml", func(t *testing.T) {
		code, out := project(t, map[string]string{"a.txt": ""}).run(t, "", "lint")

		expect(t, code, out, 2, "decide: decisions.toml not found")
	})
}
