package cli

import (
	"strconv"
	"strings"
	"testing"
)

const legacyPattern = "[patterns.legacy]\nregex = '(?i)legacy'\nhits = [\"legacy fields\"]\nmisses = [\"legal paths\"]\n"

func patternFiles(patterns string, tables ...string) map[string]string {
	files := rulesWith(tables...)
	files["canon.toml"] = header + patterns + strings.Join(tables, "\n")
	return files
}

func TestNamedPatterns(t *testing.T) {
	uses := rule("No legacy", `["src/**"]`, `claims = [{ op = "not matches", pattern = "legacy" }]`)
	for _, test := range []struct {
		name, patterns, rule, file string
		code                       int
		problem                    string
	}{
		{name: "passes when the pattern holds and the files obey", patterns: legacyPattern, rule: uses},
		{
			name: "prints the name and the regex for a file breaking the claim", patterns: legacyPattern, rule: uses,
			file: "// Legacy reader\n", code: 1, problem: `"No legacy": not matches legacy ('(?i)legacy') is held by src/a.go`,
		},
		{
			name: "reports a hit the regex does not match", rule: uses, code: 1,
			patterns: strings.Replace(legacyPattern, `"legacy fields"`, `"old fields"`, 1),
			problem:  `patterns.legacy: regex does not match its hits sample "old fields"`,
		},
		{
			name: "reports a miss the regex matches", rule: uses, code: 1,
			patterns: strings.Replace(legacyPattern, `"legal paths"`, `"LEGACY paths"`, 1),
			problem:  `patterns.legacy: regex matches its misses sample "LEGACY paths"`,
		},
		{
			name: "reports a pattern no claim uses", patterns: legacyPattern, code: 1,
			rule:    rule("Plain", `["src/**"]`, `claims = [{ op = "not contains", value = "panic(" }]`),
			problem: "patterns.legacy: no claim uses it",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			files := patternFiles(test.patterns, test.rule)
			if test.file != "" {
				files["src/a.go"] = test.file
			}
			code, out := run(t, files, "check")
			if test.problem == "" {
				expect(t, code, out, test.code)
				return
			}
			expect(t, code, out, test.code, test.problem)
		})
	}
}

func TestShowRefusesAnInlineRegexClaim(t *testing.T) {
	files := patternFiles("", rule("Inline", `["src/**"]`, `claims = [{ op = "matches", value = "x" }]`))
	code, out := run(t, files, "show", "src/a.go")
	expect(t, code, out, 2, `"Inline": claim 1 op matches takes pattern, not value`)
}

func TestShowIgnoresAMisjudgedSample(t *testing.T) {
	patterns := strings.Replace(legacyPattern, `"legacy fields"`, `"old fields"`, 1)
	files := patternFiles(patterns, rule("No legacy", `["src/**"]`, `claims = [{ op = "not matches", pattern = "legacy" }]`))
	code, out := run(t, files, "show", "src/a.go")
	expect(t, code, out, 0, `"No legacy"`)
}

var packagePattern = patternTable("package", "^package", "package a\n", "// package\n")

func patternTable(name, regex, hit, miss string) string {
	return "[patterns." + name + "]\nregex = " + strconv.Quote(regex) + "\nhits = [" + strconv.Quote(hit) + "]\nmisses = [" + strconv.Quote(miss) + "]\n"
}
