package cli

import (
	"strings"
	"testing"
)

func TestSyncChecks(t *testing.T) {
	const entry = `sync = [{ path = "settings.go", source_within = '(?s)<list>(.*?)</list>', source = '^([a-z_0-9]+)$', target_within = '(?s)<list>(.*?)</list>', target = '^([a-z_0-9]+)$', relation = "equal" }]`
	for _, test := range []struct {
		name, statement, source, target, problem string
	}{
		{
			name:   "compares sets from multiple regions",
			source: "outside\n<list>exists\nabsent</list>",
			target: "outside\n<list>absent</list>\n<list>exists\nexists</list>",
		},
		{
			name:    "finds an undocumented field even when it has digits and underscores",
			source:  "<list>exists\nfuture_field2</list>",
			target:  "<list>exists</list>",
			problem: `reference.md differs from settings.go: missing "future_field2"`,
		},
		{
			name:    "reports both differences for equality",
			source:  "<list>exists</list>",
			target:  "<list>absent</list>",
			problem: `reference.md differs from settings.go: missing "exists"; extra "absent"`,
		},
		{
			name:      "permits extra target values for a subset",
			statement: strings.Replace(entry, `"equal"`, `"subset"`, 1),
			source:    "<list>exists</list>",
			target:    "<list>exists\nabsent</list>",
		},
		{
			name:    "reports a missing source region",
			source:  "exists",
			target:  "<list>exists</list>",
			problem: "settings.go: source_within matched no region",
		},
		{
			name:    "reports a missing target region",
			source:  "<list>exists</list>",
			target:  "exists",
			problem: "reference.md: target_within matched no region",
		},
		{
			name:    "reports a source region with no items",
			source:  "<list></list>",
			target:  "<list>exists</list>",
			problem: "settings.go: source matched no item",
		},
		{
			name:    "reports missing items when the target region is empty",
			source:  "<list>exists</list>",
			target:  "<list></list>",
			problem: `reference.md differs from settings.go: missing "exists"`,
		},
		{
			name:      "reports an unmatched optional region capture",
			statement: strings.Replace(entry, `'(?s)<list>(.*?)</list>'`, `'(?s)(?:<list>(.*?)</list>|empty)'`, 1),
			source:    "empty",
			target:    "<list>exists</list>",
			problem:   "settings.go: source_within capture did not participate",
		},
		{
			name:      "reports an unmatched optional item capture",
			statement: strings.Replace(entry, "'^([a-z_0-9]+)$'", "'^(?:([a-z]+)|!)$'", 1),
			source:    "<list>!</list>",
			target:    "<list>exists</list>",
			problem:   "settings.go: source capture did not participate",
		},
		{
			name:      "accepts a participating empty named capture",
			statement: strings.ReplaceAll(entry, "'^([a-z_0-9]+)$'", "'^(?P<value>[a-z]*)$'"),
			source:    "<list></list>",
			target:    "<list></list>",
		},
		{
			name:    "enforces the item limit across regions before deduplication",
			source:  "<list>exists</list>",
			target:  strings.Repeat("<list>exists\nexists</list>\n", 512) + "<list>exists</list>",
			problem: "reference.md: target matched more than 1024 items",
		},
		{
			name:    "enforces the region limit",
			source:  strings.Repeat("<list>exists</list>\n", 1025),
			target:  "<list>exists</list>",
			problem: "settings.go: source_within matched more than 1024 regions",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			statement := test.statement
			if statement == "" {
				statement = entry
			}
			files := rulesWith(rule("Document settings", `["reference.md"]`, statement))
			files["settings.go"] = test.source
			files["reference.md"] = test.target
			code, out := run(t, files, "check")
			if test.problem == "" {
				expect(t, code, out, 0)
				return
			}
			expect(t, code, out, 1, test.problem)
		})
	}
}

func TestSyncSchema(t *testing.T) {
	const entry = `{ path = "source.txt", source = '^(.*)$', target = '^(.*)$', relation = "equal" }`
	for _, test := range []struct {
		name, field, problem string
	}{
		{"empty array", "sync = []", "sync must not be empty"},
		{"not an array", "sync = true", "sync must be an array of tables"},
		{"not a table", "sync = [true]", "sync must be an array of tables"},
		{"unknown key", "sync = [" + strings.Replace(entry, " }", ", typo = 1 }", 1) + "]", "sync 1: unknown key typo"},
		{"invalid relation", "sync = [" + strings.Replace(entry, `"equal"`, `"includes"`, 1) + "]", "sync 1: relation must be equal or subset"},
		{"missing relation", "sync = [" + strings.Replace(entry, `, relation = "equal"`, "", 1) + "]", "sync 1: relation must be equal or subset"},
		{"unsafe source", "sync = [" + strings.Replace(entry, "source.txt", "src/../source.txt", 1) + "]", "sync 1: path must be a literal project-relative path"},
		{"invalid regex", "sync = [" + strings.Replace(entry, "'^(.*)$'", "'('", 1) + "]", "sync 1: source does not compile"},
		{"missing regex", "sync = [" + strings.Replace(entry, "target = '^(.*)$', ", "", 1) + "]", "sync 1: target must be a string"},
		{"two captures", "sync = [" + strings.Replace(entry, "'^(.*)$'", "'(a)(b)'", 1) + "]", "sync 1: source must have exactly one capture group"},
		{"directory rule", "kind = \"dir\"\nsync = [" + entry + "]", "sync requires regular files"},
		{"forbidden rule", "forbidden = true\nsync = [" + entry + "]", "sync cannot be used with forbidden"},
	} {
		t.Run(test.name, func(t *testing.T) {
			files := rulesWith(rule("Sync", `["README.md"]`, test.field))
			code, out := run(t, files, "check")
			expect(t, code, out, 1, test.problem)
		})
	}
}

func TestSyncScope(t *testing.T) {
	const entry = `sync = [{ path = "source.txt", source = '^(.+)$', target = '^(.+)$', relation = "equal" }]`
	for _, c := range []struct {
		name, paths, field string
		code               int
		want               []string
	}{
		{"requires a file even in a rule that forbids a companion", `["src"]`, `absent = ["old.txt"]`, 1, []string{"src matches no file"}},
		{"ignores an unavailable source when gated off", `["README.md"]`, `if = ["enabled"]`, 0, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, out := run(t, rulesWith(rule("Sync", c.paths, entry, c.field)), "check")
			expect(t, code, out, c.code, c.want...)
		})
	}
	t.Run("only checks eligible targets and reports an ignored source", func(t *testing.T) {
		files := rulesWith(rule("Sync", `["docs/**", "!docs/skip.txt"]`, entry))
		files["source.txt"] = "expected"
		files["docs/actual.txt"] = "expected"
		files["docs/skip.txt"] = "excluded"
		code, out := run(t, files, "check")
		expect(t, code, out, 0)

		files["canon.toml"] = strings.Replace(files["canon.toml"], "ignore = []", `ignore = ["source.txt"]`, 1)
		code, out = run(t, files, "check")
		expect(t, code, out, 1, "source source.txt is not a regular file in the checked tree")
	})
}
