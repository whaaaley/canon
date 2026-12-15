package text

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestFinderMatchesRegexp(t *testing.T) {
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
	for _, name := range []string{"README.md", "REFERENCE.md", "canon.toml", "src/rules/rules.go"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", name))
		if err != nil {
			t.Fatal(err)
		}
		inputs = append(inputs, string(raw))
	}
	for _, pattern := range patterns {
		re := regexp.MustCompile("(?m)" + pattern)
		finder := MustCompileFinder("(?m)" + pattern)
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

func TestFinderSkipsAhead(t *testing.T) {
	for pattern, strategy := range map[string]string{
		`^const Version = ([0-9]+)$`:          "prefix",
		"(?ms)^### Text\\n(.*?)^### Value\\n": "prefix",
		"(?:^|`)version = ([0-9]+)(?:$|`)":    "lines",
		`\A(ab)`:                              "none",
		`(?s)x(.*)y`:                          "none",
	} {
		f := MustCompileFinder("(?m)" + pattern)
		got := "none"
		if f.prefix != nil {
			got = "prefix"
		} else if f.need != nil {
			got = "lines"
		}
		if got != strategy {
			t.Errorf("%q uses %s, want %s", pattern, got, strategy)
		}
	}
}

// A failed candidate of a pattern spanning lines must not make each later candidate rescan the rest of the text.
func BenchmarkFinderFailedRegion(b *testing.B) {
	input := []byte(strings.Repeat("section: x\n", 20000))
	f := MustCompileFinder("(?ms)^section: (.*?)^END$")
	for b.Loop() {
		f.FindAllSubmatchIndex(input, -1)
	}
}
