package claims

import (
	"strings"
	"testing"
	"time"

	"github.com/whaaaley/decide/src/decisions"
)

func compiled(t *testing.T, op, value string) *Claim {
	t.Helper()
	c, err := Compile(decisions.Claim{Op: op, Value: value})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestHolds(t *testing.T) {
	cases := []struct {
		name      string
		op, value string
		text      string
		holds     bool
	}{
		{"contains holds on text holding it", "contains", "foo", "xfooy", true},
		{"contains fails on text without it", "contains", "foo", "bar", false},
		{"matches reads ^ at a line start", "matches", "^b", "a\nb", true},
		{"matches fails ^ inside a line", "matches", "^b", "ab", false},
		{"contains reads an invalid byte as the replacement character", "contains", "\uFFFD", "a\xffb", true},
		{"not contains holds a replacement character an invalid byte stands for", "not contains", "\uFFFD", "a\xffb", true},
		{"contains finds a plain text beside an invalid byte", "contains", "b", "a\xffb", true},
		{"matches holds a pattern's literal word in its own case", "matches", `^\s*require[\s(]`, "  require(", true},
		{"matches fails a pattern whose literal word the text holds in another case", "matches", `^\s*require[\s(]`, "  Require(", false},
		{"matches ignoring case holds its word in another case", "matches", "(?i)legacy", "LEGACY code", true},
		{"matches ignoring case fails on text without its word", "matches", "(?i)legacy", "modern code", false},
		{"matches ignoring case holds k as the Kelvin sign", "matches", "(?i)kelvin", "Kelvin", true},
		{"matches ignoring case holds s as the long s", "matches", "(?i)use", "uſe", true},
		{"matches reads an invalid byte as a pattern's replacement character", "matches", "a�b", "a\xffb", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := compiled(t, tc.op, tc.value).Holds(tc.text); got != tc.holds {
				t.Fatalf("Holds(%q) = %v, want %v", tc.text, got, tc.holds)
			}
		})
	}
}

func TestEmpty(t *testing.T) {
	t.Run("reports a pattern no text matches", func(t *testing.T) {
		if !compiled(t, "matches", "^a^").Empty() {
			t.Fatal("^a^ matches some text")
		}
	})

	t.Run("passes a pattern some text matches", func(t *testing.T) {
		if compiled(t, "matches", "a").Empty() {
			t.Fatal("a matches no text")
		}
	})
}

func TestContradiction(t *testing.T) {
	cases := []struct {
		name         string
		reqOp, req   string
		forbOp, forb string
		verdict      Verdict
	}{
		{"contradicts the same text required and forbidden", "contains", "foo", "not contains", "foo", Contradicts},
		{"contradicts a pattern forbidding every text required", "contains", "foo", "not matches", "f.o", Contradicts},
		{"escapes a forbidden text the required one does not need", "contains", "foo", "not contains", "bar", Escapes},
		{"contradicts a line start required and the letter forbidden", "matches", "^a", "not matches", "a", Contradicts},
		{"escapes a line start forbidden when the letter can sit mid-line", "matches", "a", "not matches", "^a", Escapes},
		{"contradicts a bounded word and the word forbidden", "matches", `\bfoo\b`, "not contains", "foo", Contradicts},
		{"escapes a forbidden bounded word inside a longer word", "contains", "foo", "not matches", `\bfoo\b`, Escapes},
		{"escapes a line end forbidden as the text end", "matches", "a$", "not matches", `a\z`, Escapes},
		{"escapes a case-blind required text against an exact one", "matches", "(?i)foo", "not contains", "foo", Escapes},
		{"contradicts a text start required and a line start forbidden", "matches", `\Aa`, "not matches", "^a", Contradicts},
		{"escapes a text start forbidden when a later line starts with the letter", "matches", "^a", "not matches", `\Aa`, Escapes},
		{"contradicts a letter inside a word required and the letter forbidden", "matches", `\Ba`, "not contains", "a", Contradicts},
		{"escapes a forbidden letter inside a word when it can start one", "matches", `\ba`, "not matches", `\Ba`, Escapes},
		{"contradicts through a repeated assertion", "matches", "(?:^)*a", "not contains", "a", Contradicts},
		{"contradicts a quoted pattern and its text forbidden", "matches", `\Qfoo`, "not contains", "foo", Contradicts},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			required, forbidden := compiled(t, tc.reqOp, tc.req), compiled(t, tc.forbOp, tc.forb)

			verdict, witness := Contradiction(required, forbidden)

			if verdict != tc.verdict {
				t.Fatalf("verdict = %v, want %v", verdict, tc.verdict)
			}
			if verdict == Contradicts && !required.Holds(witness) {
				t.Fatalf("witness %q does not satisfy the required claim", witness)
			}
		})
	}

	t.Run("gives the shortest text the required pattern needs as the example", func(t *testing.T) {
		required, forbidden := compiled(t, "matches", "zyx"), compiled(t, "not matches", "y")

		verdict, witness := Contradiction(required, forbidden)

		if verdict != Contradicts || witness != "zyx" {
			t.Fatalf("Contradiction = %v, %q, want Contradicts, \"zyx\"", verdict, witness)
		}
	})

	t.Run("leaves a pair undecided past the search limit", func(t *testing.T) {
		wide := "(a|b)*a" + strings.Repeat("(a|b)", 24)
		required, forbidden := compiled(t, "matches", wide), compiled(t, "not matches", "(a|b)*b"+strings.Repeat("(a|b)", 24))

		verdict, _ := Contradiction(required, forbidden)

		if verdict != Undecided {
			t.Fatalf("verdict = %v, want Undecided", verdict)
		}
	})

	t.Run("escapes through the required claim's own text where the pair's search would pass its limit", func(t *testing.T) {
		required, forbidden := compiled(t, "contains", strings.Repeat("a", 40)), compiled(t, "not matches", "(a|b)*b"+strings.Repeat("(a|b)", 24))

		verdict, _ := Contradiction(required, forbidden)

		if verdict != Escapes {
			t.Fatalf("verdict = %v, want Escapes", verdict)
		}
	})

	t.Run("settles a pair whose every state is costly, as tooling/saga's log holds", func(t *testing.T) {
		required := compiled(t, "matches", `(?s)pub\(crate\) enum Check \{\s*Command \{ run: String, output: Option<String> \},\s*Exists \{ path: String \},\s*Updated \{ path: String \},\s*Build \{ run: String, output: Option<String> \},\s*Verdict \{\},\s*\}`)
		forbidden := compiled(t, "not matches", `(?s)request_folder\(\)[^\n]{0,80}\n?[^\n]{0,80}\.parent\(\)`)
		done := make(chan Verdict, 1)

		go func() {
			verdict, _ := Contradiction(required, forbidden)
			done <- verdict
		}()

		select {
		case verdict := <-done:
			if verdict == Contradicts {
				t.Fatalf("verdict = Contradicts, want Escapes or Undecided")
			}
		case <-time.After(30 * time.Second):
			t.Fatal("Contradiction did not return within 30 seconds")
		}
	})

	t.Run("decides two literal claims by whether the forbidden text is part of the required one", func(t *testing.T) {
		long := strings.Repeat("the log is consistent and ", 40)
		required := compiled(t, "contains", long)

		inside, witness := Contradiction(required, compiled(t, "not contains", "consistent and the log"))
		outside, _ := Contradiction(required, compiled(t, "not contains", "inconsistent"))

		if inside != Contradicts || !required.Holds(witness) {
			t.Fatalf("inside = %v with witness %q, want Contradicts with a witness holding the required text", inside, witness)
		}
		if outside != Escapes {
			t.Fatalf("outside = %v, want Escapes", outside)
		}
	})
}
