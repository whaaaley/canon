package value

import (
	"slices"
	"testing"
)

func rule(key string, op Op, val any) Rule {
	return Rule{Key: key, Op: op, Value: val}
}

func TestConflicting(t *testing.T) {
	cases := []struct {
		name     string
		a, b     Rule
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
		{"reports = at a <", rule("k", "=", int64(80)), rule("k", "<", int64(80)), true},
		{"passes = below a <", rule("k", "=", int64(79)), rule("k", "<", int64(80)), false},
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
			entries := []Entry{
				{Name: "r1", Values: []Rule{c.a}},
				{Name: "r2", Values: []Rule{c.b}},
			}

			got := Conflicting(entries, nil)

			if c.conflict && !slices.Equal(got, []string{"r1", "r2"}) {
				t.Fatalf("Conflicting = %v, want [r1 r2]", got)
			}
			if !c.conflict && got != nil {
				t.Fatalf("Conflicting = %v, want nil", got)
			}
		})
	}

	t.Run("reports three rules that conflict only together on a key with values", func(t *testing.T) {
		entries := []Entry{
			{Name: "r1", Values: []Rule{rule("db.engine", "!=", "sqlite")}},
			{Name: "r2", Values: []Rule{rule("db.engine", "!=", "postgres")}},
			{Name: "r3", Values: []Rule{rule("db.engine", "!=", "mysql")}},
		}

		got := Conflicting(entries, []any{"sqlite", "postgres", "mysql"})

		if want := []string{"r1", "r2", "r3"}; !slices.Equal(got, want) {
			t.Fatalf("Conflicting = %v, want %v", got, want)
		}
	})

	t.Run("passes != rules leaving one value of the key's values", func(t *testing.T) {
		entries := []Entry{
			{Name: "r1", Values: []Rule{rule("db.engine", "!=", "sqlite")}},
			{Name: "r2", Values: []Rule{rule("db.engine", "!=", "postgres")}},
		}

		if got := Conflicting(entries, []any{"sqlite", "postgres", "mysql"}); got != nil {
			t.Fatalf("Conflicting = %v, want nil", got)
		}
	})

	t.Run("reports one rule whose own bounds clash", func(t *testing.T) {
		entries := []Entry{
			{Name: "r1", Values: []Rule{rule("k", ">=", int64(80)), rule("k", "<=", int64(50))}},
		}

		if got := Conflicting(entries, nil); !slices.Equal(got, []string{"r1"}) {
			t.Fatalf("Conflicting = %v, want [r1]", got)
		}
	})

	t.Run("reports not in excluding both bools", func(t *testing.T) {
		entries := []Entry{
			{Name: "r1", Values: []Rule{rule("k", "not in", []any{true, false})}},
		}

		if got := Conflicting(entries, nil); !slices.Equal(got, []string{"r1"}) {
			t.Fatalf("Conflicting = %v, want [r1]", got)
		}
	})
}

func TestAllowsAndMixedType(t *testing.T) {
	t.Run("formats allows for single and multi-rule entries", func(t *testing.T) {
		entries := []Entry{
			{Name: "r1", Values: []Rule{rule("test.coverage", ">=", int64(80))}},
			{Name: "r2", Values: []Rule{rule("test.coverage", "<=", int64(50))}},
		}

		got := Allows(entries, []string{"r1", "r2"})

		if want := "r1 allows >= 80, r2 allows <= 50"; got != want {
			t.Fatalf("Allows = %q, want %q", got, want)
		}
	})

	t.Run("formats string and list values in allows", func(t *testing.T) {
		entries := []Entry{
			{Name: "r4", Values: []Rule{rule("db.engine", "=", "sqlite")}},
			{Name: "r9", Values: []Rule{rule("db.engine", "in", []any{"postgres", "mysql"})}},
		}

		got := Allows(entries, []string{"r4", "r9"})

		if want := `r4 allows = "sqlite", r9 allows in ["postgres", "mysql"]`; got != want {
			t.Fatalf("Allows = %q, want %q", got, want)
		}
	})

	t.Run("reports mixed text and number rules", func(t *testing.T) {
		entries := []Entry{
			{Name: "r1", Values: []Rule{rule("k", "=", "eighty")}},
			{Name: "r2", Values: []Rule{rule("k", ">=", int64(80))}},
		}

		got := MixedType("k", entries)

		if want := "k: rules mix text and number values"; got != want {
			t.Fatalf("MixedType = %q, want %q", got, want)
		}
	})
}

func TestKindOf(t *testing.T) {
	cases := []struct {
		name  string
		value any
		want  Type
	}{
		{"names text", "sqlite", "text"},
		{"names an integer a number", int64(80), "number"},
		{"names a float a number", float64(0.5), "number"},
		{"names a bool", true, "bool"},
		{"names a list nothing", []any{"a"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := KindOf(c.value); got != c.want {
				t.Fatalf("KindOf(%v) = %q, want %q", c.value, got, c.want)
			}
		})
	}
}

func TestUnlisted(t *testing.T) {
	key := Key{Scope: "project", Values: []any{"sqlite", "postgres"}}

	t.Run("returns the values a rule names outside the key's values", func(t *testing.T) {
		got := Unlisted(rule("db.engine", "in", []any{"sqlite", "mysql"}), key)

		if !slices.Equal(got, []any{"mysql"}) {
			t.Fatalf("Unlisted = %v, want [mysql]", got)
		}
	})

	t.Run("returns nothing for a value the key lists", func(t *testing.T) {
		if got := Unlisted(rule("db.engine", "=", "sqlite"), key); got != nil {
			t.Fatalf("Unlisted = %v, want nil", got)
		}
	})

	t.Run("returns nothing for a key with no values", func(t *testing.T) {
		if got := Unlisted(rule("db.engine", "=", "mysql"), Key{Scope: "project"}); got != nil {
			t.Fatalf("Unlisted = %v, want nil", got)
		}
	})
}

func TestCannotHold(t *testing.T) {
	cases := []struct {
		name string
		ids  []string
		want string
	}{
		{"names one rule as one that cannot hold", []string{"r1"}, "r1 cannot hold"},
		{"joins two rules with and", []string{"r1", "r2"}, "r1 and r2 cannot both hold"},
		{"joins three rules with commas and a final and", []string{"r1", "r2", "r3"}, "r1, r2 and r3 cannot all hold"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := CannotHold(c.ids); got != c.want {
				t.Fatalf("CannotHold(%v) = %q, want %q", c.ids, got, c.want)
			}
		})
	}
}

func TestAllowsSeveralRules(t *testing.T) {
	t.Run("joins one rule's several value rules with and", func(t *testing.T) {
		entries := []Entry{
			{Name: "r1", Values: []Rule{rule("k", ">=", int64(80)), rule("k", "<=", int64(90))}},
			{Name: "r2", Values: []Rule{rule("k", "<=", int64(50))}},
		}

		got := Allows(entries, []string{"r1", "r2"})

		if want := "r1 allows >= 80 and <= 90, r2 allows <= 50"; got != want {
			t.Fatalf("Allows = %q, want %q", got, want)
		}
	})
}

func TestConflictingSmallest(t *testing.T) {
	t.Run("leaves out a rule the clash does not need", func(t *testing.T) {
		entries := []Entry{
			{Name: "r1", Values: []Rule{rule("k", ">=", int64(80))}},
			{Name: "r2", Values: []Rule{rule("k", "<=", int64(100))}},
			{Name: "r3", Values: []Rule{rule("k", "<=", int64(50))}},
		}

		if got := Conflicting(entries, nil); !slices.Equal(got, []string{"r1", "r3"}) {
			t.Fatalf("Conflicting = %v, want [r1 r3]", got)
		}
	})
}
