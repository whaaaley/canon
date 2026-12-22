package cli

import (
	"strings"
	"testing"
)

func measured(source, config string, rules ...string) map[string]string {
	name := "package.json"
	if strings.Contains(source, ".toml") {
		name = "tool.toml"
	}
	return map[string]string{
		"canon.toml": header + "\"test.coverage\" = { scope = \"project\", source = " + source + " }\n" + strings.Join(rules, ""),
		name:         config,
		"src/a.go":   "package a\n",
	}
}

const lines = `{ path = "package.json", at = ["jest", "lines"] }`

func covered(title, op, value string) string {
	return rule(title, `["src/**"]`, `rules = [{ key = "test.coverage", op = "`+op+`", value = `+value+` }]`)
}

func TestValueReadFromAConfigFile(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"allows the value a JSON file holds", measured(lines, `{"jest": {"lines": 80}}`, covered("Covered", ">=", "80")), ""},
		{"allows the value a TOML file holds", measured(`{ path = "tool.toml", at = ["report", "a.b"] }`, "[report]\n\"a.b\" = 80.5\n", covered("Covered", ">=", "80")), ""},
		{"compares whole numbers and decimals", measured(lines, `{"jest": {"lines": 80.0}}`, covered("Covered", "=", "80")), ""},
		{"compares text", measured(lines, `{"jest": {"lines": "high"}}`, covered("Covered", "in", `["high", "low"]`)), ""},
		{"compares bools", measured(lines, `{"jest": {"lines": true}}`, covered("Covered", "=", "false")), `"Covered": test.coverage is true in package.json, and the rule allows = false`},
		{"reports a value the rule does not allow", measured(lines, `{"jest": {"lines": 70}}`, covered("Covered", ">=", "80")), `"Covered": test.coverage is 70 in package.json, and the rule allows >= 80`},
		{"reports a value of another type", measured(lines, `{"jest": {"lines": "90"}}`, covered("Covered", ">=", "80")), `"Covered": test.coverage is "90" in package.json, and the rule allows >= 80`},
		{"reports a setting the file lacks", measured(lines, `{"jest": {}}`, covered("Covered", ">=", "80")), `keys test.coverage: package.json holds no jest > lines`},
		{"reports a path through a value that is no table", measured(lines, `{"jest": 3}`, covered("Covered", ">=", "80")), `keys test.coverage: package.json holds no jest > lines`},
		{"reports a setting that is a table", measured(lines, `{"jest": {"lines": {}}}`, covered("Covered", ">=", "80")), `keys test.coverage: package.json holds no text, number or bool at jest > lines`},
		{"reports a number too large to compare", measured(lines, `{"jest": {"lines": 99999999999999999999}}`, covered("Covered", ">=", "80")), `keys test.coverage: package.json holds 99999999999999999999 at jest > lines, which cannot be compared exactly`},
		{"reports a number past every float", measured(lines, `{"jest": {"lines": 1e999}}`, covered("Covered", ">=", "80")), `keys test.coverage: package.json holds 1e999 at jest > lines, which cannot be compared exactly`},
		{"reports a file over the file limit", measured(lines, `{"jest": {"lines": 80}}`+strings.Repeat(" ", 8<<20), covered("Covered", ">=", "80")), `keys test.coverage: package.json cannot be read: larger than the file limit`},
		{"keeps every digit of a whole number written as a decimal", measured(lines, `{"jest": {"lines": 9007199254740993.0}}`, covered("Covered", ">=", "9007199254740993")), ""},
		{"compares a decimal as a rule writes it", measured(lines, `{"jest": {"lines": 0.1}}`, covered("Covered", "=", "0.1")), ""},
		{"reads a zero with any exponent", measured(lines, `{"jest": {"lines": 0e999999999}}`, covered("Covered", "=", "0")), ""},
		{"reports a decimal that would round up to pass", measured(lines, `{"jest": {"lines": 79.999999999999999}}`, covered("Covered", ">=", "80")), `keys test.coverage: package.json holds 79.999999999999999 at jest > lines, which cannot be compared exactly`},
		{"reports a number too small to compare", measured(lines, `{"jest": {"lines": 1e-999999999}}`, covered("Covered", "<", "80")), `keys test.coverage: package.json holds 1e-999999999 at jest > lines, which cannot be compared exactly`},
		{"reports a number with more digits than Go parses", measured(lines, `{"jest": {"lines": 1.`+strings.Repeat("0", 1_100_000)+`}}`, covered("Covered", "=", "1")), `keys test.coverage: package.json holds 1.00000000000000000000000000000000000000... at jest > lines, which cannot be compared exactly`},
		{"reports a whole number no rule could hold", measured(lines, `{"jest": {"lines": 9223372036854775809}}`, covered("Covered", ">=", "80")), `keys test.coverage: package.json holds 9223372036854775809 at jest > lines, which cannot be compared exactly`},
		{"reports a TOML number that is not finite", measured(`{ path = "tool.toml", at = ["lines"] }`, "lines = nan\n", covered("Covered", "!=", "80")), `keys test.coverage: tool.toml holds no text, number or bool at lines`},
		{"reports a file that does not parse", measured(lines, `{"jest": `, covered("Covered", ">=", "80")), `keys test.coverage: package.json does not parse: `},
		{"reports a file with more after its value", measured(lines, `{"jest": {"lines": 80}} {}`, covered("Covered", ">=", "80")), `keys test.coverage: package.json does not parse: `},
		{"reports a file that is missing", measured(`{ path = "nyc.json", at = ["lines"] }`, "{}", covered("Covered", ">=", "80")), `keys test.coverage: nyc.json is not a regular file in the checked tree`},
		{"reads nothing for a key no rule uses", measured(`{ path = "nyc.json", at = ["lines"] }`, "{}", rule("Other", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`)), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, out := run(t, c.files, "check")
			if c.want == "" {
				expect(t, code, out, 0)
				return
			}
			expect(t, code, out, 1, c.want, "hint: 1 problem\n")
		})
	}

	t.Run("reports a value outside the key's own values once", func(t *testing.T) {
		files := measured(`{ path = "package.json", at = ["jest", "lines"] }, values = [80, 90]`, `{"jest": {"lines": 85}}`, covered("One", ">=", "80"), covered("Two", ">=", "80"))
		code, out := run(t, files, "check")
		expect(t, code, out, 1, "keys test.coverage: package.json holds 85, which is not in the key's values", "hint: ")
		if strings.Contains(out, `"One"`) {
			t.Fatalf("output %q", out)
		}
	})

	t.Run("holds a rule skipped everywhere, or shared and governing nothing, to nothing", func(t *testing.T) {
		skipped := measured(lines, `{"jest": {"lines": 70}}`, covered("Covered", ">=", "80"), skip("Covered", `["**"]`, "x"))
		if code, out := run(t, skipped, "check"); code != 0 {
			t.Fatalf("skipped: exit %d, output %q", code, out)
		}
		folder := measured(lines, `{"jest": {}}`, strings.Replace(covered("Covered", ">=", "80"), "src/**", `src", "src/a.go`, 1), skip("Covered", `["src/a.go"]`, "x"))
		if code, out := run(t, folder, "check"); code != 0 {
			t.Fatalf("only a folder left: exit %d, output %q", code, out)
		}
		team := measured(lines, `{"jest": {"lines": 70}}`)
		team["canon.toml"] = strings.Replace(team["canon.toml"], "uses = []", `uses = ["team.toml"]`, 1)
		team["team.toml"] = "version = 4\n" + strings.Replace(covered("Team", ">=", "80"), "src/**", "crates/**", 1)
		if code, out := run(t, team, "check"); code != 0 {
			t.Fatalf("shared: exit %d, output %q", code, out)
		}
	})
}
