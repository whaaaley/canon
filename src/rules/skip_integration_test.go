package rules

import (
	"slices"
	"testing"

	"github.com/whaaaley/canon/src/testtree"
)

func TestSkipSchema(t *testing.T) {
	for _, c := range []struct{ name, skip, want string }{
		{"a title no rule has", "rule = \"u\"\npaths = [\"a\"]\nwhy = \"x\"\n", `skip 1: no rule is titled "u"`},
		{"no title", "paths = [\"a\"]\nwhy = \"x\"\n", `skip 1: needs rule, paths and why`},
		{"no paths", "rule = \"t\"\npaths = []\nwhy = \"x\"\n", `skip 1: needs rule, paths and why`},
		{"a blank why", "rule = \"t\"\npaths = [\"a\"]\nwhy = \" \"\n", `skip 1: needs rule, paths and why`},
		{"an unknown key", "rule = \"t\"\npaths = [\"a\"]\nwhy = \"x\"\nuntil = \"y\"\n", `skip 1: unknown key until`},
		{"an exclusion", "rule = \"t\"\npaths = [\"!a\"]\nwhy = \"x\"\n", `skip 1: path "!a" must not start with !`},
		{"a path that does not parse", "rule = \"t\"\npaths = [\"${x}\"]\nwhy = \"x\"\n", "skip 1: ${x}: a scope pattern cannot reference ${...}"},
	} {
		t.Run("reports "+c.name, func(t *testing.T) {
			problems, err := load(t, header+rule+"[[skip]]\n"+c.skip)
			if err != nil || !slices.Equal(problems, []string{c.want}) {
				t.Fatalf("err %v, problems %q, want %q", err, problems, c.want)
			}
		})
	}

	t.Run("belongs to the project and may sit in any of its files", func(t *testing.T) {
		skip := "version = 4\n[[skip]]\nrule = \"t\"\npaths = [\"a\"]\nwhy = \"x\"\n"
		root := testtree.With(t, map[string]string{".canon/canon.toml": using(`"s.toml"`) + rule, ".canon/skips.toml": skip, "s.toml": skip})

		_, problems, err := Load(root)

		if want := []string{"s.toml: skip belongs only in the project's own files", "s.toml: holds no rules, keys or patterns"}; err != nil || !slices.Equal(problems, want) {
			t.Fatalf("err %v, problems %q, want %q", err, problems, want)
		}
	})
}
