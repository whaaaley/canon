package rules

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/whaaaley/canon/src/testtree"
)

const header = "version = 4\nignore = []\nuses = []\n[keys]\n\"test.coverage\" = { scope = \"file\" }\n"

const rule = "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = \"reason\"\nclaims = [{ op = \"contains\", value = \"x\" }]\n"

func load(t *testing.T, text string) ([]string, error) {
	t.Helper()
	root := testtree.With(t, map[string]string{FileName: text})
	_, problems, err := Load(root)
	return problems, err
}

func refused(t *testing.T, err error) Refusal {
	t.Helper()
	var refusal Refusal
	if !errors.As(err, &refusal) {
		t.Fatalf("err = %v, want a Refusal", err)
	}
	return refusal
}

func refusal(t *testing.T, err error) string {
	t.Helper()
	return refused(t, err).Message
}

func TestLoad(t *testing.T) {
	t.Run("refuses a folder with no rules file", func(t *testing.T) {
		root := testtree.With(t, map[string]string{"a.txt": ""})

		_, _, err := Load(root)

		if got, want := refusal(t, err), "canon: canon.toml not found"; got != want {
			t.Fatalf("refusal %q, want %q", got, want)
		}
	})

	t.Run("reads a rule's fields", func(t *testing.T) {
		text := header + "[[rule]]\ntitle = \"t\"\npaths = [\"src/**\", \"!src/gen/**\"]\nkind = \"file\"\nrules = [{ key = \"test.coverage\", op = \">=\", value = 80 }]\nclaims = [{ op = \"not contains\", value = \"y\" }]\nwhy = \"\"\"\nkeep it clean\n\"\"\"\n[[rule.rejected]]\noption = \"old\"\nwhy = \"slow\"\n"
		root := testtree.With(t, map[string]string{FileName: text})

		file, problems, err := Load(root)

		if err != nil || len(problems) != 0 {
			t.Fatalf("err %v, problems %v", err, problems)
		}
		if len(file.Rules) != 1 {
			t.Fatalf("file %+v", file)
		}
		got := file.Rules[0]
		if got.Name != "\"t\"" || got.Title != "t" || got.Why != "keep it clean\n" || !slices.Equal(got.Paths, []string{"src/**", "!src/gen/**"}) || got.Kind != "file" {
			t.Fatalf("rule %+v", got)
		}
		if !slices.Equal(got.Values, []ValueRule{{Key: "test.coverage", Op: ">=", Value: int64(80)}}) || !slices.Equal(got.Claims, []Claim{{Op: "not contains", Value: "y"}}) || !slices.Equal(got.Rejected, []Rejected{{Option: "old", Why: "slow"}}) {
			t.Fatalf("rule %+v", got)
		}
	})

	t.Run("reads gitignore and refuses a value that is not true or false", func(t *testing.T) {
		on := testtree.With(t, map[string]string{FileName: strings.Replace(header, "uses = []", "uses = []\ngitignore = true", 1)})
		bad := testtree.With(t, map[string]string{FileName: strings.Replace(header, "uses = []", "uses = []\ngitignore = \"yes\"", 1)})

		file, problems, err := Load(on)
		_, badProblems, _ := Load(bad)

		if err != nil || len(problems) != 0 || !file.GitIgnore {
			t.Fatalf("err %v, problems %v, gitignore %v", err, problems, file.GitIgnore)
		}
		if !slices.Contains(badProblems, "top-level gitignore must be true or false") {
			t.Fatalf("problems %v", badProblems)
		}
	})

	versions := []struct {
		name, line, shown string
	}{
		{"refuses a file with no version", "", "none"},
		{"refuses a version 5 file", "version = 5\n", "5"},
		{"refuses a version written as text", "version = \"3\"\n", "\"3\""},
	}
	for _, c := range versions {
		t.Run(c.name, func(t *testing.T) {
			_, err := load(t, c.line+"ignore = []\nuses = []\n[keys]\n")

			got := refused(t, err)
			if want := (Refusal{Message: "canon: canon.toml has version " + c.shown + ", and this canon reads version 4, where each matches and not matches claim names a pattern in [patterns]"}); got != want {
				t.Fatalf("refusal %+v, want %+v", got, want)
			}
		})
	}

	t.Run("reports a file that is not valid TOML", func(t *testing.T) {
		problems, err := load(t, "version = 4\nignore = [\n")

		if err != nil || len(problems) != 1 || !strings.HasPrefix(problems[0], "canon.toml: line ") {
			t.Fatalf("problems %v err %v", problems, err)
		}
	})

	t.Run("passes a rule with only value rules and kind dir", func(t *testing.T) {
		problems, err := load(t, header+"[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nkind = \"dir\"\nwhy = \"reason\"\nrules = [{ key = \"test.coverage\", op = \">=\", value = 80 }]\n")

		if err != nil || len(problems) != 0 {
			t.Fatalf("err %v, problems %v", err, problems)
		}
	})

	t.Run("refuses a non-empty uses list", func(t *testing.T) {
		_, err := load(t, "version = 4\nignore = []\nuses = [\"shared\"]\n[keys]\n")

		if got, want := refusal(t, err), "canon: uses is reserved and must be empty"; got != want {
			t.Fatalf("refusal %q, want %q", got, want)
		}
	})

	t.Run("passes an empty uses list", func(t *testing.T) {
		problems, err := load(t, header+rule)

		if err != nil || len(problems) != 0 {
			t.Fatalf("err %v, problems %v", err, problems)
		}
	})

	t.Run("reports a missing uses list", func(t *testing.T) {
		problems, err := load(t, "version = 4\nignore = []\n[keys]\n"+rule)

		if want := []string{"missing top-level uses"}; err != nil || !slices.Equal(problems, want) {
			t.Fatalf("problems %v err %v, want %v", problems, err, want)
		}
	})

	removed := []struct {
		name, field string
	}{
		{"reports id as an unknown key", "id = \"x\"\n"},
		{"reports decided_by as an unknown key", "decided_by = \"x\"\n"},
		{"reports date as an unknown key", "date = 2026-12-08\n"},
		{"reports supersedes as an unknown key", "supersedes = \"x\"\n"},
		{"reports superseded_by as an unknown key", "superseded_by = \"x\"\n"},
		{"reports files as an unknown key", "files = [\"a\"]\n"},
		{"reports except as an unknown key", "except = [\"a\"]\n"},
		{"reports body as an unknown key", "body = \"x\"\n"},
	}
	for _, c := range removed {
		t.Run(c.name, func(t *testing.T) {
			problems, err := load(t, header+rule+c.field)

			name, _, _ := strings.Cut(c.field, " ")
			if want := []string{"\"t\": unknown key " + name}; err != nil || !slices.Equal(problems, want) {
				t.Fatalf("problems %v err %v, want %v", problems, err, want)
			}
		})
	}

	t.Run("reports unclaimed as an unknown top-level key", func(t *testing.T) {
		problems, err := load(t, "version = 4\nignore = []\nuses = []\nunclaimed = []\n[keys]\n"+rule)

		if want := []string{"unknown top-level key unclaimed"}; err != nil || !slices.Equal(problems, want) {
			t.Fatalf("problems %v err %v, want %v", problems, err, want)
		}
	})

	t.Run("reports a rule missing its paths", func(t *testing.T) {
		problems, err := load(t, header+"[[rule]]\ntitle = \"t\"\nwhy = \"reason\"\nclaims = [{ op = \"contains\", value = \"x\" }]\n")

		if want := []string{"\"t\": missing paths"}; err != nil || !slices.Equal(problems, want) {
			t.Fatalf("problems %v err %v, want %v", problems, err, want)
		}
	})

	t.Run("reports a rule with no check", func(t *testing.T) {
		problems, err := load(t, header+"[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = \"reason\"\n")

		if want := []string{"\"t\": states no check"}; err != nil || !slices.Equal(problems, want) {
			t.Fatalf("problems %v err %v, want %v", problems, err, want)
		}
	})

	t.Run("reports duplicate rule titles", func(t *testing.T) {
		problems, err := load(t, header+rule+rule)

		if want := []string{"\"t\": used by 2 rules"}; err != nil || !slices.Equal(problems, want) {
			t.Fatalf("problems %v err %v, want %v", problems, err, want)
		}
	})

	t.Run("reports a kind that is not file or dir", func(t *testing.T) {
		problems, err := load(t, header+rule+"kind = \"link\"\n")

		if want := []string{"\"t\": kind must be file or dir"}; err != nil || !slices.Equal(problems, want) {
			t.Fatalf("problems %v err %v, want %v", problems, err, want)
		}
	})

	schema := []struct {
		name, text string
		want       []string
	}{
		{"reports a missing ignore list", "version = 4\nuses = []\n[keys]\n" + rule, []string{"missing top-level ignore"}},
		{"reports a missing keys table", "version = 4\nignore = []\nuses = []\n" + rule, []string{"missing top-level keys"}},
		{"reports an ignore list that is not strings", "version = 4\nignore = [1]\nuses = []\n[keys]\n" + rule, []string{"top-level ignore must be an array of strings"}},
		{"reports a keys entry with an unknown scope", "version = 4\nignore = []\nuses = []\n[keys]\n\"k\" = { scope = \"folder\" }\n" + rule, []string{"keys k: scope must be file or project"}},
		{"reports key values that are not finite", "version = 4\nignore = []\nuses = []\n[keys]\n\"k\" = { scope = \"file\", values = [nan] }\n" + rule, []string{"keys k: values must be finite text, numbers or bools of one type"}},
		{"reports a rule missing its title", header + "[[rule]]\npaths = [\"a\"]\nwhy = \"reason\"\nclaims = [{ op = \"contains\", value = \"x\" }]\n", []string{"rule 1: missing title"}},
		{"reports a rule with an empty title", header + "[[rule]]\ntitle = \"\"\npaths = [\"a\"]\nwhy = \"reason\"\nclaims = [{ op = \"contains\", value = \"x\" }]\n", []string{"rule 1: title must not be empty"}},
		{"reports a rule missing its why", header + "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nclaims = [{ op = \"contains\", value = \"x\" }]\n", []string{"\"t\": missing why"}},
		{"reports a rule with an empty why", header + "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = \"  \\n  \"\nclaims = [{ op = \"contains\", value = \"x\" }]\n", []string{"\"t\": why must not be empty"}},
		{"reports an empty paths list", header + "[[rule]]\ntitle = \"t\"\npaths = []\nwhy = \"reason\"\nclaims = [{ op = \"contains\", value = \"x\" }]\n", []string{"\"t\": paths must list at least one pattern"}},
		{"reports a title that is not text", header + "[[rule]]\ntitle = 1\npaths = [\"a\"]\nwhy = \"reason\"\nclaims = [{ op = \"contains\", value = \"x\" }]\n", []string{"rule 1: title must be a string"}},
		{"reports paths that are not strings", header + "[[rule]]\ntitle = \"t\"\npaths = [1]\nwhy = \"reason\"\nclaims = [{ op = \"contains\", value = \"x\" }]\n", []string{"\"t\": paths must be an array of strings"}},
		{"reports why that is not text", header + "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = 1\nclaims = [{ op = \"contains\", value = \"x\" }]\n", []string{"\"t\": why must be a string"}},
		{"reports a rejected entry missing its why", header + rule + "[[rule.rejected]]\noption = \"old\"\n", []string{"\"t\": rejected 1 needs option and why"}},
		{"reports an unknown operator", header + rule + "rules = [{ key = \"test.coverage\", op = \"=>\", value = 80 }]\n", []string{"\"t\": rule 1 op => is not an operator"}},
		{"reports a text value for a number operator", header + rule + "rules = [{ key = \"test.coverage\", op = \">=\", value = \"80\" }]\n", []string{"\"t\": rule 1 op >= needs a number"}},
		{"reports an in list of mixed types", header + rule + "rules = [{ key = \"test.coverage\", op = \"in\", value = [1, \"a\"] }]\n", []string{"\"t\": rule 1 op in needs a non-empty list of one type"}},
		{"reports an infinite number", header + rule + "rules = [{ key = \"test.coverage\", op = \"<=\", value = inf }]\n", []string{"\"t\": rule 1 value must be finite"}},
		{"reports a value rule missing its key", header + rule + "rules = [{ op = \"=\", value = 1 }]\n", []string{"\"t\": rule 1 needs key, op and value"}},
		{"reports an unknown claim operator", header + "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = \"reason\"\nclaims = [{ op = \"has\", value = \"x\" }]\n", []string{"\"t\": claim 1 op has is not a claim operator", "\"t\": states no check"}},
		{"reports each on a forbidding claim", header + "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = \"reason\"\nclaims = [{ op = \"not contains\", value = \"x\", each = true }]\n", []string{"\"t\": claim 1 each applies only to contains and matches, since not contains already holds in every governed file", "\"t\": states no check"}},
		{"reports each that is not true or false", header + "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = \"reason\"\nclaims = [{ op = \"contains\", value = \"x\", each = \"yes\" }]\n", []string{"\"t\": claim 1 each must be true or false", "\"t\": states no check"}},
		{"reports a claim with a field besides op, value and each", header + "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = \"reason\"\nclaims = [{ op = \"contains\", value = \"x\", every = true }]\n", []string{"\"t\": claim 1 needs op and value or pattern, and takes only each besides", "\"t\": states no check"}},
		{"reports a rule that is not an array of tables", "version = 4\nignore = []\nuses = []\nrule = \"x\"\n[keys]\n", []string{"rule must be an array of [[rule]] tables"}},
		{"reports keys that are not a table", "version = 4\nignore = []\nuses = []\nkeys = 1\n" + rule, []string{"top-level keys must be a [keys] table"}},
		{"reports a key that is not a table", "version = 4\nignore = []\nuses = []\n[keys]\n\"k\" = 1\n" + rule, []string{"keys k: must be a table of scope and values"}},
		{"reports a key with an unknown field", "version = 4\nignore = []\nuses = []\n[keys]\n\"k\" = { scope = \"file\", other = 1 }\n" + rule, []string{"keys k: unknown field other"}},
		{"reports a key with an empty values list", "version = 4\nignore = []\nuses = []\n[keys]\n\"k\" = { scope = \"file\", values = [] }\n" + rule, []string{"keys k: values must be a non-empty list"}},
		{"reports a list where one value belongs", header + "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = \"reason\"\nrules = [{ key = \"test.coverage\", op = \"=\", value = [1] }]\n", []string{"\"t\": rule 1 op = needs text, a number or a bool", "\"t\": states no check"}},
		{"reports one value where a list belongs", header + "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = \"reason\"\nrules = [{ key = \"test.coverage\", op = \"in\", value = 1 }]\n", []string{"\"t\": rule 1 op in needs a non-empty list of one type", "\"t\": states no check"}},
		{"reports an infinite number in a list", header + "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = \"reason\"\nrules = [{ key = \"test.coverage\", op = \"in\", value = [1.0, inf] }]\n", []string{"\"t\": rule 1 value must be finite", "\"t\": states no check"}},
		{"reports a malformed capture in a target", header + "[[rule]]\ntitle = \"t\"\npaths = [\"src/{name}.ts\"]\nwhy = \"reason\"\nexists = [\"src/${nope.test.ts\"]\n", []string{"\"t\": src/${nope.test.ts: malformed capture reference"}},
		{"accepts rules written as an inline array of tables", "version = 4\nignore = []\nuses = []\nrule = [{ title = \"t\", paths = [\"a\"], why = \"reason\", claims = [{ op = \"contains\", value = \"x\" }] }]\n[keys]\n", nil},
		{"reports a claim whose value is not text", header + "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = \"reason\"\nclaims = [{ op = \"contains\", value = 1 }]\n", []string{"\"t\": claim 1 value must be text", "\"t\": states no check"}},
	}
	for _, c := range schema {
		t.Run(c.name, func(t *testing.T) {
			problems, err := load(t, c.text)

			if err != nil || !slices.Equal(problems, c.want) {
				t.Fatalf("problems %v err %v, want %v", problems, err, c.want)
			}
		})
	}

	t.Run("reads forbidden, exists, absent, if and unless on a rule", func(t *testing.T) {
		text := header + "[[rule]]\ntitle = \"t\"\npaths = [\"src/{name}\"]\nkind = \"dir\"\nwhy = \"reason\"\nforbidden = true\nexists = [\"src/${name}/index.ts\"]\nabsent = [\"src/${name}/legacy\"]\nif = [\"src/${name}/schema.ts\"]\nunless = [\"src/${name}/skip\"]\n"
		root := testtree.With(t, map[string]string{FileName: text})

		file, problems, err := Load(root)

		if err != nil || len(problems) != 0 {
			t.Fatalf("err %v, problems %v", err, problems)
		}
		got := file.Rules[0]
		if !got.Forbidden || !slices.Equal(got.Exists, []string{"src/${name}/index.ts"}) || !slices.Equal(got.Absent, []string{"src/${name}/legacy"}) || !slices.Equal(got.If, []string{"src/${name}/schema.ts"}) || !slices.Equal(got.Unless, []string{"src/${name}/skip"}) {
			t.Fatalf("rule %+v", got)
		}
	})

	pathChecks := []struct {
		name, body string
	}{
		{"passes a rule with only forbidden = true", "forbidden = true\n"},
		{"passes a rule with only exists", "exists = [\"src/${name}.test.ts\"]\n"},
		{"passes a rule with only absent", "absent = [\"src/${name}.bak\"]\n"},
		{"passes a target using ${name:pascal}", "exists = [\"src/${name:pascal}Nav.tsx\"]\n"},
	}
	for _, c := range pathChecks {
		t.Run(c.name, func(t *testing.T) {
			problems, err := load(t, header+"[[rule]]\ntitle = \"t\"\npaths = [\"src/{name}.ts\"]\nwhy = \"reason\"\n"+c.body)

			if err != nil || len(problems) != 0 {
				t.Fatalf("err %v, problems %v", err, problems)
			}
		})
	}

	pathErrors := []struct {
		name, text, wantSub string
	}{
		{"reports states no check when only if is set", header + "[[rule]]\ntitle = \"t\"\npaths = [\"src/{name}\"]\nwhy = \"reason\"\nif = [\"src/${name}/a\"]\n", "states no check"},
		{"reports states no check when only unless is set", header + "[[rule]]\ntitle = \"t\"\npaths = [\"src/{name}\"]\nwhy = \"reason\"\nunless = [\"src/${name}/a\"]\n", "states no check"},
		{"reports states no check when forbidden is false alone", header + "[[rule]]\ntitle = \"t\"\npaths = [\"src/{name}\"]\nwhy = \"reason\"\nforbidden = false\n", "states no check"},
		{"reports forbidden of the wrong type", header + "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = \"reason\"\nforbidden = \"yes\"\n", "forbidden must be a bool"},
		{"reports exists of the wrong type", header + "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = \"reason\"\nexists = \"b\"\n", "exists must be an array of strings"},
		{"reports absent of the wrong type", header + "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = \"reason\"\nabsent = [1]\n", "absent must be an array of strings"},
		{"reports if of the wrong type", header + "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = \"reason\"\nif = \"b\"\nforbidden = true\n", "if must be an array of strings"},
		{"reports unless of the wrong type", header + "[[rule]]\ntitle = \"t\"\npaths = [\"a\"]\nwhy = \"reason\"\nunless = [1]\nforbidden = true\n", "unless must be an array of strings"},
		{"reports a capture regex that does not compile", header + "[[rule]]\ntitle = \"t\"\npaths = [\"pkg/{p:matches(()}\"]\nwhy = \"reason\"\nforbidden = true\n", "does not compile"},
		{"reports a target capture not bound by paths", header + "[[rule]]\ntitle = \"t\"\npaths = [\"src/{name}.ts\"]\nwhy = \"reason\"\nexists = [\"src/${other}.test.ts\"]\n", "other"},
		{"reports states no check when exists is empty", header + "[[rule]]\ntitle = \"t\"\npaths = [\"src/{name}.ts\"]\nwhy = \"reason\"\nexists = []\n", "states no check"},
		{"reports states no check when absent is empty", header + "[[rule]]\ntitle = \"t\"\npaths = [\"src/{name}.ts\"]\nwhy = \"reason\"\nabsent = []\n", "states no check"},
		{"reports an absent capture not bound by paths", header + "[[rule]]\ntitle = \"t\"\npaths = [\"src/{name}.ts\"]\nwhy = \"reason\"\nabsent = [\"src/${other}.bak\"]\n", "other"},
		{"reports an unless capture not bound by paths", header + "[[rule]]\ntitle = \"t\"\npaths = [\"src/{name}.ts\"]\nwhy = \"reason\"\nunless = [\"src/${other}.skip\"]\nforbidden = true\n", "other"},
		{"reports a target pascal capture not bound by paths", header + "[[rule]]\ntitle = \"t\"\npaths = [\"src/{name}.ts\"]\nwhy = \"reason\"\nif = [\"src/${missing:pascal}.ts\"]\nforbidden = true\n", "missing"},
		{"reports a capture not bound when paths holds only negations", header + "[[rule]]\ntitle = \"t\"\npaths = [\"!src/{name}.ts\"]\nwhy = \"reason\"\nexists = [\"src/${name}.test.ts\"]\n", "name"},
	}
	for _, c := range pathErrors {
		t.Run(c.name, func(t *testing.T) {
			problems, err := load(t, c.text)

			if err != nil || len(problems) == 0 || !strings.Contains(strings.Join(problems, "\n"), c.wantSub) {
				t.Fatalf("problems %v err %v, want substring %q", problems, err, c.wantSub)
			}
		})
	}
}

func TestSyncPathIsSlashSeparated(t *testing.T) {
	entry := `sync = [{ path = "%s", source = '^(.*)$', target = '^(.*)$', relation = "equal" }]` + "\n"
	for _, c := range []struct {
		path string
		ok   bool
	}{
		{`docs/source.txt`, true},
		{`docs\\source.txt`, false},
	} {
		problems, err := load(t, header+rule+strings.Replace(entry, "%s", c.path, 1))
		if err != nil {
			t.Fatal(err)
		}
		bad := slices.ContainsFunc(problems, func(p string) bool {
			return strings.Contains(p, "path must be a literal project-relative path")
		})
		if bad == c.ok {
			t.Errorf("path %s: problems = %q", c.path, problems)
		}
	}
}
