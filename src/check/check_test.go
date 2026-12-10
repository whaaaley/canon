package check

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/whaaaley/decide/src/decisions"
)

func rule(key, op string, value any) decisions.Rule {
	return decisions.Rule{Key: key, Op: op, Value: value}
}

// Reads no file, for logs whose decisions state no claim.
func none(path string) (string, error) {
	return "", errors.New("no such file")
}

// Reads each file from the given contents, failing for a path it does not hold.
func holding(contents map[string]string) func(string) (string, error) {
	return func(path string) (string, error) {
		text, ok := contents[path]
		if !ok {
			return "", errors.New("no such file")
		}
		return text, nil
	}
}

func fileKey(values ...any) decisions.Key {
	return decisions.Key{Scope: "file", Values: values}
}

func TestRun(t *testing.T) {
	t.Run("reports a required claim no text can escape the forbidden claim of", func(t *testing.T) {
		log := decisions.Log{Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"a.go"}, Claims: []decisions.Claim{{Op: "contains", Value: "foo"}}},
			{ID: "D-0002", Files: []string{"a.go"}, Claims: []decisions.Claim{{Op: "not matches", Value: "f.o"}}},
		}}

		problems, _, _ := Run(log, []string{"a.go"}, holding(map[string]string{"a.go": "foo"}))

		want := []string{
			`Conflict: D-0001 and D-0002 cannot both hold on a.go: D-0001 contains "foo" requires "foo", which D-0002 not matches "f.o" forbids`,
			`D-0002: not matches "f.o" is held by a.go`,
		}
		if !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("reports a conflict when two of the required claim's globs name one file", func(t *testing.T) {
		log := decisions.Log{Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"*.go", "a.go"}, Claims: []decisions.Claim{{Op: "contains", Value: "foo"}}},
			{ID: "D-0002", Files: []string{"a.go"}, Claims: []decisions.Claim{{Op: "not contains", Value: "foo"}}},
		}}

		problems, _, _ := Run(log, []string{"a.go"}, holding(map[string]string{"a.go": "foo"}))

		want := []string{
			`Conflict: D-0001 and D-0002 cannot both hold on a.go: D-0001 contains "foo" requires "foo", which D-0002 not contains "foo" forbids`,
			`D-0002: not contains "foo" is held by a.go`,
		}
		if !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("passes a required claim with a text the forbidden claim allows", func(t *testing.T) {
		log := decisions.Log{Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"a.go"}, Claims: []decisions.Claim{{Op: "contains", Value: "foo"}}},
			{ID: "D-0002", Files: []string{"a.go"}, Claims: []decisions.Claim{{Op: "not contains", Value: "bar"}}},
		}}

		problems, _, _ := Run(log, []string{"a.go"}, holding(map[string]string{"a.go": "foo"}))

		if len(problems) != 0 {
			t.Fatalf("problems = %v, want none", problems)
		}
	})

	t.Run("passes a required claim whose files reach past the forbidden claim's", func(t *testing.T) {
		log := decisions.Log{Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"*.txt"}, Claims: []decisions.Claim{{Op: "contains", Value: "foo"}}},
			{ID: "D-0002", Files: []string{"a.txt"}, Claims: []decisions.Claim{{Op: "not contains", Value: "foo"}}},
		}}

		problems, _, _ := Run(log, []string{"a.txt", "b.txt"}, holding(map[string]string{"a.txt": "", "b.txt": "foo"}))

		if len(problems) != 0 {
			t.Fatalf("problems = %v, want none", problems)
		}
	})

	t.Run("reports a required pattern no text matches on its own", func(t *testing.T) {
		log := decisions.Log{Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"a.go"}, Claims: []decisions.Claim{{Op: "matches", Value: "^a^"}}},
			{ID: "D-0002", Files: []string{"a.go"}, Claims: []decisions.Claim{{Op: "not contains", Value: "b"}}},
		}}

		problems, _, _ := Run(log, []string{"a.go"}, holding(map[string]string{"a.go": "a"}))

		want := []string{`D-0001: matches "^a^" can hold on no file`, `D-0001: matches "^a^" is held by no governed file`}
		if !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("warns of a pair the search leaves undecided without counting it", func(t *testing.T) {
		wide := strings.Repeat("(a|b)", 24)
		log := decisions.Log{Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"a.go"}, Claims: []decisions.Claim{{Op: "matches", Value: "(a|b)*a" + wide}}},
			{ID: "D-0002", Files: []string{"a.go"}, Claims: []decisions.Claim{{Op: "not matches", Value: "(a|b)*b" + wide}}},
		}}

		problems, warnings, _ := Run(log, []string{"a.go"}, holding(map[string]string{"a.go": "a" + strings.Repeat("a", 24)}))

		if want := []string{"warning: D-0001 and D-0002 were not decided within the search limit"}; len(problems) != 0 || !slices.Equal(warnings, want) {
			t.Fatalf("problems %v and warnings %v, want none and %v", problems, warnings, want)
		}
	})

	t.Run("reports a required claim no governed file holds", func(t *testing.T) {
		log := decisions.Log{Decisions: []decisions.Decision{{ID: "D-0001", Files: []string{"*.go"}, Claims: []decisions.Claim{{Op: "contains", Value: "decide check"}}}}}

		problems, _, _ := Run(log, []string{"a.go", "b.go"}, holding(map[string]string{"a.go": "x", "b.go": "y"}))

		if want := []string{`D-0001: contains "decide check" is held by no governed file`}; !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("passes a required claim one governed file holds", func(t *testing.T) {
		log := decisions.Log{Decisions: []decisions.Decision{{ID: "D-0001", Files: []string{"*.go"}, Claims: []decisions.Claim{{Op: "matches", Value: "^run$"}}}}}

		problems, _, _ := Run(log, []string{"a.go", "b.go"}, holding(map[string]string{"a.go": "x", "b.go": "go\nrun\n"}))

		if len(problems) != 0 {
			t.Fatalf("problems = %v, want none", problems)
		}
	})

	t.Run("reports a forbidden claim naming every governed file holding it", func(t *testing.T) {
		log := decisions.Log{Decisions: []decisions.Decision{{ID: "D-0001", Files: []string{"*.go"}, Claims: []decisions.Claim{{Op: "not contains", Value: `"blue"`}}}}}

		problems, _, _ := Run(log, []string{"a.go", "b.go", "c.go"}, holding(map[string]string{"a.go": `x := "blue"`, "b.go": "red", "c.go": `"blue"`}))

		if want := []string{`D-0001: not contains "\"blue\"" is held by a.go, c.go`}; !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("passes a forbidden claim no governed file holds", func(t *testing.T) {
		log := decisions.Log{Decisions: []decisions.Decision{{ID: "D-0001", Files: []string{"*.go"}, Except: []string{"b.go"}, Claims: []decisions.Claim{{Op: "not contains", Value: "panic("}}}}}

		problems, _, _ := Run(log, []string{"a.go", "b.go"}, holding(map[string]string{"a.go": "ok", "b.go": "panic("}))

		if len(problems) != 0 {
			t.Fatalf("problems = %v, want none", problems)
		}
	})

	t.Run("quotes a path holding a newline so its problem stays on one line", func(t *testing.T) {
		log := decisions.Log{Decisions: []decisions.Decision{{ID: "D-0001", Files: []string{"*.go"}, Claims: []decisions.Claim{{Op: "not contains", Value: "x"}}}}}

		problems, _, _ := Run(log, []string{"a\nb.go"}, holding(map[string]string{"a\nb.go": "x"}))

		if want := []string{`D-0001: not contains "x" is held by "a\nb.go"`}; !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("quotes a path holding a line separator so its problem stays on one line", func(t *testing.T) {
		log := decisions.Log{Decisions: []decisions.Decision{{ID: "D-0001", Files: []string{"*.go"}, Claims: []decisions.Claim{{Op: "not contains", Value: "x"}}}}}

		problems, _, _ := Run(log, []string{"a\u2028b.go"}, holding(map[string]string{"a\u2028b.go": "x"}))

		if want := []string{`D-0001: not contains "x" is held by "a\u2028b.go"`}; !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("quotes an unreadable path holding a newline so its problem stays on one line", func(t *testing.T) {
		log := decisions.Log{Decisions: []decisions.Decision{{ID: "D-0001", Files: []string{"*.go"}, Claims: []decisions.Claim{{Op: "not contains", Value: "x"}}}}}

		problems, _, _ := Run(log, []string{"a\nb.go"}, holding(map[string]string{}))

		if want := []string{`"a\nb.go": cannot read: no such file`}; !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("reports a governed file it cannot read", func(t *testing.T) {
		log := decisions.Log{Decisions: []decisions.Decision{{ID: "D-0001", Files: []string{"a.go"}, Claims: []decisions.Claim{{Op: "not contains", Value: "x"}}}}}

		problems, _, _ := Run(log, []string{"a.go"}, holding(map[string]string{}))

		if want := []string{"a.go: cannot read: no such file"}; !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("lists an active decision with no claim or rule", func(t *testing.T) {
		log := decisions.Log{Unclaimed: []string{"D-0001"}, Decisions: []decisions.Decision{{ID: "D-0001", Files: []string{"src/**"}}}}

		problems, _, noClaim := Run(log, []string{"src/a.go"}, none)

		if len(problems) != 0 || !slices.Equal(noClaim, []string{"D-0001"}) {
			t.Fatalf("problems %v and no claim %v, want none and D-0001", problems, noClaim)
		}
	})
}

func TestRules(t *testing.T) {
	cases := []struct {
		name     string
		a, b     decisions.Rule
		conflict bool
	}{
		{"reports = of two different values", rule("k", "=", int64(75)), rule("k", "=", int64(60)), true},
		{"passes = of one value", rule("k", "=", "sqlite"), rule("k", "=", "sqlite"), false},
		{"reports = against != of the same value", rule("k", "=", "sqlite"), rule("k", "!=", "sqlite"), true},
		{"passes = against != of another value", rule("k", "=", "sqlite"), rule("k", "!=", "mysql"), false},
		{"reports >= above <=", rule("k", ">=", int64(80)), rule("k", "<=", int64(50)), true},
		{"passes >= equal to <=", rule("k", ">=", int64(50)), rule("k", "<=", int64(50)), false},
		{"reports >= against < of the same number", rule("k", ">=", int64(80)), rule("k", "<", int64(80)), true},
		{"passes > below <", rule("k", ">", int64(1)), rule("k", "<", int64(2)), false},
		{"reports > against <= of the same number", rule("k", ">", int64(5)), rule("k", "<=", int64(5)), true},
		{"passes two lower bounds", rule("k", ">=", int64(80)), rule("k", ">=", int64(90)), false},
		{"reports = below a >=", rule("k", "=", int64(40)), rule("k", ">=", int64(80)), true},
		{"passes = inside a >=", rule("k", "=", int64(85)), rule("k", ">=", int64(80)), false},
		{"reports = outside an in", rule("k", "=", "mysql"), rule("k", "in", []any{"sqlite", "postgres"}), true},
		{"passes = inside an in", rule("k", "=", "sqlite"), rule("k", "in", []any{"sqlite", "postgres"}), false},
		{"reports = inside a not in", rule("k", "=", "sqlite"), rule("k", "not in", []any{"sqlite"}), true},
		{"reports two in lists sharing no value", rule("k", "in", []any{"sqlite"}), rule("k", "in", []any{"mysql"}), true},
		{"passes in against not in leaving a value", rule("k", "in", []any{"sqlite", "postgres"}), rule("k", "not in", []any{"sqlite"}), false},
		{"reports in fully inside a not in", rule("k", "in", []any{"sqlite"}), rule("k", "not in", []any{"sqlite", "mysql"}), true},
		{"reports != against an in of only that value", rule("k", "!=", "sqlite"), rule("k", "in", []any{"sqlite"}), true},
		{"passes != against a range", rule("k", "!=", int64(5)), rule("k", "<=", int64(5)), false},
		{"reports a range holding no number of an in", rule("k", ">", int64(10)), rule("k", "in", []any{int64(1), int64(2)}), true},
		{"reports an integer floor one above a float cap past float precision", rule("k", "<=", float64(9007199254740992)), rule("k", ">=", int64(9007199254740993)), true},
		{"passes 1 and 1.0 as one number", rule("k", "=", int64(1)), rule("k", "=", float64(1)), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			log := decisions.Log{Keys: map[string]decisions.Key{"k": fileKey()}, Decisions: []decisions.Decision{
				{ID: "D-0001", Files: []string{"a.go"}, Rules: []decisions.Rule{c.a}},
				{ID: "D-0002", Files: []string{"a.go"}, Rules: []decisions.Rule{c.b}},
			}}

			problems, _, _ := Run(log, []string{"a.go"}, none)

			var want []string
			if c.conflict {
				want = []string{"Conflict: D-0001 and D-0002 cannot both hold for k on a.go"}
			}
			if !slices.Equal(problems, want) {
				t.Fatalf("problems = %v, want %v", problems, want)
			}
		})
	}

	t.Run("reports three rules that conflict only together on a key with values", func(t *testing.T) {
		log := decisions.Log{Keys: map[string]decisions.Key{"db.engine": fileKey("sqlite", "postgres", "mysql")}, Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"a.go"}, Rules: []decisions.Rule{rule("db.engine", "!=", "sqlite")}},
			{ID: "D-0002", Files: []string{"a.go"}, Rules: []decisions.Rule{rule("db.engine", "!=", "postgres")}},
			{ID: "D-0003", Files: []string{"a.go"}, Rules: []decisions.Rule{rule("db.engine", "!=", "mysql")}},
		}}

		problems, _, _ := Run(log, []string{"a.go"}, none)

		if want := []string{"Conflict: D-0001, D-0002 and D-0003 cannot both hold for db.engine on a.go"}; !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("passes != rules that leave one value of the key's values", func(t *testing.T) {
		log := decisions.Log{Keys: map[string]decisions.Key{"db.engine": fileKey("sqlite", "postgres", "mysql")}, Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"a.go"}, Rules: []decisions.Rule{rule("db.engine", "!=", "sqlite")}},
			{ID: "D-0002", Files: []string{"a.go"}, Rules: []decisions.Rule{rule("db.engine", "!=", "postgres")}},
		}}

		problems, _, _ := Run(log, []string{"a.go"}, none)

		if len(problems) != 0 {
			t.Fatalf("problems = %v, want none", problems)
		}
	})

	t.Run("reports one decision whose own rules on a key contradict", func(t *testing.T) {
		log := decisions.Log{Keys: map[string]decisions.Key{"k": fileKey()}, Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"a.go"}, Rules: []decisions.Rule{rule("k", ">=", int64(80)), rule("k", "<=", int64(50))}},
		}}

		problems, _, _ := Run(log, []string{"a.go"}, none)

		if want := []string{"Conflict: D-0001 cannot hold for k on a.go"}; !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("compares a decision's later rule against another decision", func(t *testing.T) {
		log := decisions.Log{Keys: map[string]decisions.Key{"k": fileKey(), "j": fileKey()}, Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"a.go"}, Rules: []decisions.Rule{rule("j", "=", "x"), rule("k", ">=", int64(80))}},
			{ID: "D-0002", Files: []string{"a.go"}, Rules: []decisions.Rule{rule("k", "<=", int64(50))}},
		}}

		problems, _, _ := Run(log, []string{"a.go"}, none)

		if want := []string{"Conflict: D-0001 and D-0002 cannot both hold for k on a.go"}; !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("compares a file key only where files overlap", func(t *testing.T) {
		log := decisions.Log{Keys: map[string]decisions.Key{"k": fileKey()}, Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"src/api/**"}, Rules: []decisions.Rule{rule("k", ">=", int64(90))}},
			{ID: "D-0002", Files: []string{"src/legacy/**"}, Rules: []decisions.Rule{rule("k", "<=", int64(50))}},
		}}

		problems, _, _ := Run(log, []string{"src/api/a.go", "src/legacy/b.go"}, none)

		if len(problems) != 0 {
			t.Fatalf("problems = %v, want none", problems)
		}
	})

	t.Run("compares a project key across files that do not overlap", func(t *testing.T) {
		log := decisions.Log{Keys: map[string]decisions.Key{"db.engine": {Scope: "project"}}, Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"wrangler.toml"}, Rules: []decisions.Rule{rule("db.engine", "=", "sqlite")}},
			{ID: "D-0002", Files: []string{"src/db.go"}, Rules: []decisions.Rule{rule("db.engine", "=", "postgres")}},
		}}

		problems, _, _ := Run(log, []string{"wrangler.toml", "src/db.go"}, none)

		if want := []string{"Conflict: D-0001 and D-0002 cannot both hold for db.engine across the project"}; !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("leaves out the files except matches", func(t *testing.T) {
		log := decisions.Log{Keys: map[string]decisions.Key{"k": fileKey()}, Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"src/**"}, Except: []string{"src/legacy/**"}, Rules: []decisions.Rule{rule("k", ">=", int64(80))}},
			{ID: "D-0002", Files: []string{"src/legacy/**"}, Rules: []decisions.Rule{rule("k", "<=", int64(50))}},
		}}

		problems, _, _ := Run(log, []string{"src/a.go", "src/legacy/b.go"}, none)

		if len(problems) != 0 {
			t.Fatalf("problems = %v, want none", problems)
		}
	})

	t.Run("merges files sharing one conflicting group onto one line", func(t *testing.T) {
		log := decisions.Log{Keys: map[string]decisions.Key{"k": fileKey()}, Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"src/**"}, Rules: []decisions.Rule{rule("k", ">=", int64(80))}},
			{ID: "D-0002", Files: []string{"src/legacy/**"}, Rules: []decisions.Rule{rule("k", "<=", int64(50))}},
		}}

		problems, _, _ := Run(log, []string{"src/a.go", "src/legacy/old.go", "src/legacy/report.go"}, none)

		if want := []string{"Conflict: D-0001 and D-0002 cannot both hold for k on src/legacy/old.go, src/legacy/report.go"}; !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("leaves a superseded decision's rules out of the comparison", func(t *testing.T) {
		log := decisions.Log{Keys: map[string]decisions.Key{"k": fileKey()}, Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"a.go"}, SupersededBy: "D-0002", Rules: []decisions.Rule{rule("k", "=", "one")}},
			{ID: "D-0002", Files: []string{"a.go"}, Supersedes: "D-0001", Rules: []decisions.Rule{rule("k", "=", "two")}},
		}}

		problems, _, _ := Run(log, []string{"a.go"}, none)

		if len(problems) != 0 {
			t.Fatalf("problems = %v, want none", problems)
		}
	})

	t.Run("reports a rule whose key is not in keys", func(t *testing.T) {
		log := decisions.Log{Keys: map[string]decisions.Key{}, Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"a.go"}, Rules: []decisions.Rule{rule("db.engin", "=", "sqlite")}},
		}}

		problems, _, _ := Run(log, []string{"a.go"}, none)

		if want := []string{"D-0001: rule key db.engin is not in keys"}; !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("reports a rule value outside the key's values", func(t *testing.T) {
		log := decisions.Log{Keys: map[string]decisions.Key{"db.engine": fileKey("sqlite", "postgres")}, Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"a.go"}, Rules: []decisions.Rule{rule("db.engine", "=", "sqlit")}},
		}}

		problems, _, _ := Run(log, []string{"a.go"}, none)

		if want := []string{`D-0001: rule db.engine value "sqlit" is not in the key's values`}; !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("reports a bound outside the key's values", func(t *testing.T) {
		log := decisions.Log{Keys: map[string]decisions.Key{"k": fileKey(int64(1), int64(2))}, Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"a.go"}, Rules: []decisions.Rule{rule("k", "<=", int64(3))}},
		}}

		problems, _, _ := Run(log, []string{"a.go"}, none)

		if want := []string{"D-0001: rule k value 3 is not in the key's values"}; !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("reports a not in list that excludes both bools", func(t *testing.T) {
		log := decisions.Log{Keys: map[string]decisions.Key{"k": fileKey()}, Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"a.go"}, Rules: []decisions.Rule{rule("k", "not in", []any{true, false})}},
		}}

		problems, _, _ := Run(log, []string{"a.go"}, none)

		if want := []string{"Conflict: D-0001 cannot hold for k on a.go"}; !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})

	t.Run("reports a text value against a number rule on one key as a type problem", func(t *testing.T) {
		log := decisions.Log{Keys: map[string]decisions.Key{"k": fileKey()}, Decisions: []decisions.Decision{
			{ID: "D-0001", Files: []string{"a.go"}, Rules: []decisions.Rule{rule("k", "=", "eighty")}},
			{ID: "D-0002", Files: []string{"a.go"}, Rules: []decisions.Rule{rule("k", ">=", int64(80))}},
		}}

		problems, _, _ := Run(log, []string{"a.go"}, none)

		if want := []string{"k: rules mix text and number values"}; !slices.Equal(problems, want) {
			t.Fatalf("problems = %v, want %v", problems, want)
		}
	})
}
