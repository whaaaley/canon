package rules

import (
	"slices"
	"strings"
	"testing"

	"github.com/whaaaley/canon/src/testtree"
)

const header4 = "version = 4\nignore = []\nuses = []\n[keys]\n"

const legacy = "[patterns.legacy]\nregex = '(?i)legacy'\nhits = [\"legacy fields\"]\nmisses = [\"legal paths\"]\n"

const usesLegacy = "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = \"reason\"\nclaims = [{ op = \"not matches\", pattern = \"legacy\" }]\n"

func TestLoadReadsNamedPatterns(t *testing.T) {
	root := testtree.With(t, map[string]string{FileName: header4 + legacy + usesLegacy})
	file, problems, err := Load(root)
	if err != nil || len(problems) != 0 {
		t.Fatalf("err %v, problems %q", err, problems)
	}
	want := Pattern{Name: "legacy", Regex: "(?i)legacy", Hits: []string{"legacy fields"}, Misses: []string{"legal paths"}}
	got := file.Patterns["legacy"]
	if got.Name != want.Name || got.Regex != want.Regex || !slices.Equal(got.Hits, want.Hits) || !slices.Equal(got.Misses, want.Misses) {
		t.Fatalf("pattern = %+v, want %+v", got, want)
	}
	claim := file.Rules[0].Claims[0]
	if claim.Pattern != "legacy" || claim.Value != "(?i)legacy" {
		t.Fatalf("claim = %+v, want pattern legacy resolved to its regex", claim)
	}
}

func TestLoadReadsVersion4Only(t *testing.T) {
	_, err := load(t, strings.Replace(header4, "version = 4", "version = 3", 1)+rule)
	if got := refusal(t, err); !strings.Contains(got, "this canon reads version 4") || !strings.Contains(got, "[patterns]") {
		t.Fatalf("refusal %q, want one naming version 4 and [patterns]", got)
	}
}

func TestLoadReportsNamedPatternProblems(t *testing.T) {
	claimWith := func(entry string) string {
		return "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = \"reason\"\nclaims = [" + entry + "]\n"
	}
	cases := []struct {
		name, text, want string
	}{
		{"patterns not a table", "\x00patterns = 1\n" + usesLegacy, "patterns must be a table"},
		{"entry not a table", "[patterns]\nlegacy = 1\n" + usesLegacy, "patterns.legacy must be a table"},
		{"bad name", strings.Replace(legacy, "patterns.legacy", "patterns.Legacy_Words", 1) + usesLegacy, "patterns.Legacy_Words: name must be lowercase words joined by -"},
		{"unknown key", legacy + "flags = \"i\"\n" + usesLegacy, "patterns.legacy: unknown key flags"},
		{"regex missing", strings.Replace(legacy, "regex = '(?i)legacy'\n", "", 1) + usesLegacy, "patterns.legacy: regex must be a string"},
		{"regex does not compile", strings.Replace(legacy, "(?i)legacy", "(", 1) + usesLegacy, "patterns.legacy: regex does not compile: "},
		{"hits missing", strings.Replace(legacy, "hits = [\"legacy fields\"]\n", "", 1) + usesLegacy, "patterns.legacy: hits must list at least one text"},
		{"hits empty", strings.Replace(legacy, "[\"legacy fields\"]", "[]", 1) + usesLegacy, "patterns.legacy: hits must list at least one text"},
		{"misses empty", strings.Replace(legacy, "[\"legal paths\"]", "[]", 1) + usesLegacy, "patterns.legacy: misses must list at least one text"},
		{"hits not strings", strings.Replace(legacy, "[\"legacy fields\"]", "[1]", 1) + usesLegacy, "patterns.legacy: hits must be a list of strings"},
		{"regex not text", strings.Replace(legacy, "'(?i)legacy'", "1", 1) + usesLegacy, "patterns.legacy: regex must be a string"},
		{"misses missing", strings.Replace(legacy, "misses = [\"legal paths\"]\n", "", 1) + usesLegacy, "patterns.legacy: misses must list at least one text"},
		{"misses not strings", strings.Replace(legacy, "[\"legal paths\"]", "[true]", 1) + usesLegacy, "patterns.legacy: misses must be a list of strings"},
		{"unknown pattern", legacy + claimWith(`{ op = "not matches", pattern = "legacey" }`), `"t": claim 1 names unknown pattern legacey`},
		{"pattern not text", legacy + claimWith(`{ op = "not matches", pattern = 1 }`), `"t": claim 1 pattern must be a string`},
		{"inline regex", legacy + usesLegacy + strings.Replace(claimWith(`{ op = "matches", value = "x" }`), `"t"`, `"u"`, 1), `"u": claim 1 op matches takes pattern, not value`},
		{"pattern on contains", legacy + claimWith(`{ op = "contains", pattern = "legacy" }`), `"t": claim 1 op contains takes value, not pattern`},
		{"both", legacy + claimWith(`{ op = "matches", pattern = "legacy", value = "x" }`), `"t": claim 1 op matches takes pattern, not value`},
		{"regex and code", strings.Replace(legacy, "regex = '(?i)legacy'\n", "regex = 'x'\ncode = 'f()'\n", 1) + usesLegacy, "patterns.legacy: holds regex and code"},
		{"language on regex", legacy + "language = \"go\"\n" + usesLegacy, "patterns.legacy: language applies only to code"},
		{"code not text", strings.Replace(legacy, "regex = '(?i)legacy'\n", "code = 1\nlanguage = \"go\"\n", 1) + usesLegacy, "patterns.legacy: code must be a string"},
		{"code without language", strings.Replace(legacy, "regex = '(?i)legacy'\n", "code = 'f()'\n", 1) + usesLegacy, "patterns.legacy: code needs language, a string"},
		{"unknown language", strings.Replace(legacy, "regex = '(?i)legacy'\n", "code = 'f()'\nlanguage = \"cobol\"\n", 1) + usesLegacy, "patterns.legacy: language cobol is not one canon ships"},
		{"code does not parse", strings.Replace(legacy, "regex = '(?i)legacy'\n", "code = 'func ('\nlanguage = \"go\"\n", 1) + usesLegacy, "patterns.legacy: code does not parse"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			text := header4 + c.text
			if top, ok := strings.CutPrefix(c.text, "\x00"); ok {
				text = strings.Replace(header4, "[keys]\n", "", 1) + top
			}
			problems, err := load(t, text)
			if err != nil {
				t.Fatalf("err %v", err)
			}
			if !slices.ContainsFunc(problems, func(p string) bool { return strings.HasPrefix(p, c.want) }) {
				t.Fatalf("problems %q, want one starting %q", problems, c.want)
			}
		})
	}
}

func TestLoadReportsABrokenPatternOnceNotPerClaim(t *testing.T) {
	broken := strings.Replace(legacy, "(?i)legacy", "(", 1)
	problems, err := load(t, header4+broken+usesLegacy)
	want := []string{`"t": states no check`}
	if err != nil || len(problems) != 2 || !strings.HasPrefix(problems[0], "patterns.legacy: regex does not compile") || problems[1] != want[0] {
		t.Fatalf("problems %q err %v, want the pattern's problem and no claim problem", problems, err)
	}
}

func TestLoadReadsCodePatterns(t *testing.T) {
	code := strings.Replace(legacy, "regex = '(?i)legacy'\n", "code = 'legacy($$$A)'\nlanguage = \"go\"\n", 1)
	root := testtree.With(t, map[string]string{FileName: header4 + code + usesLegacy})
	file, problems, err := Load(root)
	if err != nil || len(problems) != 0 {
		t.Fatalf("err %v, problems %q", err, problems)
	}
	claim := file.Rules[0].Claims[0]
	if claim.Value != "legacy($$$A)" || claim.Language != "go" {
		t.Fatalf("claim = %+v, want the code and its language", claim)
	}
}
