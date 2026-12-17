package text

import (
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func compiled(t *testing.T, op Op, value string) *Claim {
	t.Helper()
	c, err := Compile(op, value)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestHolds(t *testing.T) {
	cases := []struct {
		name  string
		op    Op
		value string
		text  string
		holds bool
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
		{"matches reads an invalid byte as a pattern's replacement character", "matches", "a\uFFFDb", "a\xffb", true},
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

func TestClash(t *testing.T) {
	cases := []struct {
		name    string
		reqOp   Op
		req     string
		forbOp  Op
		forb    string
		verdict Verdict
	}{
		{"clashes on the same text required and forbidden", "contains", "foo", "not contains", "foo", Clashes},
		{"clashes on a pattern forbidding every text required", "contains", "foo", "not matches", "f.o", Clashes},
		{"escapes a forbidden text the required one does not need", "contains", "foo", "not contains", "bar", Escapes},
		{"clashes on a line start required and the letter forbidden", "matches", "^a", "not matches", "a", Clashes},
		{"escapes a line start forbidden when the letter can sit mid-line", "matches", "a", "not matches", "^a", Escapes},
		{"clashes on a bounded word and the word forbidden", "matches", `\bfoo\b`, "not contains", "foo", Clashes},
		{"escapes a forbidden bounded word inside a longer word", "contains", "foo", "not matches", `\bfoo\b`, Escapes},
		{"escapes a line end forbidden as the text end", "matches", "a$", "not matches", `a\z`, Escapes},
		{"escapes a case-blind required text against an exact one", "matches", "(?i)foo", "not contains", "foo", Escapes},
		{"clashes on a text start required and a line start forbidden", "matches", `\Aa`, "not matches", "^a", Clashes},
		{"escapes a text start forbidden when a later line starts with the letter", "matches", "^a", "not matches", `\Aa`, Escapes},
		{"clashes on a letter inside a word required and the letter forbidden", "matches", `\Ba`, "not contains", "a", Clashes},
		{"escapes a forbidden letter inside a word when it can start one", "matches", `\ba`, "not matches", `\Ba`, Escapes},
		{"clashes through a repeated assertion", "matches", "(?:^)*a", "not contains", "a", Clashes},
		{"clashes on a quoted pattern and its text forbidden", "matches", `\Qfoo`, "not contains", "foo", Clashes},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			required, forbidden := compiled(t, tc.reqOp, tc.req), compiled(t, tc.forbOp, tc.forb)

			verdict, witness := Clash(required, forbidden)

			if verdict != tc.verdict {
				t.Fatalf("verdict = %v, want %v", verdict, tc.verdict)
			}
			if verdict == Clashes && !required.Holds(witness) {
				t.Fatalf("witness %q does not satisfy the required claim", witness)
			}
		})
	}

	t.Run("gives the shortest text the required pattern needs as the example", func(t *testing.T) {
		required, forbidden := compiled(t, "matches", "zyx"), compiled(t, "not matches", "y")

		verdict, witness := Clash(required, forbidden)

		if verdict != Clashes || witness != "zyx" {
			t.Fatalf("Clash = %v, %q, want Clashes, \"zyx\"", verdict, witness)
		}
	})

	t.Run("leaves a pair undecided past the search limit", func(t *testing.T) {
		wide := "(a|b)*a" + strings.Repeat("(a|b)", 24)
		required, forbidden := compiled(t, "matches", wide), compiled(t, "not matches", "(a|b)*b"+strings.Repeat("(a|b)", 24))

		verdict, _ := Clash(required, forbidden)

		if verdict != Undecided {
			t.Fatalf("verdict = %v, want Undecided", verdict)
		}
	})

	t.Run("escapes through the required claim's own text where the pair's search would pass its limit", func(t *testing.T) {
		required, forbidden := compiled(t, "contains", strings.Repeat("a", 40)), compiled(t, "not matches", "(a|b)*b"+strings.Repeat("(a|b)", 24))

		verdict, _ := Clash(required, forbidden)

		if verdict != Escapes {
			t.Fatalf("verdict = %v, want Escapes", verdict)
		}
	})

	t.Run("settles a pair whose every state is costly", func(t *testing.T) {
		required := compiled(t, "matches", `(?s)pub\(crate\) enum Check \{\s*Command \{ run: String, output: Option<String> \},\s*Exists \{ path: String \},\s*Updated \{ path: String \},\s*Build \{ run: String, output: Option<String> \},\s*Verdict \{\},\s*\}`)
		forbidden := compiled(t, "not matches", `(?s)request_folder\(\)[^\n]{0,80}\n?[^\n]{0,80}\.parent\(\)`)
		done := make(chan Verdict, 1)

		go func() {
			verdict, _ := Clash(required, forbidden)
			done <- verdict
		}()

		select {
		case verdict := <-done:
			if verdict == Clashes {
				t.Fatalf("verdict = Clashes, want Escapes or Undecided")
			}
		case <-time.After(30 * time.Second):
			t.Fatal("Clash did not return within 30 seconds")
		}
	})

	t.Run("decides two literal claims by whether the forbidden text is part of the required one", func(t *testing.T) {
		long := strings.Repeat("the rules are consistent and ", 40)
		required := compiled(t, "contains", long)

		inside, witness := Clash(required, compiled(t, "not contains", "consistent and the rules"))
		outside, _ := Clash(required, compiled(t, "not contains", "inconsistent"))

		if inside != Clashes || !required.Holds(witness) {
			t.Fatalf("inside = %v with witness %q, want Clashes with a witness holding the required text", inside, witness)
		}
		if outside != Escapes {
			t.Fatalf("outside = %v, want Escapes", outside)
		}
	})

	t.Run("returns identical results across repeated Empty and Clash calls on one claim", func(t *testing.T) {
		empty := compiled(t, "matches", "^a^")
		if !empty.Empty() || !empty.Empty() {
			t.Fatal("empty claim did not stay empty across repeated calls")
		}

		required := compiled(t, "matches", "zyx")
		if required.Empty() || required.Empty() {
			t.Fatal("non-empty claim reported empty")
		}
		forbClash := compiled(t, "not matches", "y")
		forbEscape := compiled(t, "not matches", "w")
		for range 2 {
			if v, w := Clash(required, forbClash); v != Clashes || w != "zyx" {
				t.Fatalf("Clash(clashing) = %v, %q, want Clashes, \"zyx\"", v, w)
			}
			if v, _ := Clash(required, forbEscape); v != Escapes {
				t.Fatalf("Clash(escaping) = %v, want Escapes", v)
			}
		}
	})
}

func TestExactSubset(t *testing.T) {
	a, err := CompileExact(`src/[^/]*\.go`)
	if err != nil {
		t.Fatal(err)
	}
	b, err := CompileExact(`src(?:/.*)?`)
	if err != nil {
		t.Fatal(err)
	}
	empty, err := CompileExact(`^a^`)
	if err != nil {
		t.Fatal(err)
	}
	if !a.Subset(b) || !a.Subset(b) {
		t.Fatal("a.Subset(b) = false, want true")
	}
	if b.Subset(a) {
		t.Fatal("b.Subset(a) = true, want false")
	}
	if !a.Subset(a) {
		t.Fatal("a.Subset(a) = false, want true")
	}
	if empty.Subset(b) || empty.Subset(empty) {
		t.Fatal("empty exact language reported subset")
	}
}

func TestFoldedPrefilterMatchesRegexp(t *testing.T) {
	for _, pattern := range []string{"(?i)pastry", "(?i)kelvin", "(?i)ſide", "(?i)prévious", "(?i)abc�def"} {
		rx := regexp.MustCompile("(?m)" + pattern)
		claim, err := Compile("not matches", pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, input := range []string{"Paſtry", "KELVIN", "SIDE", "PRÉVIOUS", "abc\xffdef", "script", "elvin", "previous", "", "abcdefgh"} {
			if got, want := claim.Holds(input), rx.MatchString(input); got != want {
				t.Errorf("%q on %q: got %v, want %v", pattern, input, got, want)
			}
			if got, want := claim.HoldsBytes([]byte(input)), rx.MatchString(input); got != want {
				t.Errorf("%q on bytes %q: got %v, want %v", pattern, input, got, want)
			}
		}
	}
}

func TestLinePrefilterMatchesRegexp(t *testing.T) {
	patterns := []string{
		`[\t(,] ?([Kk]ind|[Oo]p|[Ss]cope|[Ss]ide)(, \w+)* string\b`,
		`\b([Kk]ind|[Oo]p) ?[!=]= ?"`,
		`^func \w+\(`,
		`string$`,
		`\bstring\b`,
		`a.b`,
		`x\s+y`,
		`\Afoo`,
	}
	inputs := []string{
		"", "string", "\tKind string\n", "x\n\tKind string", "func f(op string) {}", "op Op, value string",
		"kind == \"dir\"\n", "firstOp == \"/**\"", "a\nb", "axb\n", "x\ny", "x \n y",
		"foo\nfunc main(\n", "nofunc f(", "the string\nis\nstringy", "strings\nstring", "\r\nstring\r\n", "foo bar",
	}
	for _, pattern := range patterns {
		rx := regexp.MustCompile("(?m)" + pattern)
		claim, err := Compile(NotMatches, pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, input := range inputs {
			if got, want := claim.HoldsBytes([]byte(input)), rx.MatchString(input); got != want {
				t.Errorf("%q on %q (lines=%v): got %v, want %v", pattern, input, claim.lines, got, want)
			}
		}
	}
	for pattern, want := range map[string]bool{`\bstring\b`: true, `a.b`: true, `x\s+y`: false, `\Afoo`: false} {
		claim, _ := Compile(NotMatches, pattern)
		if claim.lines != want {
			t.Errorf("%q: lines = %v, want %v", pattern, claim.lines, want)
		}
	}
}

func TestNeededSetLinesMatchRegexp(t *testing.T) {
	patterns := []string{
		`[\t(,] ?([Kk]ind|[Oo]p|[Ss]cope|[Ss]ide)(, \w+)* string\b`,
		`\b([Kk]ind|[Oo]p|[Ss]cope|[Ss]ide) ?[!=]= ?"`,
		`(Kind|kind) ?== ?"`,
		`^(op|Op)\b`,
		`x(ab|cd)+y`,
		`[ab]{2,3}c`,
		`(a|b)?string$`,
		`\bkind\b`,
		`(==|!=)"`,
	}
	tokens := []string{"Kind", "kind", "op", "Op", "Scope", "side", " ", "==", "!=", `"`, "\n", "\t", "(", ",", " string", "string", "x", "ab", "cd", "y", "c", "a", "b", "=", "\r"}
	rng := rand.New(rand.NewPCG(1, 2))
	for _, pattern := range patterns {
		rx := regexp.MustCompile("(?m)" + pattern)
		claim, err := Compile(NotMatches, pattern)
		if err != nil {
			t.Fatal(err)
		}
		for range 3000 {
			var b strings.Builder
			for range rng.IntN(14) {
				b.WriteString(tokens[rng.IntN(len(tokens))])
			}
			input := b.String()
			if got, want := claim.HoldsBytes([]byte(input)), rx.MatchString(input); got != want {
				t.Fatalf("%q on %q (needs %q): got %v, want %v", pattern, input, claim.needs, got, want)
			}
		}
	}
}

func TestNeededSetPicksRareTexts(t *testing.T) {
	cases := map[string][]string{
		`\b([Kk]ind|[Oo]p) ?[!=]= ?"`: {` != "`, ` !="`, ` == "`, ` =="`, `!= "`, `!="`, `== "`, `=="`},
		`(Kind|kind)\.x`:              {"Kind.x", "kind.x"},
		`fmt\.Print(ln|f)?\(`:         {"fmt.Print(", "fmt.Printf(", "fmt.Println("},
	}
	for pattern, want := range cases {
		claim, err := Compile(NotMatches, pattern)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, need := range claim.needs {
			got = append(got, string(need))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: needs %q, want %q", pattern, got, want)
		}
	}
}

func TestExactMeets(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{`src/[^/]*\.go`, `src/a.\.go`, true},
		{`src/[^/]*\.go`, `src/[^/]*\.md`, false},
		{`a+`, `b+`, false},
		{`(ab)+`, `a(ba)*b`, true},
	}
	for _, c := range cases {
		a, errA := CompileExact(c.a)
		b, errB := CompileExact(c.b)
		if errA != nil || errB != nil {
			t.Fatal(errA, errB)
		}
		_, meets, decided := a.Meets(b)
		if !decided || meets != c.want {
			t.Errorf("%s meets %s = %v (decided %v), want %v", c.a, c.b, meets, decided, c.want)
		}
	}
}
