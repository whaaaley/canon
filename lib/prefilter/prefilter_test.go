package prefilter

import (
	"math/rand/v2"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestFindMatchesRegexp(t *testing.T) {
	patterns := []string{
		`^const Version = ([0-9]+)$`,
		"(?:^|`)version = ([0-9]+)(?:$|`)",
		`(?s)var fields = map\[string\]bool\{(.*?)\n\}`,
		"(?s)(\\n- `title`.*?)\\n\\n",
		`"([a-z][a-z0-9_]*)": true`,
		"(?:^- |, | and )`([a-z][a-z0-9_]*)`",
		`var claimOps = map\[string\]bool\{([^}]*)\}`,
		"(?ms)^### Text\\n(.*?)^### Value\\n",
		"^\\|[ \\t]*`([^`\\n]+)`[ \\t]*\\|",
		`^(ab)c`,
		`^ab(c*)`,
		`^(a)$`,
		`\bword(s?)\b`,
		`x(y)z`,
		`(foo)\nbar`,
		`\A(ab)`,
		`(ab)\z`,
		`(?i)^(ab)`,
		`[^q]*(ab)`,
		"(?s)^section: (.*?)^END$",
		"^(�)",
		`^()`,
	}
	inputs := []string{"", "abc", "abc\nabc\nxabc", "ab\nab", "a\na\n", "words word\nsword", "xyz xyz\nxyz", "foo\nbar foo\nbar", "AB\nab", "abccc\nabc", "�\n\xff", "\n\n", "ab\r\nab", "section: a\nsection: b\nEND\nsection: c", "section: a\nsection: b\n"}
	for _, name := range []string{"prefilter.go", "prefilter_test.go"} {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		inputs = append(inputs, string(raw))
	}
	for _, pattern := range patterns {
		re := regexp.MustCompile("(?m)" + pattern)
		finder := mustCompile("(?m)" + pattern)
		for _, input := range inputs {
			for _, n := range []int{-1, 1, 2, 1025} {
				want := re.FindAllSubmatchIndex([]byte(input), n)
				got := finder.FindAllSubmatchIndex([]byte(input), n)
				if !slices.EqualFunc(got, want, slices.Equal[[]int]) {
					t.Fatalf("%q on %.40q (n=%d): got %v, want %v", pattern, input, n, got, want)
				}
			}
		}
	}
}

func TestFindSkipsAhead(t *testing.T) {
	for pattern, strategy := range map[string]string{
		`^const Version = ([0-9]+)$`:          "prefix",
		"(?ms)^### Text\\n(.*?)^### Value\\n": "prefix",
		"(?:^|`)version = ([0-9]+)(?:$|`)":    "lines",
		`\A(ab)`:                              "none",
		`(?s)x(.*)y`:                          "none",
	} {
		f := mustCompile("(?m)" + pattern)
		got := "none"
		if f.prefix != nil {
			got = "prefix"
		} else if f.lineNeed != nil {
			got = "lines"
		}
		if got != strategy {
			t.Errorf("%q uses %s, want %s", pattern, got, strategy)
		}
	}
}

func BenchmarkFindFailedRegion(b *testing.B) {
	input := []byte(strings.Repeat("section: x\n", 20000))
	f := mustCompile("(?ms)^section: (.*?)^END$")
	for b.Loop() {
		f.FindAllSubmatchIndex(input, -1)
	}
}

func TestFoldedMatchesRegexp(t *testing.T) {
	for _, pattern := range []string{"(?i)pastry", "(?i)kelvin", "(?i)ſide", "(?i)prévious", "(?i)abc�def"} {
		rx := regexp.MustCompile("(?m)" + pattern)
		claim, err := Compile("(?m)" + pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, input := range []string{"Paſtry", "KELVIN", "SIDE", "PRÉVIOUS", "abc\xffdef", "script", "elvin", "previous", "", "abcdefgh"} {
			if got, want := claim.Match([]byte(input)), rx.MatchString(input); got != want {
				t.Errorf("%q on %q: got %v, want %v", pattern, input, got, want)
			}
			if got, want := claim.Match([]byte(input)), rx.MatchString(input); got != want {
				t.Errorf("%q on bytes %q: got %v, want %v", pattern, input, got, want)
			}
		}
	}
}

func TestLineMatchesRegexp(t *testing.T) {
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
		claim, err := Compile("(?m)" + pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, input := range inputs {
			if got, want := claim.Match([]byte(input)), rx.MatchString(input); got != want {
				t.Errorf("%q on %q (lines=%q): got %v, want %v", pattern, input, claim.lineNeeds(), got, want)
			}
		}
	}
	for pattern, want := range map[string]bool{`\bstring\b`: true, `a.b`: true, `x\s+y`: false, `\Afoo`: false} {
		claim, _ := Compile("(?m)" + pattern)
		if (claim.lineNeeds() != nil) != want {
			t.Errorf("%q: lines = %q, want %v", pattern, claim.lineNeeds(), want)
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
		claim, err := Compile("(?m)" + pattern)
		if err != nil {
			t.Fatal(err)
		}
		for range 3000 {
			var b strings.Builder
			for range rng.IntN(14) {
				b.WriteString(tokens[rng.IntN(len(tokens))])
			}
			input := b.String()
			if got, want := claim.Match([]byte(input)), rx.MatchString(input); got != want {
				t.Fatalf("%q on %q (needs %q): got %v, want %v", pattern, input, claim.lineNeeds(), got, want)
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
		claim, err := Compile("(?m)" + pattern)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, need := range claim.lineNeeds() {
			got = append(got, string(need))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: needs %q, want %q", pattern, got, want)
		}
	}
}

func FuzzMatchesRegexp(f *testing.F) {
	for _, seed := range [][2]string{
		{"(?m)^func (\\w+)\\(", "func a(\nfunc b("},
		{"(?i)pastry", "PAſTRY"},
		{"(?i)pancake|waffle", "PANCAKE"},
		{"(?i)[İi]cd|xyz", "İcd"},
		{"(?m)(Kind|kind) ?== ?\"", "kind == \"x\""},
		{"(?ms)^a(.*?)^b$", "a\nx\nb"},
		{"\\Afoo", "foo\nfoo"},
		{"x\\s+y", "x\n y"},
		{"lit", "a lit b"},
		{"[ab][cd][ab][cd][ab]|xy", "acaca"},
	} {
		f.Add(seed[0], seed[1], 2)
	}
	f.Fuzz(func(t *testing.T, pattern, input string, n int) {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return
		}
		r := mustCompile(pattern)
		if got, want := r.Match([]byte(input)), re.MatchString(input); got != want {
			t.Fatalf("%q Match %q = %v, want %v", pattern, input, got, want)
		}
		n = n%4 - 1
		want := re.FindAllSubmatchIndex([]byte(input), n)
		got := r.FindAllSubmatchIndex([]byte(input), n)
		if !slices.EqualFunc(got, want, slices.Equal[[]int]) {
			t.Fatalf("%q FindAll %q n=%d = %v, want %v", pattern, input, n, got, want)
		}
	})
}

func TestEdgesMatchRegexp(t *testing.T) {
	cases := map[string][]string{
		"(?ms)^a(.)\\nZ":   {"ax\nY\nay\nZ", "ax\nZ", "ay"},
		"[a-p]?xyz":        {"axyz", "xyz", "qxy"},
		"[a-e][a-e]xyz":    {"abxyz", "xyz", "ffxyz"},
		"(?i)abcabd":       {"ABCABD", "abcabc abcabd", "abcab"},
		"(?i)aabaac":       {"AABAAC", "aabaab"},
		"(ab)+cd":          {"ababcd", "cd", "abcd"},
		"ab\\w+cd(e|f)gh":  {"abxcdegh", "abcdfgh", "ab cdegh"},
		"(x|y)\\d+(zz|ww)": {"x1zz", "y22ww", "xzz"},
		"abc\\w+|\\w":      {"abcd", "z", " "},
		"ab()cd":           {"abcd", "ab cd"},
	}
	for pattern, inputs := range cases {
		re := regexp.MustCompile(pattern)
		r := mustCompile(pattern)
		if r.NumSubexp() != re.NumSubexp() {
			t.Fatalf("%q: NumSubexp %d, want %d", pattern, r.NumSubexp(), re.NumSubexp())
		}
		for _, input := range inputs {
			if got, want := r.Match([]byte(input)), re.MatchString(input); got != want {
				t.Fatalf("%q Match %q = %v, want %v", pattern, input, got, want)
			}
			got, want := r.FindAllSubmatchIndex([]byte(input), -1), re.FindAllSubmatchIndex([]byte(input), -1)
			if !slices.EqualFunc(got, want, slices.Equal[[]int]) {
				t.Fatalf("%q FindAll %q = %v, want %v", pattern, input, got, want)
			}
		}
	}
}

func TestCompileRefuses(t *testing.T) {
	if _, err := Compile("(a"); err == nil {
		t.Fatal("Compile accepted an unclosed group")
	}
}

func TestLiteralMatchesRegexp(t *testing.T) {
	for _, text := range []string{"panic(", "a.b", "", "x\ny"} {
		re := regexp.MustCompile(regexp.QuoteMeta(text))
		r := Literal(text)
		for _, input := range []string{"", "panic(1)", "a.b", "axb", "x\ny\n", "x y"} {
			if got, want := r.Match([]byte(input)), re.MatchString(input); got != want {
				t.Fatalf("Literal(%q) Match %q = %v, want %v", text, input, got, want)
			}
			got, want := r.FindAllSubmatchIndex([]byte(input), -1), re.FindAllSubmatchIndex([]byte(input), -1)
			if !slices.EqualFunc(got, want, slices.Equal[[]int]) {
				t.Fatalf("Literal(%q) FindAll %q = %v, want %v", text, input, got, want)
			}
		}
	}
}

func TestFindAllKeepsAQuoteRunningToTheEnd(t *testing.T) {
	for _, pattern := range []string{`(?m)^f\Q`, `(?m)^f\Q)`} {
		re := regexp.MustCompile(pattern)
		got := mustCompile(pattern).FindAllSubmatchIndex([]byte("f\nf)"), -1)
		if want := re.FindAllSubmatchIndex([]byte("f\nf)"), -1); !slices.EqualFunc(got, want, slices.Equal[[]int]) {
			t.Errorf("%q FindAll = %v, want %v", pattern, got, want)
		}
	}
}

func TestFoldedSearchOnRepetitiveText(t *testing.T) {
	pattern := "(?i)" + strings.Repeat("a", 19) + "b"
	re := regexp.MustCompile(pattern)
	for _, input := range []string{strings.Repeat("a", 4096), strings.Repeat("A", 4096) + "b", strings.Repeat("a", 100) + "x" + strings.Repeat("a", 19) + "B"} {
		if got, want := mustCompile(pattern).Match([]byte(input)), re.MatchString(input); got != want {
			t.Errorf("%q Match of %d bytes = %v, want %v", pattern, len(input), got, want)
		}
	}
}

func mustCompile(pattern string) *Regexp {
	r, err := Compile(pattern)
	if err != nil {
		panic(err)
	}
	return r
}

func TestFoldedSkipsWithoutMatching(t *testing.T) {
	for pattern, text := range map[string]string{
		"(?i)pastry":                       "past, stry and try",
		"(?i)kitchen":                      "itchen",
		"(?i)pancake|waffle":               "a plain page",
		"(?i)\\bpan ?cakes?|waffle":        "pan, cake and waf",
		"(?i)(?:^|\\s+)(?:pan|pot)\\s+lid": "a lid",
		"(?i)[ab]cd|xyz":                   "cd, ac and xy",
		"(?i)older[ ](sheet|page)":         "an old page",
		"ABC(?i:kitchen)":                  "kitchen",
		"(?i)crème brûlée":                 "a br and a cr",
		"(?i)\u017fide|x[k]y|[s]un":        "ide and xy",
	} {
		re := mustCompile("(?m)" + pattern)
		if re.Match([]byte(text)) {
			t.Errorf("%q matches %q", pattern, text)
		}
		if re.plain.Load() != nil {
			t.Errorf("%q ran on %q, which holds no text it needs", pattern, text)
		}
	}
}

func TestFoldedSetsMatchRegexp(t *testing.T) {
	inputs := []string{"PANCAKE", "pan cakes", "WAFFLE", "pan\ncake", "PANCA\u212aE", "WAFFLES", "pan\n\nlid", "POT LID", "acd", "BCD", "xYz", "x\u212ay", "\u017fide", "side", "\u017fun", "pa\u017ftry", "older page", "OLDER SHEET", "Crème BRÛLÉE", "Écd", "èCD", "İcd", "Waffle", "waffle", "no match", ""}
	for _, pattern := range []string{"(?i)pancake|waffle", "(?i)\\bpan ?cakes?|waffle", "(?i)(?:^|\\s+)(?:pan|pot)\\s+lid", "(?i)[ab]cd|xyz", "(?i)[éè]cd|xyz", "(?i)[İi]cd|xyz", "(?i)older[ ](sheet|page)", "(?i)crème brûlée", "(?i)\u017fide|x[k]y|[s]un", "(?i)pastry|é", "Waffle|(?i)pancake"} {
		rx, re := regexp.MustCompile("(?m)"+pattern), mustCompile("(?m)"+pattern)
		for _, input := range inputs {
			if got, want := re.Match([]byte(input)), rx.MatchString(input); got != want {
				t.Errorf("%q on %q: got %v, want %v", pattern, input, got, want)
			}
		}
	}
}

func TestFoldedRunsOnLettersBeyondASCII(t *testing.T) {
	for pattern, text := range map[string]string{
		"(?i)pastry":        "a \u017f alone",
		"(?i)kitchen":       "a \u212a alone",
		"(?i)pancake|sauce": "a \u212a alone",
		"(?i)sauce|waffle":  "a \u017f alone",
	} {
		re := mustCompile("(?m)" + pattern)
		if re.Match([]byte(text)) {
			t.Errorf("%q matches %q", pattern, text)
		}
		if re.plain.Load() == nil {
			t.Errorf("%q never ran on %q", pattern, text)
		}
	}
}
