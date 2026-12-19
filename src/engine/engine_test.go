package engine

import (
	"slices"
	"strings"
	"testing"

	"github.com/whaaaley/canon/src/engine/text"
	"github.com/whaaaley/canon/src/engine/value"
)

func claim(t *testing.T, op text.Op, val string) *text.Claim {
	t.Helper()
	c, err := text.Compile(op, val)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestClashesText(t *testing.T) {
	t.Run("reports a text clash by glob containment even when no matching file exists", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/*.go"}, Claims: []*text.Claim{claim(t, "contains", "foo")}},
			{Name: "r2", Paths: []string{"src/**"}, Claims: []*text.Claim{claim(t, "not contains", "foo")}},
		}

		problems, _ := Clashes(rules, nil, nil)

		want := []string{`Conflict: r1 and r2 cannot both hold on src/*.go: r1 contains "foo" requires "foo", which r2 not contains "foo" forbids`}
		same(t, problems, want...)
	})

	t.Run("passes when the required rule's paths reach past the forbidden rule's", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/**"}, Claims: []*text.Claim{claim(t, "contains", "foo")}, Governed: []string{"src/a.go"}},
			{Name: "r2", Paths: []string{"src/*.go"}, Claims: []*text.Claim{claim(t, "not contains", "foo")}, Governed: []string{"src/a.go"}},
		}

		problems, _ := Clashes(rules, nil, []string{"src/a.go"})

		same(t, problems)
	})

	t.Run("skips a text pair when either rule has a ! negation", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/*.go", "!src/a.go"}, Claims: []*text.Claim{claim(t, "contains", "foo")}},
			{Name: "r2", Paths: []string{"src/**"}, Claims: []*text.Claim{claim(t, "not contains", "foo")}},
		}

		problems, _ := Clashes(rules, nil, nil)

		same(t, problems)
	})

	t.Run("skips a text pair when either rule has kind dir", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/*.go"}, Kind: "dir", Claims: []*text.Claim{claim(t, "contains", "foo")}},
			{Name: "r2", Paths: []string{"src/**"}, Claims: []*text.Claim{claim(t, "not contains", "foo")}},
		}

		problems, _ := Clashes(rules, nil, nil)

		same(t, problems)
	})

	t.Run("skips a text pair when either rule is gated", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/*.go"}, Gated: true, Claims: []*text.Claim{claim(t, "contains", "foo")}},
			{Name: "r2", Paths: []string{"src/**"}, Claims: []*text.Claim{claim(t, "not contains", "foo")}},
		}

		problems, _ := Clashes(rules, nil, nil)

		same(t, problems)
	})

	t.Run("skips a text pair when the forbidden rule has a ! negation", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/*.go"}, Claims: []*text.Claim{claim(t, "contains", "foo")}},
			{Name: "r2", Paths: []string{"src/**", "!src/gen/**"}, Claims: []*text.Claim{claim(t, "not contains", "foo")}},
		}

		problems, _ := Clashes(rules, nil, nil)

		same(t, problems)
	})

	t.Run("skips a text pair when the forbidden rule has kind dir", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/*.go"}, Claims: []*text.Claim{claim(t, "contains", "foo")}},
			{Name: "r2", Paths: []string{"src/**"}, Kind: "dir", Claims: []*text.Claim{claim(t, "not contains", "foo")}},
		}

		problems, _ := Clashes(rules, nil, nil)

		same(t, problems)
	})

	t.Run("skips a text pair when the forbidden rule is gated", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/*.go"}, Claims: []*text.Claim{claim(t, "contains", "foo")}},
			{Name: "r2", Paths: []string{"src/**"}, Gated: true, Claims: []*text.Claim{claim(t, "not contains", "foo")}},
		}

		problems, _ := Clashes(rules, nil, nil)

		same(t, problems)
	})

	t.Run("reports a rule whose own claims clash as one that cannot hold", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/*.go"}, Claims: []*text.Claim{claim(t, "contains", "foo"), claim(t, "not contains", "foo")}},
		}

		problems, _ := Clashes(rules, nil, nil)

		want := []string{`Conflict: r1 cannot hold on src/*.go: r1 contains "foo" requires "foo", which r1 not contains "foo" forbids`}
		same(t, problems, want...)
	})

	t.Run("reports a required pattern no text can match", func(t *testing.T) {
		rules := []Rule{
			{Name: "r4", Paths: []string{"a.go"}, Claims: []*text.Claim{claim(t, "matches", "^a^")}},
		}

		problems, _ := Clashes(rules, nil, nil)

		want := []string{`r4: matches "^a^" can hold on no file`}
		same(t, problems, want...)
	})

	t.Run("passes a required pattern some text can match", func(t *testing.T) {
		rules := []Rule{
			{Name: "r4", Paths: []string{"a.go"}, Claims: []*text.Claim{claim(t, "matches", "^a$")}},
		}

		if problems, _ := Clashes(rules, nil, nil); len(problems) != 0 {
			t.Fatalf("problems = %v, want none", problems)
		}
	})

	t.Run("passes two forbidden claims and two required claims", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/*.go"}, Claims: []*text.Claim{claim(t, "not contains", "a"), claim(t, "contains", "b")}},
			{Name: "r2", Paths: []string{"src/*.go"}, Claims: []*text.Claim{claim(t, "not contains", "a"), claim(t, "contains", "c")}},
		}

		problems, _ := Clashes(rules, nil, nil)

		same(t, problems)
	})

	t.Run("warns without failing when a text pair passes the search limit", func(t *testing.T) {
		wide := strings.Repeat("(a|b)", 24)
		rules := []Rule{
			{Name: "r1", Paths: []string{"a.go"}, Claims: []*text.Claim{claim(t, "matches", "(a|b)*a"+wide)}},
			{Name: "r2", Paths: []string{"a.go"}, Claims: []*text.Claim{claim(t, "not matches", "(a|b)*b"+wide)}},
		}

		problems, warnings := Clashes(rules, nil, nil)

		if want := []string{"warning: r1 and r2 were not decided within the search limit"}; len(problems) != 0 || !slices.Equal(warnings, want) {
			t.Fatalf("problems = %v, warnings = %v, want none and %v", problems, warnings, want)
		}
	})

	t.Run("preserves text clash order across rules without claims and self-clashing rules", func(t *testing.T) {
		rules := []Rule{
			{Name: "p1", Paths: []string{"src/**"}, Forbidden: true},
			{Name: "r1", Paths: []string{"src/a.go"}, Claims: []*text.Claim{claim(t, "contains", "foo"), claim(t, "not contains", "foo")}},
			{Name: "p2", Paths: []string{"src/**"}, Exists: []string{"README.md"}},
			{Name: "r2", Paths: []string{"src/**"}, Claims: []*text.Claim{claim(t, "not contains", "foo")}},
		}

		problems, _ := Clashes(rules, nil, nil)

		want := []string{
			`Conflict: r1 cannot hold on src/a.go: r1 contains "foo" requires "foo", which r1 not contains "foo" forbids`,
			`Conflict: r1 and r2 cannot both hold on src/a.go: r1 contains "foo" requires "foo", which r2 not contains "foo" forbids`,
		}
		same(t, problems, want...)
	})
}

func TestClashesValue(t *testing.T) {
	t.Run("reports a project key clash from the rules alone with allows", func(t *testing.T) {
		keys := map[string]value.Key{"db.engine": {Scope: "project"}}
		rules := []Rule{
			{Name: "r4", Paths: []string{"wrangler.toml"}, Values: []value.Rule{{Key: "db.engine", Op: "=", Value: "sqlite"}}},
			{Name: "r9", Paths: []string{"src/db.go"}, Values: []value.Rule{{Key: "db.engine", Op: "=", Value: "postgres"}}},
		}

		problems, _ := Clashes(rules, keys, nil)

		want := []string{`Conflict: r4 and r9 cannot both hold for db.engine across the project: r4 allows = "sqlite", r9 allows = "postgres"`}
		same(t, problems, want...)
	})

	t.Run("reports a nested file key clash without files on disk", func(t *testing.T) {
		keys := map[string]value.Key{"test.coverage": {Scope: "file"}}
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/*.go"}, Values: []value.Rule{{Key: "test.coverage", Op: ">=", Value: int64(80)}}},
			{Name: "r2", Paths: []string{"src/**"}, Values: []value.Rule{{Key: "test.coverage", Op: "<=", Value: int64(50)}}},
		}

		problems, _ := Clashes(rules, keys, nil)

		want := []string{"Conflict: r1 and r2 cannot both hold for test.coverage on src/*.go: r1 allows >= 80, r2 allows <= 50"}
		same(t, problems, want...)
	})

	t.Run("skips static file key clash when kinds differ", func(t *testing.T) {
		keys := map[string]value.Key{"k": {Scope: "file"}}
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/*.go"}, Kind: "file", Values: []value.Rule{{Key: "k", Op: ">=", Value: int64(80)}}},
			{Name: "r2", Paths: []string{"src/**"}, Kind: "dir", Values: []value.Rule{{Key: "k", Op: "<=", Value: int64(50)}}},
		}

		problems, _ := Clashes(rules, keys, nil)

		same(t, problems)
	})

	t.Run("skips static file key clash when one rule has a ! negation", func(t *testing.T) {
		keys := map[string]value.Key{"k": {Scope: "file"}}
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/*.go"}, Values: []value.Rule{{Key: "k", Op: ">=", Value: int64(80)}}},
			{Name: "r2", Paths: []string{"src/**", "!src/gen/**"}, Values: []value.Rule{{Key: "k", Op: "<=", Value: int64(50)}}},
		}

		problems, _ := Clashes(rules, keys, nil)

		same(t, problems)
	})

	t.Run("skips static file key clash when one rule has no kind and the other has one", func(t *testing.T) {
		keys := map[string]value.Key{"k": {Scope: "file"}}
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/*.go"}, Values: []value.Rule{{Key: "k", Op: ">=", Value: int64(80)}}},
			{Name: "r2", Paths: []string{"src/**"}, Kind: "file", Values: []value.Rule{{Key: "k", Op: "<=", Value: int64(50)}}},
		}

		problems, _ := Clashes(rules, keys, nil)

		same(t, problems)
	})

	t.Run("compares non-nested file key rules per path on the tree", func(t *testing.T) {
		keys := map[string]value.Key{"k": {Scope: "file"}}
		rules := []Rule{
			{Name: "r1", Paths: []string{"*.ts"}, Values: []value.Rule{{Key: "k", Op: ">=", Value: int64(80)}}, Governed: []string{"src/a.ts"}},
			{Name: "r2", Paths: []string{"src/**"}, Values: []value.Rule{{Key: "k", Op: "<=", Value: int64(50)}}, Governed: []string{"src/a.ts"}},
		}

		none, _ := Clashes([]Rule{
			{Name: "r1", Paths: []string{"*.ts"}, Values: []value.Rule{{Key: "k", Op: ">=", Value: int64(80)}}},
			{Name: "r2", Paths: []string{"src/**"}, Values: []value.Rule{{Key: "k", Op: "<=", Value: int64(50)}}},
		}, keys, nil)
		if len(none) != 0 {
			t.Fatalf("without files problems = %v, want none", none)
		}

		onTree, _ := Clashes(rules, keys, []string{"src/a.ts"})
		want := []string{"Conflict: r1 and r2 cannot both hold for k on src/a.ts: r1 allows >= 80, r2 allows <= 50"}
		if !slices.Equal(onTree, want) {
			t.Fatalf("on tree problems = %v, want %v", onTree, want)
		}
	})

	t.Run("skips gated value rules", func(t *testing.T) {
		keys := map[string]value.Key{"db.engine": {Scope: "project"}}
		rules := []Rule{
			{Name: "r1", Paths: []string{"a.go"}, Gated: true, Values: []value.Rule{{Key: "db.engine", Op: "=", Value: "sqlite"}}},
			{Name: "r2", Paths: []string{"b.go"}, Values: []value.Rule{{Key: "db.engine", Op: "=", Value: "postgres"}}},
		}

		problems, _ := Clashes(rules, keys, nil)

		same(t, problems)
	})
}

func TestClashesPath(t *testing.T) {
	t.Run("reports exists clashing with a literal forbidden rule", func(t *testing.T) {
		rules := []Rule{
			{Name: "r12", Paths: []string{"src/ui/card.tsx"}, Exists: []string{"src/ui/card.test.ts"}},
			{Name: "r20", Paths: []string{"src/ui/card.test.ts"}, Forbidden: true},
		}

		problems, _ := Clashes(rules, nil, nil)

		want := []string{"Conflict: r12 and r20 cannot both hold: r12 needs src/ui/card.test.ts, which r20 forbids"}
		same(t, problems, want...)
	})

	cases := []struct {
		name         string
		exists       Rule
		forbidden    Rule
		wantConflict bool
		wantWarning  bool
	}{
		{"same folder forbidden", Rule{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}}, Rule{Name: "r2", Paths: []string{"src/*.test.ts"}, Forbidden: true}, true, false},
		{"any depth forbidden", Rule{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}}, Rule{Name: "r2", Paths: []string{"**/*.test.ts"}, Forbidden: true}, true, false},
		{"forbidden by capture", Rule{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}}, Rule{Name: "r2", Paths: []string{"src/{n}.test.ts"}, Forbidden: true}, true, false},
		{"union covers target", Rule{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}}, Rule{Name: "r2", Paths: []string{"lib/**", "src/*.ts"}, Forbidden: true}, true, false},
		{"prefix leaves an escape", Rule{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}}, Rule{Name: "r2", Paths: []string{"src/x*.test.ts"}, Forbidden: true}, false, false},
		{"other folder does not clash", Rule{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}}, Rule{Name: "r2", Paths: []string{"lib/**"}, Forbidden: true}, false, false},
		{"skips forbidden with ! negation and emits a warning", Rule{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}}, Rule{Name: "r2", Paths: []string{"src/*.test.ts", "!src/keep.test.ts"}, Forbidden: true}, false, true},
		{"skips forbidden with kind file", Rule{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}}, Rule{Name: "r2", Paths: []string{"src/*.test.ts"}, Kind: "file", Forbidden: true}, false, false},
		{"skips forbidden with kind dir", Rule{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}}, Rule{Name: "r2", Paths: []string{"src/*.test.ts"}, Kind: "dir", Forbidden: true}, false, false},
		{"skips gated exists rule", Rule{Name: "r1", Paths: []string{"src/{name}.tsx"}, Gated: true, Exists: []string{"src/${name}.test.ts"}}, Rule{Name: "r2", Paths: []string{"src/*.test.ts"}, Forbidden: true}, false, false},
		{"skips gated forbidden rule", Rule{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}}, Rule{Name: "r2", Paths: []string{"src/*.test.ts"}, Gated: true, Forbidden: true}, false, false},
		{"known miss: capture matches constraint dropped on exists target", Rule{Name: "r1", Paths: []string{"src/{name:matches(^x)}.tsx"}, Exists: []string{"src/${name}.test.ts"}}, Rule{Name: "r2", Paths: []string{"src/x*.test.ts"}, Forbidden: true}, false, false},
		{"known miss: repeated capture on forbidden side is not compared", Rule{Name: "r1", Paths: []string{"src/a/a.test.ts"}, Exists: []string{"src/a/a.test.ts"}}, Rule{Name: "r2", Paths: []string{"src/{a}/{a}.test.ts"}, Forbidden: true}, false, false},
		{"known miss: exists target with pascal is widened to any segment", Rule{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name:pascal}.test.ts"}}, Rule{Name: "r2", Paths: []string{"src/*.test.ts"}, Forbidden: true}, true, false},
		{"known miss: exists target with repeated capture is widened to independent segments", Rule{Name: "r1", Paths: []string{"src/{a}/x.tsx"}, Exists: []string{"src/${a}/${a}.test.ts"}}, Rule{Name: "r2", Paths: []string{"src/*/*.test.ts"}, Forbidden: true}, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			problems, warnings := Clashes([]Rule{c.exists, c.forbidden}, nil, nil)

			if got := len(problems) > 0; got != c.wantConflict {
				t.Fatalf("problems = %v, wantConflict %v", problems, c.wantConflict)
			}
			if got := len(warnings) > 0; got != c.wantWarning {
				t.Fatalf("warnings = %v, wantWarning %v", warnings, c.wantWarning)
			}
		})
	}

	t.Run("reports exists clashing with absent in the same ungated rule without kind", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}, Absent: []string{"src/${name}.test.ts"}},
		}

		problems, _ := Clashes(rules, nil, nil)

		if len(problems) != 1 || !strings.HasPrefix(problems[0], "Conflict: r1 cannot hold: r1 needs ") || !strings.HasSuffix(problems[0], ", which r1 forbids") {
			t.Fatalf("problems = %v, want self-clash", problems)
		}
	})

	t.Run("passes exists and absent in one rule when absent holds a literal glob character", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}, Absent: []string{"src/*.test.ts"}},
		}

		problems, _ := Clashes(rules, nil, nil)

		same(t, problems)
	})

	t.Run("skips exists vs absent when the rule has a kind", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/{name}"}, Kind: "dir", Exists: []string{"src/${name}/a.ts"}, Absent: []string{"src/${name}/a.ts"}},
		}

		problems, _ := Clashes(rules, nil, nil)

		same(t, problems)
	})

	t.Run("passes exists and absent in one rule naming different captures", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/{a}/{b}.tsx"}, Exists: []string{"src/${a}.ts"}, Absent: []string{"src/${b}.ts"}},
		}

		problems, _ := Clashes(rules, nil, nil)

		same(t, problems)
	})

	t.Run("known miss: an absent target with a pascal capture is not compared", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}, Absent: []string{"src/${name:pascal}.test.ts"}},
		}

		problems, _ := Clashes(rules, nil, nil)

		same(t, problems)
	})

	t.Run("warns instead of comparing exists and absent in a rule with a ! pattern", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/{name}.tsx", "!src/keep.tsx"}, Exists: []string{"src/${name}.test.ts"}, Absent: []string{"src/${name}.test.ts"}},
		}

		problems, warnings := Clashes(rules, nil, nil)

		if len(problems) != 0 || len(warnings) != 1 {
			t.Fatalf("problems = %v, warnings = %v, want none and one warning", problems, warnings)
		}
	})

	t.Run("skips exists and absent in a gated rule", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/{name}.tsx"}, Gated: true, Exists: []string{"src/${name}.test.ts"}, Absent: []string{"src/${name}.test.ts"}},
		}

		problems, _ := Clashes(rules, nil, nil)

		same(t, problems)
	})

	t.Run("finds exists in one rule vs absent in another", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}},
			{Name: "r2", Paths: []string{"src/{name}.tsx"}, Absent: []string{"src/${name}.test.ts"}},
		}

		problems, _ := Clashes(rules, nil, nil)

		same(t, problems, "Conflict: r1 and r2 cannot both hold: r1 needs src/a.test.ts, which r2 forbids")
	})

	t.Run("skips exists vs absent naming another path", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}},
			{Name: "r2", Paths: []string{"src/{name}.tsx"}, Absent: []string{"src/${name}.spec.ts"}},
		}

		problems, _ := Clashes(rules, nil, nil)

		same(t, problems)
	})

	t.Run("finds exists vs absent when the ban's paths are wider", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}},
			{Name: "r2", Paths: []string{"src/{name}.tsx", "src/{name}.jsx"}, Absent: []string{"src/${name}.test.ts"}},
		}

		problems, _ := Clashes(rules, nil, nil)

		same(t, problems, "Conflict: r1 and r2 cannot both hold: r1 needs src/a.test.ts, which r2 forbids")
	})

	t.Run("skips exists vs absent when the ban's paths are narrower", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/{name}.tsx", "src/{name}.jsx"}, Exists: []string{"src/${name}.test.ts"}},
			{Name: "r2", Paths: []string{"src/{name}.tsx"}, Absent: []string{"src/${name}.test.ts"}},
		}

		problems, _ := Clashes(rules, nil, nil)

		same(t, problems)
	})

	t.Run("skips exists vs absent when the ban binds through an earlier pattern", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}},
			{Name: "r2", Paths: []string{"src/{name}*.tsx", "src/{name}.tsx"}, Absent: []string{"src/${name}.test.ts"}},
		}

		problems, _ := Clashes(rules, nil, nil)

		same(t, problems)
	})

	t.Run("skips exists vs absent in rules with other paths", func(t *testing.T) {
		rules := []Rule{
			{Name: "r1", Paths: []string{"src/{name}.tsx"}, Exists: []string{"src/${name}.test.ts"}},
			{Name: "r2", Paths: []string{"lib/{name}.tsx"}, Absent: []string{"src/${name}.test.ts"}},
		}

		problems, _ := Clashes(rules, nil, nil)

		same(t, problems)
	})
}

func TestClashesRequiredPairs(t *testing.T) {
	each := func(val string) *text.Claim {
		c := claim(t, "matches", val)
		c.Each = true
		return c
	}
	cases := []struct {
		name  string
		rules []Rule
		want  string
	}{
		{"two each claims on the same paths", []Rule{
			{Name: "r1", Paths: []string{"src/*.go"}, Claims: []*text.Claim{each(`\Aa`)}},
			{Name: "r2", Paths: []string{"src/*.go"}, Claims: []*text.Claim{each(`\Ab`)}},
		}, `Conflict: r1 and r2 cannot both hold on src/*.go: no file can hold both r1 each matches "\\Aa" and r2 each matches "\\Ab"`},
		{"two claims on one file", []Rule{
			{Name: "r1", Paths: []string{"README.md"}, Claims: []*text.Claim{claim(t, "matches", `\Aa`)}},
			{Name: "r2", Paths: []string{"README.md"}, Claims: []*text.Claim{claim(t, "matches", `\Ab`)}},
		}, `Conflict: r1 and r2 cannot both hold on README.md: no file can hold both r1 matches "\\Aa" and r2 matches "\\Ab"`},
		{"an each claim over a file another rule names", []Rule{
			{Name: "r1", Paths: []string{"src/**"}, Claims: []*text.Claim{each(`\Aa`)}},
			{Name: "r2", Paths: []string{"src/a.go"}, Claims: []*text.Claim{claim(t, "matches", `\Ab`)}},
		}, `Conflict: r1 and r2 cannot both hold on src/a.go: no file can hold both r1 each matches "\\Aa" and r2 matches "\\Ab"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			problems, warnings := Clashes(c.rules, nil, nil)
			if !slices.Equal(problems, []string{c.want}) || len(warnings) != 0 {
				t.Fatalf("problems = %q, warnings = %q, want %q", problems, warnings, c.want)
			}
		})
	}
}

func same(t *testing.T, problems []string, want ...string) {
	t.Helper()
	if !slices.Equal(problems, want) {
		t.Fatalf("problems = %v, want %v", problems, want)
	}
}
