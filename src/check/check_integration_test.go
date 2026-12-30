package check

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/whaaaley/canon/src/engine/path"
	"github.com/whaaaley/canon/src/engine/text"
	"github.com/whaaaley/canon/src/engine/value"
	"github.com/whaaaley/canon/src/rules"
	"github.com/whaaaley/canon/src/testtree"
)

func rule(key string, op value.Op, val any) rules.ValueRule {
	return rules.ValueRule{Key: key, Op: op, Value: val}
}

var none = ReadFunc(func(string) ([]byte, error) {
	return nil, errors.New("no such file")
}).Open

func holding(contents map[string]string) func() (Reader, error) {
	return ReadFunc(func(path string) ([]byte, error) {
		text, ok := contents[path]
		if !ok {
			return nil, errors.New("no such file")
		}
		return []byte(text), nil
	}).Open
}

func fileKey(values ...any) rules.Key {
	return rules.Key{Scope: "file", Values: values}
}

type fileCase struct {
	name  string
	file  rules.File
	names []string
	read  func() (Reader, error)
	want  []string
}

func noFolder(string) (bool, error) { return false, nil }

func checkFiles(t *testing.T, cases []fileCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			problems, _, _ := Run(c.file, c.names, nil, noFolder, c.read)
			same(t, problems, c.want...)
		})
	}
}

func TestRun(t *testing.T) {
	checkFiles(t, []fileCase{
		{"reports a required claim no text can escape the forbidden claim of", rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"a.go"}, Claims: []rules.Claim{{Op: "contains", Value: "foo"}}},
			{Name: "r2", Paths: []string{"a.go"}, Claims: []rules.Claim{{Op: "not matches", Value: "f.o"}}},
		}}, []string{"a.go"}, holding(map[string]string{"a.go": "foo"}), []string{
			`Conflict: r1 and r2 cannot both hold on a.go: r1 contains "foo" requires "foo", which r2 not matches "f.o" forbids`,
			`r2: not matches "f.o" is held by a.go`,
		}},
		{"reports a conflict when two of the required claim's globs lie inside the forbidden rule's", rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"src/*.go", "src/a.go"}, Claims: []rules.Claim{{Op: "contains", Value: "foo"}}},
			{Name: "r2", Paths: []string{"src/**"}, Claims: []rules.Claim{{Op: "not contains", Value: "foo"}}},
		}}, []string{"src/a.go"}, holding(map[string]string{"src/a.go": "foo"}), []string{
			`Conflict: r1 and r2 cannot both hold on src/a.go: r1 contains "foo" requires "foo", which r2 not contains "foo" forbids`,
			`r2: not contains "foo" is held by src/a.go`,
		}},
		{"passes when the required rule's globs reach past the forbidden rule's even if only the shared file exists", rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"*.go", "a.go"}, Claims: []rules.Claim{{Op: "contains", Value: "foo"}}},
			{Name: "r2", Paths: []string{"a.go"}, Claims: []rules.Claim{{Op: "not contains", Value: "foo"}}},
		}}, []string{"a.go"}, holding(map[string]string{"a.go": "bar"}), []string{
			`r1: contains "foo" is held by no governed file`,
		}},
		{"reports a text clash by glob containment even when no matching file exists", rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"src/*.go"}, Claims: []rules.Claim{{Op: "contains", Value: "foo"}}},
			{Name: "r2", Paths: []string{"src/**"}, Claims: []rules.Claim{{Op: "not contains", Value: "foo"}}},
		}}, []string{"src/readme.md"}, holding(map[string]string{"src/readme.md": ""}), []string{
			`r1: src/*.go matches no file`,
			`Conflict: r1 and r2 cannot both hold on src/*.go: r1 contains "foo" requires "foo", which r2 not contains "foo" forbids`,
			`r1: contains "foo" is held by no governed file`,
		}},
		{"passes a required claim with a text the forbidden claim allows", rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"a.go"}, Claims: []rules.Claim{{Op: "contains", Value: "foo"}}},
			{Name: "r2", Paths: []string{"a.go"}, Claims: []rules.Claim{{Op: "not contains", Value: "bar"}}},
		}}, []string{"a.go"}, holding(map[string]string{"a.go": "foo"}), nil},
		{"passes a required claim whose files reach past the forbidden claim's", rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"*.txt"}, Claims: []rules.Claim{{Op: "contains", Value: "foo"}}},
			{Name: "r2", Paths: []string{"a.txt"}, Claims: []rules.Claim{{Op: "not contains", Value: "foo"}}},
		}}, []string{"a.txt", "b.txt"}, holding(map[string]string{"a.txt": "", "b.txt": "foo"}), nil},
		{"reports a required pattern no text matches on its own", rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"a.go"}, Claims: []rules.Claim{{Op: "matches", Value: "^a^"}}},
			{Name: "r2", Paths: []string{"a.go"}, Claims: []rules.Claim{{Op: "not contains", Value: "b"}}},
		}}, []string{"a.go"}, holding(map[string]string{"a.go": "a"}), []string{`r1: matches "^a^" can hold on no file`, `r1: matches "^a^" is held by no governed file`}},
		{"reports a required claim no governed file holds", rules.File{Rules: []rules.Rule{{Name: "r1", Paths: []string{"*.go"}, Claims: []rules.Claim{{Op: "contains", Value: "canon check"}}}}}, []string{"a.go", "b.go"}, holding(map[string]string{"a.go": "x", "b.go": "y"}), []string{`r1: contains "canon check" is held by no governed file`}},
		{"passes a required claim one governed file holds", rules.File{Rules: []rules.Rule{{Name: "r1", Paths: []string{"*.go"}, Claims: []rules.Claim{{Op: "matches", Value: "^run$"}}}}}, []string{"a.go", "b.go"}, holding(map[string]string{"a.go": "x", "b.go": "go\nrun\n"}), nil},
		{"reports a forbidden claim naming every governed file holding it", rules.File{Rules: []rules.Rule{{Name: "r1", Paths: []string{"*.go"}, Claims: []rules.Claim{{Op: "not contains", Value: `"blue"`}}}}}, []string{"a.go", "b.go", "c.go"}, holding(map[string]string{"a.go": `x := "blue"`, "b.go": "red", "c.go": `"blue"`}), []string{`r1: not contains "\"blue\"" is held by a.go, c.go`}},
		{"passes a forbidden claim no governed file holds", rules.File{Rules: []rules.Rule{{Name: "r1", Paths: []string{"*.go", "!b.go"}, Claims: []rules.Claim{{Op: "not contains", Value: "panic("}}}}}, []string{"a.go", "b.go"}, holding(map[string]string{"a.go": "ok", "b.go": "panic("}), nil},
	})

	t.Run("warns of a pair the search leaves undecided without counting it", func(t *testing.T) {
		wide := strings.Repeat("(a|b)", 24)
		file := rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"a.go"}, Claims: []rules.Claim{{Op: "matches", Value: "(a|b)*a" + wide}}},
			{Name: "r2", Paths: []string{"a.go"}, Claims: []rules.Claim{{Op: "not matches", Value: "(a|b)*b" + wide}}},
		}}

		problems, warnings, _ := Run(file, []string{"a.go"}, nil, noFolder, holding(map[string]string{"a.go": "a" + strings.Repeat("a", 24)}))

		if want := []string{"warning: r1 and r2 were not decided within the search limit"}; len(problems) != 0 || !slices.Equal(warnings, want) {
			t.Fatalf("problems %v and warnings %v, want none and %v", problems, warnings, want)
		}
	})

	for _, c := range []struct {
		name, paths, path string
		files             map[string]string
		want              string
	}{
		{"quotes a path holding a newline so its problem stays on one line", "*.go", "a\nb.go", map[string]string{"a\nb.go": "x"}, `r1: not contains "x" is held by "a\nb.go"`},
		{"quotes a path holding a line separator so its problem stays on one line", "*.go", "a\u2028b.go", map[string]string{"a\u2028b.go": "x"}, `r1: not contains "x" is held by "a\u2028b.go"`},
		{"quotes an unreadable path holding a newline so its problem stays on one line", "*.go", "a\nb.go", map[string]string{}, `"a\nb.go": cannot read: no such file`},
		{"reports a governed file it cannot read", "a.go", "a.go", map[string]string{}, "a.go: cannot read: no such file"},
	} {
		t.Run(c.name, func(t *testing.T) {
			file := rules.File{Rules: []rules.Rule{{Name: "r1", Paths: []string{c.paths}, Claims: []rules.Claim{{Op: "not contains", Value: "x"}}}}}

			problems, _, _ := Run(file, []string{c.path}, nil, noFolder, holding(c.files))

			if want := []string{c.want}; !slices.Equal(problems, want) {
				t.Fatalf("problems = %v, want %v", problems, want)
			}
		})
	}
}

func TestRules(t *testing.T) {
	checkFiles(t, []fileCase{
		{"reports three rules that conflict only together on a key with values", rules.File{Keys: map[string]rules.Key{"db.engine": fileKey("sqlite", "postgres", "mysql")}, Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"a.go"}, Values: []rules.ValueRule{rule("db.engine", "!=", "sqlite")}},
			{Name: "r2", Paths: []string{"a.go"}, Values: []rules.ValueRule{rule("db.engine", "!=", "postgres")}},
			{Name: "r3", Paths: []string{"a.go"}, Values: []rules.ValueRule{rule("db.engine", "!=", "mysql")}},
		}}, []string{"a.go"}, none, []string{`Conflict: r1, r2 and r3 cannot all hold for db.engine on a.go: r1 allows != "sqlite", r2 allows != "postgres", r3 allows != "mysql"`}},
		{"passes != rules that leave one value of the key's values", rules.File{Keys: map[string]rules.Key{"db.engine": fileKey("sqlite", "postgres", "mysql")}, Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"a.go"}, Values: []rules.ValueRule{rule("db.engine", "!=", "sqlite")}},
			{Name: "r2", Paths: []string{"a.go"}, Values: []rules.ValueRule{rule("db.engine", "!=", "postgres")}},
		}}, []string{"a.go"}, none, nil},
		{"reports one rule whose own value rules on a key clash", rules.File{Keys: map[string]rules.Key{"k": fileKey()}, Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"a.go"}, Values: []rules.ValueRule{rule("k", ">=", int64(80)), rule("k", "<=", int64(50))}},
		}}, []string{"a.go"}, none, []string{"Conflict: r1 cannot hold for k on a.go: r1 allows >= 80 and <= 50"}},
		{"compares a rule's later value rule against another rule", rules.File{Keys: map[string]rules.Key{"k": fileKey(), "j": fileKey()}, Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"a.go"}, Values: []rules.ValueRule{rule("j", "=", "x"), rule("k", ">=", int64(80))}},
			{Name: "r2", Paths: []string{"a.go"}, Values: []rules.ValueRule{rule("k", "<=", int64(50))}},
		}}, []string{"a.go"}, none, []string{"Conflict: r1 and r2 cannot both hold for k on a.go: r1 allows >= 80, r2 allows <= 50"}},
		{"compares a file key only where files overlap", rules.File{Keys: map[string]rules.Key{"k": fileKey()}, Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"src/api/**"}, Values: []rules.ValueRule{rule("k", ">=", int64(90))}},
			{Name: "r2", Paths: []string{"src/legacy/**"}, Values: []rules.ValueRule{rule("k", "<=", int64(50))}},
		}}, []string{"src/api/a.go", "src/legacy/b.go"}, none, nil},
		{"compares a project key across files that do not overlap", rules.File{Keys: map[string]rules.Key{"db.engine": {Scope: "project"}}, Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"wrangler.toml"}, Values: []rules.ValueRule{rule("db.engine", "=", "sqlite")}},
			{Name: "r2", Paths: []string{"src/db.go"}, Values: []rules.ValueRule{rule("db.engine", "=", "postgres")}},
		}}, []string{"wrangler.toml", "src/db.go"}, none, []string{`Conflict: r1 and r2 cannot both hold for db.engine across the project: r1 allows = "sqlite", r2 allows = "postgres"`}},
		{"leaves out the paths ! matches", rules.File{Keys: map[string]rules.Key{"k": fileKey()}, Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"src/**", "!src/legacy/**"}, Values: []rules.ValueRule{rule("k", ">=", int64(80))}},
			{Name: "r2", Paths: []string{"src/legacy/**"}, Values: []rules.ValueRule{rule("k", "<=", int64(50))}},
		}}, []string{"src/a.go", "src/legacy/b.go"}, none, nil},
		{"merges files sharing one conflicting group onto one line", rules.File{Keys: map[string]rules.Key{"k": fileKey()}, Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"src/**"}, Values: []rules.ValueRule{rule("k", ">=", int64(80))}},
			{Name: "r2", Paths: []string{"src/legacy/**"}, Values: []rules.ValueRule{rule("k", "<=", int64(50))}},
		}}, []string{"src/a.go", "src/legacy/old.go", "src/legacy/report.go"}, none, []string{"Conflict: r1 and r2 cannot both hold for k on src/legacy/old.go, src/legacy/report.go: r1 allows >= 80, r2 allows <= 50"}},
		{"reports a rule whose key is not in keys", rules.File{Keys: map[string]rules.Key{}, Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"a.go"}, Values: []rules.ValueRule{rule("db.engin", "=", "sqlite")}},
		}}, []string{"a.go"}, none, []string{"r1: rule key db.engin is not in keys"}},
		{"reports a rule value outside the key's values", rules.File{Keys: map[string]rules.Key{"db.engine": fileKey("sqlite", "postgres")}, Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"a.go"}, Values: []rules.ValueRule{rule("db.engine", "=", "sqlit")}},
		}}, []string{"a.go"}, none, []string{`r1: rule db.engine value "sqlit" is not in the key's values`}},
		{"reports a bound outside the key's values", rules.File{Keys: map[string]rules.Key{"k": fileKey(int64(1), int64(2))}, Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"a.go"}, Values: []rules.ValueRule{rule("k", "<=", int64(3))}},
		}}, []string{"a.go"}, none, []string{"r1: rule k value 3 is not in the key's values"}},
		{"reports a not in list that excludes both bools", rules.File{Keys: map[string]rules.Key{"k": fileKey()}, Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"a.go"}, Values: []rules.ValueRule{rule("k", "not in", []any{true, false})}},
		}}, []string{"a.go"}, none, []string{"Conflict: r1 cannot hold for k on a.go: r1 allows not in [true, false]"}},
		{"reports a text value against a number rule on one key as a type problem", rules.File{Keys: map[string]rules.Key{"k": fileKey()}, Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"a.go"}, Values: []rules.ValueRule{rule("k", "=", "eighty")}},
			{Name: "r2", Paths: []string{"a.go"}, Values: []rules.ValueRule{rule("k", ">=", int64(80))}},
		}}, []string{"a.go"}, none, []string{"k: rules mix text and number values"}},
	})
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func TestFixtures(t *testing.T) {
	cases, err := filepath.Glob(filepath.FromSlash("../../fixtures/path/*/rules.toml"))
	if err != nil || len(cases) < 11 {
		t.Fatalf("got %d fixtures (err %v), want at least 11", len(cases), err)
	}
	for _, rulesFile := range cases {
		dir := filepath.Dir(rulesFile)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			raw, err := os.ReadFile(rulesFile)
			if err != nil {
				t.Fatal(err)
			}
			passFiles := readLines(t, filepath.Join(dir, "pass.txt"))
			passTree := map[string]string{"canon.toml": string(raw)}
			for _, f := range passFiles {
				passTree[f] = ""
			}
			passDir := testtree.With(t, passTree)
			file, loadProblems, err := rules.Load(passDir)
			if err != nil || len(loadProblems) != 0 {
				t.Fatalf("pass load err %v, problems %v", err, loadProblems)
			}
			passGot, _, _ := Run(file, passFiles, nil, noFolder, none)
			if len(passGot) != 0 {
				t.Fatalf("passing tree reports %v, want none", passGot)
			}

			brokenFiles := readLines(t, filepath.Join(dir, "broken.txt"))
			brokenGot, _, _ := Run(file, brokenFiles, nil, noFolder, none)
			if want := readLines(t, filepath.Join(dir, "want.txt")); !slices.Equal(brokenGot, want) {
				t.Fatalf("breaking tree reports %v, want %v", brokenGot, want)
			}
		})
	}
}

func TestPathChecks(t *testing.T) {
	checkFiles(t, []fileCase{
		{"passes a folder exists target when a file sits under it", rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"src/{name}"}, Kind: "dir", Exists: []string{"src/${name}/tests"}},
		}}, []string{"src/ui/card.ts", "src/ui/tests/card.test.ts"}, none, nil},
		{"never reports forbidden or absent rules as stale when matching nothing", rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"src/**/*.js"}, Forbidden: true},
			{Name: "r2", Paths: []string{"src/{name}"}, Kind: "dir", Absent: []string{"src/${name}/migrations"}},
		}}, []string{"src/a/main.ts"}, none, nil},
		{"reports matches no folder when a kind = dir rule matches nothing", rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"packages/{name}"}, Kind: "dir", Exists: []string{"packages/${name}/README.md"}},
		}}, []string{"src/a.go"}, none, []string{"r1: packages/{name} matches no folder"}},
		{"reports a tree-level file key clash on directories for kind dir rules", rules.File{
			Keys: map[string]rules.Key{"k": fileKey()},
			Rules: []rules.Rule{
				{Name: "r1", Paths: []string{"src/*", "!src/legacy"}, Kind: "dir", Values: []rules.ValueRule{rule("k", ">=", int64(80))}},
				{Name: "r2", Paths: []string{"src/api"}, Kind: "dir", Values: []rules.ValueRule{rule("k", "<=", int64(50))}},
			},
		}, []string{"src/api/a.go", "src/legacy/b.go"}, none, []string{"Conflict: r1 and r2 cannot both hold for k on src/api: r1 allows >= 80, r2 allows <= 50"}},
		{"passes a tree-level file key check on directories when ! removes the overlapping folder", rules.File{
			Keys: map[string]rules.Key{"k": fileKey()},
			Rules: []rules.Rule{
				{Name: "r1", Paths: []string{"src/*", "!src/legacy"}, Kind: "dir", Values: []rules.ValueRule{rule("k", ">=", int64(80))}},
				{Name: "r2", Paths: []string{"src/legacy"}, Kind: "dir", Values: []rules.ValueRule{rule("k", "<=", int64(50))}},
			},
		}, []string{"src/api/a.go", "src/legacy/b.go"}, none, nil},
		{"reports a gated file key clash on directories when the gate passes", rules.File{
			Keys: map[string]rules.Key{"k": fileKey()},
			Rules: []rules.Rule{
				{Name: "r1", Paths: []string{"src/{name}"}, Kind: "dir", If: []string{"src/${name}/schema.ts"}, Values: []rules.ValueRule{rule("k", ">=", int64(80))}},
				{Name: "r2", Paths: []string{"src/{name}"}, Kind: "dir", Values: []rules.ValueRule{rule("k", "<=", int64(50))}},
			},
		}, []string{"src/api/schema.ts"}, none, []string{"Conflict: r1 and r2 cannot both hold for k on src/api: r1 allows >= 80, r2 allows <= 50"}},
		{"deduplicates entries in all when a path appears as both file and directory", rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"src"}, Forbidden: true},
		}}, []string{"src", "src/a.go"}, none, []string{"r1: src is forbidden"}},
	})

	t.Run("gates claims and value rules with if and unless", func(t *testing.T) {
		file := rules.File{
			Keys: map[string]rules.Key{"k": fileKey()},
			Rules: []rules.Rule{
				{Name: "r1", Paths: []string{"src/{name}.ts"}, If: []string{"src/${name}.gate"}, Claims: []rules.Claim{{Op: "not contains", Value: "bad"}}},
				{Name: "r2", Paths: []string{"src/{name}.ts"}, Unless: []string{"src/${name}.skip"}, Values: []rules.ValueRule{rule("k", "=", int64(1))}},
				{Name: "r3", Paths: []string{"src/a.ts"}, Values: []rules.ValueRule{rule("k", "=", int64(2))}},
			},
		}

		passProblems, _, _ := Run(file, []string{"src/a.ts", "src/a.skip"}, nil, noFolder, holding(map[string]string{"src/a.ts": "bad", "src/a.skip": ""}))
		if len(passProblems) != 0 {
			t.Fatalf("gated off passProblems = %v, want none", passProblems)
		}

		failProblems, _, _ := Run(file, []string{"src/a.ts", "src/a.gate"}, nil, noFolder, holding(map[string]string{"src/a.ts": "bad", "src/a.gate": ""}))
		if len(failProblems) != 2 {
			t.Fatalf("gated on failProblems = %v, want 2 problems", failProblems)
		}
	})

	for _, c := range []struct {
		name          string
		rule          rules.Rule
		idle, applied []string
	}{
		{
			"applies a rule only when every if target exists",
			rules.Rule{Name: "r1", Paths: []string{"src/{name}.ts"}, If: []string{"src/${name}.a", "src/${name}.b"}, Exists: []string{"src/${name}.test.ts"}},
			[]string{"src/x.ts", "src/x.a"}, []string{"src/x.ts", "src/x.a", "src/x.b"},
		},
		{
			"applies a rule only when no unless target exists",
			rules.Rule{Name: "r1", Paths: []string{"src/{name}.ts"}, Unless: []string{"src/${name}.a", "src/${name}.b"}, Exists: []string{"src/${name}.test.ts"}},
			[]string{"src/x.ts", "src/x.b"}, []string{"src/x.ts"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			file := rules.File{Rules: []rules.Rule{c.rule}}

			idle, _, _ := Run(file, c.idle, nil, noFolder, none)
			same(t, idle)

			applied, _, _ := Run(file, c.applied, nil, noFolder, none)
			same(t, applied, "r1: src/x.ts needs src/x.test.ts")
		})
	}

	t.Run("reports path clashes and ! warnings through Run", func(t *testing.T) {
		clash := rules.File{Rules: []rules.Rule{
			{Name: "r12", Paths: []string{"src/ui/card.tsx"}, Exists: []string{"src/ui/card.test.ts"}},
			{Name: "r20", Paths: []string{"src/ui/card.test.ts"}, Forbidden: true},
		}}
		problems, _, _ := Run(clash, []string{"src/ui/card.tsx", "src/ui/card.test.ts"}, nil, noFolder, none)
		if want := []string{
			"Conflict: r12 and r20 cannot both hold: r12 needs src/ui/card.test.ts, which r20 forbids",
			"r20: src/ui/card.test.ts is forbidden",
		}; !slices.Equal(problems, want) {
			t.Fatalf("clash problems = %v, want %v", problems, want)
		}

		warned := rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}},
			{Name: "r2", Paths: []string{"src/*.test.ts", "!src/keep.test.ts"}, Forbidden: true},
		}}
		warnProblems, warnings, _ := Run(warned, []string{"src/a.tsx", "src/a.test.ts"}, nil, noFolder, none)
		if len(warnProblems) != 1 || len(warnings) != 1 {
			t.Fatalf("warnProblems = %v, warnings = %v, want 1 problem and 1 warning", warnProblems, warnings)
		}
	})

	t.Run("tracks stale status per positive pattern when an earlier pattern covers a later one", func(t *testing.T) {
		matched := rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"src/**", "src/cli/**"}, Claims: []rules.Claim{{Op: "contains", Value: "ok"}}},
		}}
		if problems, _, _ := Run(matched, []string{"src/cli/a.go"}, nil, noFolder, holding(map[string]string{"src/cli/a.go": "ok"})); len(problems) != 0 {
			t.Fatalf("covered matching pattern problems = %v, want none", problems)
		}

		stale := rules.File{Rules: []rules.Rule{
			{Name: "r1", Paths: []string{"src/**", "src/missing/**"}, Claims: []rules.Claim{{Op: "contains", Value: "ok"}}},
		}}
		if problems, _, _ := Run(stale, []string{"src/cli/a.go"}, nil, noFolder, holding(map[string]string{"src/cli/a.go": "ok"})); !slices.Equal(problems, []string{"r1: src/missing/** matches no file"}) {
			t.Fatalf("covered stale pattern problems = %v, want stale problem", problems)
		}
	})

	t.Run("reports a pattern as stale when exclusions remove its every match", func(t *testing.T) {
		claims := []rules.Claim{{Op: "not contains", Value: "bad"}}
		for _, c := range []struct {
			rule rules.Rule
			want []string
		}{
			{rules.Rule{Paths: []string{"src/*.go", "!src/a.go"}, Claims: claims}, []string{"r1: src/*.go matches no file"}},
			{rules.Rule{Paths: []string{"src/*.go", "src/*.ts", "!src/a.go"}, Claims: claims}, []string{"r1: src/*.go matches no file"}},
			{rules.Rule{Paths: []string{"src/*", "!src/a.go"}, Claims: claims}, nil},
			{rules.Rule{Paths: []string{"s*", "!src"}, Kind: path.KindDir, Exists: []string{"src/b.ts"}}, []string{"r1: s* matches no folder"}},
		} {
			c.rule.Name = "r1"
			files := []string{"src/a.go", "src/b.ts"}
			if problems, _, _ := Run(rules.File{Rules: []rules.Rule{c.rule}}, files, nil, noFolder, holding(map[string]string{"src/a.go": "ok", "src/b.ts": "ok"})); !slices.Equal(problems, c.want) {
				t.Errorf("%v: problems = %v, want %v", c.rule.Paths, problems, c.want)
			}
		}
	})
}

func TestRunInParallel(t *testing.T) {
	file := rules.File{Rules: []rules.Rule{
		{Name: "no prints", Paths: []string{"src/**/*.go"}, Claims: []rules.Claim{{Op: "not matches", Value: `fmt\.Print(ln|f)?\(`}}},
		{Name: "no todo", Paths: []string{"src/**"}, Claims: []rules.Claim{{Op: "not matches", Value: `(?i)\btodo\b`}}},
		{Name: "package", Paths: []string{"src/**/*.go"}, Claims: []rules.Claim{{Op: "contains", Value: "package "}}},
	}}
	contents := map[string]string{}
	var paths []string
	for i := range 6000 {
		p := fmt.Sprintf("src/p%02d/f%04d.go", i%30, i)
		paths = append(paths, p)
		switch {
		case i%997 == 0:
			contents[p] = "package p\nfunc F() { fmt.Println(1) }\n"
		case i%1231 == 0:
			contents[p] = "package p\nvar note = \"ToDo later\"\n"
		case i == 4321:
		default:
			contents[p] = "package p\nvar x = 1\n"
		}
	}
	slices.Sort(paths)

	parallel, _, err := Run(file, paths, nil, noFolder, holding(contents))
	if err != nil {
		t.Fatal(err)
	}
	previous := runtime.GOMAXPROCS(1)
	serial, _, err := Run(file, paths, nil, noFolder, holding(contents))
	runtime.GOMAXPROCS(previous)
	if err != nil {
		t.Fatal(err)
	}
	if previous > 1 && !slices.Equal(parallel, serial) {
		t.Fatalf("parallel problems differ from serial:\n%v\n%v", parallel, serial)
	}
	if len(serial) != 3 {
		t.Fatalf("problems = %v, want the prints, the todos and the unreadable file", serial)
	}
}

func TestEachClaim(t *testing.T) {
	contents := map[string]string{
		"lib/guide/guide_test.go": "AllocsPerRun",
		"lib/pool/pool_test.go":   "AllocsPerRun",
		"lib/safe/safe_test.go":   "nothing",
	}
	paths := []string{"lib/guide/guide_test.go", "lib/pool/pool_test.go", "lib/safe/safe_test.go"}
	run := func(t *testing.T, rs ...rules.Rule) []string {
		t.Helper()
		problems, _, err := Run(rules.File{Rules: rs}, paths, nil, noFolder, holding(contents))
		if err != nil {
			t.Fatal(err)
		}
		return problems
	}

	t.Run("names each governed file that lacks the text", func(t *testing.T) {
		problems := run(t, rules.Rule{Name: "r", Paths: []string{"lib/*/*_test.go"}, Claims: []rules.Claim{{Op: "contains", Value: "AllocsPerRun", Each: true}}})
		want := []string{`r: each contains "AllocsPerRun" is not held by lib/safe/safe_test.go`}
		same(t, problems, want...)
	})

	for _, c := range []struct {
		name  string
		claim rules.Claim
	}{
		{"passes a plain required claim that one file holds", rules.Claim{Op: "contains", Value: "AllocsPerRun"}},
		{"holds a matches claim in each file", rules.Claim{Op: "matches", Value: `^\w+$`, Each: true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			same(t, run(t, rules.Rule{Name: "r", Paths: []string{"lib/*/*_test.go"}, Claims: []rules.Claim{c.claim}}))
		})
	}

	t.Run("clashes with a forbidding claim on paths that only overlap", func(t *testing.T) {
		problems := run(t,
			rules.Rule{Name: "each", Paths: []string{"lib/*/*_test.go"}, Claims: []rules.Claim{{Op: "contains", Value: "AllocsPerRun", Each: true}}},
			rules.Rule{Name: "pool", Paths: []string{"lib/pool/**"}, Claims: []rules.Claim{{Op: "not contains", Value: "Allocs"}}},
		)
		if len(problems) == 0 || !strings.HasPrefix(problems[0], "Conflict: each and pool cannot both hold") {
			t.Fatalf("problems = %v, want a conflict first", problems)
		}
	})

	for _, c := range []struct {
		name                string
		required, forbidden rules.Rule
	}{
		{
			"does not clash a plain required claim on paths that only overlap",
			rules.Rule{Name: "some", Paths: []string{"lib/*/*_test.go"}, Claims: []rules.Claim{{Op: "contains", Value: "AllocsPerRun"}}},
			rules.Rule{Name: "pool", Paths: []string{"lib/pool/**"}, Claims: []rules.Claim{{Op: "not contains", Value: "Allocs"}}},
		},
		{
			"does not clash on paths that do not overlap",
			rules.Rule{Name: "each", Paths: []string{"lib/*/*_test.go"}, Claims: []rules.Claim{{Op: "contains", Value: "AllocsPerRun", Each: true}}},
			rules.Rule{Name: "docs", Paths: []string{"docs/**"}, Claims: []rules.Claim{{Op: "not contains", Value: "Allocs"}}},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			problems := run(t, c.required, c.forbidden)
			for _, p := range problems {
				if strings.HasPrefix(p, "Conflict") {
					t.Fatalf("problems = %v, want no conflict", problems)
				}
			}
		})
	}
}

func TestBinaryFiles(t *testing.T) {
	last := "word " + strings.Repeat("a", 7994) + "\x00"
	late := strings.Repeat("a", 8000) + "\x00 word"
	contents := map[string]string{"art/a.png": "\x89PNG\x00 word", "art/b.txt": "word", "art/late.txt": late, "art/last.txt": last, "art/c.go": "package c\nfunc F( { panic(1)\x00\n"}
	for _, c := range []struct {
		name  string
		paths []string
		claim rules.Claim
		want  []string
	}{
		{"a forbidding pattern passes over it", []string{"art/a.png"}, rules.Claim{Op: "not matches", Value: "word"}, nil},
		{"a forbidding pattern still reads the text beside it", []string{"art/a.png", "art/b.txt"}, rules.Claim{Op: "not matches", Value: "word"}, []string{`r: not matches "word" is held by art/b.txt`}},
		{"a zero byte as the last of the first 8000 bytes makes it binary", []string{"art/last.txt"}, rules.Claim{Op: "not matches", Value: "word"}, nil},
		{"a zero byte after the first 8000 bytes leaves it text", []string{"art/late.txt"}, rules.Claim{Op: "not matches", Value: "word"}, []string{`r: not matches "word" is held by art/late.txt`}},
		{"a required pattern says it is binary", []string{"art/a.png"}, rules.Claim{Op: "matches", Value: "word"}, []string{`r: matches "word" is held by no governed file, and a file is binary: art/a.png`}},
		{"a required pattern one text file holds passes", []string{"art/a.png", "art/b.txt"}, rules.Claim{Op: "matches", Value: "word"}, nil},
		{"an each pattern says it is binary", []string{"art/a.png", "art/b.txt"}, rules.Claim{Op: "matches", Value: "word", Each: true}, []string{`r: each matches "word" reads only text, and a file is binary: art/a.png`}},
		{"an each pattern names the text file that lacks it too", []string{"art/a.png", "art/b.txt"}, rules.Claim{Op: "matches", Value: "other", Each: true}, []string{`r: each matches "other" is not held by art/b.txt`, `r: each matches "other" reads only text, and a file is binary: art/a.png`}},
		{"a forbidding code pattern neither reads nor parses it", []string{"art/c.go"}, codeClaim("not matches", "panic-call", "panic($$$A)"), nil},
		{"a required code pattern says it is binary", []string{"art/c.go"}, codeClaim("matches", "panic-call", "panic($$$A)"), []string{`r: matches panic-call ('panic($$$A)') is held by no governed file, and a file is binary: art/c.go`}},
		{"contains reads it", []string{"art/a.png"}, rules.Claim{Op: "contains", Value: "PNG"}, nil},
		{"not contains reads it", []string{"art/a.png"}, rules.Claim{Op: "not contains", Value: "PNG"}, []string{`r: not contains "PNG" is held by art/a.png`}},
	} {
		t.Run(c.name, func(t *testing.T) {
			problems, _, err := Run(rules.File{Rules: []rules.Rule{{Name: "r", Paths: []string{"art/*"}, Claims: []rules.Claim{c.claim}}}}, c.paths, nil, noFolder, holding(contents))
			if err != nil {
				t.Fatal(err)
			}
			same(t, problems, c.want...)
		})
	}
}

func TestAPatternAndALiteralOnOneBinaryFile(t *testing.T) {
	forbidden := rules.Rule{Name: "r", Paths: []string{"art/*"}, Claims: []rules.Claim{{Op: "not matches", Value: "word"}, {Op: "not contains", Value: "word"}}}
	problems, _, err := Run(rules.File{Rules: []rules.Rule{forbidden}}, []string{"art/a.png"}, nil, noFolder, holding(map[string]string{"art/a.png": "\x89PNG\x00 word"}))
	if err != nil {
		t.Fatal(err)
	}
	same(t, problems, `r: not contains "word" is held by art/a.png`)
}

func TestARequiredTextAndAForbiddenPatternClashOnABinaryFileToo(t *testing.T) {
	file := rules.File{Rules: []rules.Rule{
		{Name: "needs", Paths: []string{"art/*"}, Claims: []rules.Claim{{Op: "contains", Value: "word"}}},
		{Name: "forbids", Paths: []string{"art/*"}, Claims: []rules.Claim{{Op: "not matches", Value: "w.rd"}}},
	}}
	problems, _, err := Run(file, []string{"art/a.png"}, nil, noFolder, holding(map[string]string{"art/a.png": "\x89PNG\x00 word"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.HasPrefix(problems[0], "Conflict: needs and forbids cannot both hold on art/a.png") {
		t.Fatalf("got %q, want the one clash", problems)
	}
}

func TestRequiredPairs(t *testing.T) {
	claim := func(op, value string, each bool) []rules.Claim {
		return []rules.Claim{{Op: text.Op(op), Value: value, Each: each}}
	}
	conflicts := func(t *testing.T, rs ...rules.Rule) []string {
		t.Helper()
		problems, _, err := Run(rules.File{Rules: rs}, nil, nil, noFolder, none)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, p := range problems {
			if strings.HasPrefix(p, "Conflict") {
				out = append(out, p)
			}
		}
		return out
	}
	cases := []struct {
		name string
		a, b rules.Rule
		want string
	}{
		{"two each claims no file can hold both", rules.Rule{Name: "main", Paths: []string{"src/*.txt"}, Claims: claim("matches", `\Apackage main`, true)}, rules.Rule{Name: "lib", Paths: []string{"src/*.txt"}, Claims: claim("matches", `\Apackage lib`, true)},
			`Conflict: main and lib cannot both hold on src/*.txt: no file can hold both main each matches "\\Apackage main" and lib each matches "\\Apackage lib"`},
		{"two each claims one file can hold", rules.Rule{Name: "start", Paths: []string{"src/*.go"}, Claims: claim("matches", `\Apackage main`, true)}, rules.Rule{Name: "end", Paths: []string{"src/*.go"}, Claims: claim("matches", `main\z`, true)}, ""},
		{"two line-anchored each claims", rules.Rule{Name: "a", Paths: []string{"src/*.go"}, Claims: claim("matches", `^a`, true)}, rules.Rule{Name: "b", Paths: []string{"src/*.go"}, Claims: claim("matches", `^b`, true)}, ""},
		{"an inline whole-file anchor against each contains", rules.Rule{Name: "only", Paths: []string{"src/*.go"}, Claims: claim("matches", `(?-m:^foo$)`, true)}, rules.Rule{Name: "bar", Paths: []string{"src/*.go"}, Claims: claim("contains", "bar", true)},
			`Conflict: only and bar cannot both hold on src/*.go: no file can hold both only each matches "(?-m:^foo$)" and bar each contains "bar"`},
		{"each against a plain claim inside it", rules.Rule{Name: "each", Paths: []string{"src/**"}, Claims: claim("matches", `\Aa\z`, true)}, rules.Rule{Name: "plain", Paths: []string{"src/b.go"}, Claims: claim("matches", `\Ab\z`, false)},
			`Conflict: each and plain cannot both hold on src/b.go: no file can hold both each each matches "\\Aa\\z" and plain matches "\\Ab\\z"`},
		{"each against a plain claim on a wider glob", rules.Rule{Name: "each", Paths: []string{"src/a/*.go"}, Claims: claim("matches", `\Aa\z`, true)}, rules.Rule{Name: "plain", Paths: []string{"src/**"}, Claims: claim("matches", `\Ab\z`, false)}, ""},
		{"two plain claims on one literal path", rules.Rule{Name: "a", Paths: []string{"go.mod"}, Claims: claim("matches", `\Amodule a\n`, false)}, rules.Rule{Name: "b", Paths: []string{"go.mod"}, Claims: claim("matches", `\Amodule b\n`, false)},
			`Conflict: a and b cannot both hold on go.mod: no file can hold both a matches "\\Amodule a\\n" and b matches "\\Amodule b\\n"`},
		{"two plain claims on a glob", rules.Rule{Name: "a", Paths: []string{"src/*.go"}, Claims: claim("matches", `\Aa\z`, false)}, rules.Rule{Name: "b", Paths: []string{"src/*.go"}, Claims: claim("matches", `\Ab\z`, false)}, ""},
		{"each contains against an unrelated forbidden claim", rules.Rule{Name: "each", Paths: []string{"src/*.txt"}, Claims: claim("contains", "a", true)}, rules.Rule{Name: "forbid", Paths: []string{"src/x*"}, Claims: claim("not contains", "b", false)}, ""},
		{"each against a forbidden claim names the shared path", rules.Rule{Name: "each", Paths: []string{"src/*.txt"}, Claims: claim("contains", "x", true)}, rules.Rule{Name: "forbid", Paths: []string{"src/a*"}, Claims: claim("not contains", "x", false)},
			`Conflict: each and forbid cannot both hold on src/a.txt: each each contains "x" requires "x", which forbid not contains "x" forbids`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := conflicts(t, c.a, c.b)
			if c.want == "" && len(got) != 0 || c.want != "" && !slices.Equal(got, []string{c.want}) {
				t.Fatalf("conflicts = %q\nwant %q", got, c.want)
			}
		})
	}
	t.Run("compares two claims of one rule", func(t *testing.T) {
		got := conflicts(t, rules.Rule{Name: "r", Paths: []string{"src/*.go"}, Claims: []rules.Claim{{Op: "matches", Value: `\Aa\z`, Each: true}, {Op: "matches", Value: `\Ab\z`, Each: true}}})
		if len(got) != 1 || !strings.HasPrefix(got[0], `Conflict: r cannot hold on src/*.go`) {
			t.Fatalf("conflicts = %q", got)
		}
	})
}

func same(t *testing.T, problems []string, want ...string) {
	t.Helper()
	if !slices.Equal(problems, want) {
		t.Fatalf("problems = %v, want %v", problems, want)
	}
}

func TestRunListsEachGovernedFileOnce(t *testing.T) {
	paths := make([]string, 100000)
	for i := range paths {
		paths[i] = fmt.Sprintf("src/f%06d.go", i)
	}
	rule := rules.Rule{Name: "no debug calls", Paths: []string{"**"}, Claims: []rules.Claim{{Op: "not contains", Value: "debug("}}}
	open := ReadFunc(func(string) ([]byte, error) { return []byte("package a\n"), nil }).Open
	spent := func(file rules.File) uint64 {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		if problems, _, err := Run(file, paths, nil, noFolder, open); err != nil || len(problems) > 0 {
			t.Fatalf("got %v, %v", problems, err)
		}
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc
	}
	bare, ruled := spent(rules.File{}), spent(rules.File{Rules: []rules.Rule{rule}})
	if per := (ruled - min(ruled, bare)) / uint64(len(paths)); per > 300 {
		t.Errorf("a rule governing %d files cost %d bytes a path, as if its paths were listed twice", len(paths), per)
	}
}

func TestRunReadsAFileOnlyForTheClaimsThatAcceptIt(t *testing.T) {
	code := rules.Rule{Name: "go code", Paths: []string{"a.txt"}, Claims: []rules.Claim{codeClaim("not matches", "panic-call", "panic($$$A)")}}
	text := rules.Rule{Name: "text", Paths: []string{"a.txt"}, Claims: []rules.Claim{{Op: "not contains", Value: "x"}}}
	var reads atomic.Int64
	open := ReadFunc(func(string) ([]byte, error) { reads.Add(1); return []byte("x\n"), nil }).Open

	problems, _, err := Run(rules.File{Rules: []rules.Rule{code, text}}, []string{"a.txt"}, nil, noFolder, open)
	if want := []string{`text: not contains "x" is held by a.txt`}; err != nil || !slices.Equal(problems, want) || reads.Load() != 1 {
		t.Fatalf("a file a code claim declines and a later rule governs gave %q, %v after %d reads, want %q after one", problems, err, reads.Load(), want)
	}

	reads.Store(0)
	if problems, _, err := Run(rules.File{Rules: []rules.Rule{code}}, []string{"a.txt"}, nil, noFolder, open); err != nil || len(problems) > 0 || reads.Load() != 0 {
		t.Fatalf("a file no claim accepts gave %q, %v after %d reads, want none", problems, err, reads.Load())
	}
}

func TestRunReportsNothingForAGatedRuleGoverningNothing(t *testing.T) {
	file := rules.File{Rules: []rules.Rule{{Name: "gated", Paths: []string{"src/{name}.ts"}, If: []string{"src/${name}.gate"}, Claims: []rules.Claim{{Op: "contains", Value: "x"}}}}}
	if problems, _, err := Run(file, []string{"src/a.ts"}, nil, noFolder, holding(map[string]string{"src/a.ts": "y"})); err != nil || len(problems) > 0 {
		t.Fatalf("a required claim on a rule its gate turns off for every file gave %q, %v", problems, err)
	}
}

func TestRunJudgesACodeClaimOnlyOnItsLanguage(t *testing.T) {
	each := codeClaim("matches", "panic-call", "panic($$$A)")
	each.Each = true
	file := rules.File{Rules: []rules.Rule{{Name: "each", Paths: []string{"*"}, Claims: []rules.Claim{each}}}}
	if problems, _, err := Run(file, []string{"a.txt", "b.go"}, nil, noFolder, holding(map[string]string{"a.txt": "y", "b.go": "package b\nfunc f() { panic(1) }\n"})); err != nil || len(problems) > 0 {
		t.Fatalf("an each Go claim over a Go file holding its match and a text file gave %q, %v", problems, err)
	}
}

func TestRunStopsWithTheOpenersError(t *testing.T) {
	refused := errors.New("refused")
	file := rules.File{Rules: []rules.Rule{{Name: "r1", Paths: []string{"a.go"}, Claims: []rules.Claim{{Op: "contains", Value: "foo"}}}}}
	if _, _, err := Run(file, []string{"a.go"}, nil, noFolder, func() (Reader, error) { return nil, refused }); !errors.Is(err, refused) {
		t.Fatalf("got %v, want the opener's error", err)
	}
}
