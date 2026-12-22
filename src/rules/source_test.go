package rules

import (
	"slices"
	"testing"
)

func TestKeySource(t *testing.T) {
	for _, c := range []struct{ name, key, want string }{
		{"a source that is no table", `scope = "project", source = "a.json"`, "source must be { path, at }"},
		{"a source with another field", `scope = "project", source = { path = "a.json", at = ["b"], as = "x" }`, "source must be { path, at }"},
		{"a source with no at", `scope = "project", source = { path = "a.json" }`, "source must be { path, at }"},
		{"an empty at", `scope = "project", source = { path = "a.json", at = [] }`, "source must be { path, at }"},
		{"a path out of the project", `scope = "project", source = { path = "../a.json", at = ["b"] }`, `source path "../a.json" must be a .json or .toml file inside the project`},
		{"a path written with a backslash", `scope = "project", source = { path = 'a\b.json', at = ["b"] }`, `source path "a\\b.json" must be a .json or .toml file inside the project`},
		{"a file canon does not parse", `scope = "project", source = { path = "a.yaml", at = ["b"] }`, `source path "a.yaml" must be a .json or .toml file inside the project`},
		{"a source on a file key", `scope = "file", source = { path = "a.json", at = ["b"] }`, "source needs scope project"},
	} {
		t.Run("reports "+c.name, func(t *testing.T) {
			problems, err := load(t, header+"k = { "+c.key+" }\n"+rule)
			if want := []string{"keys k: " + c.want}; err != nil || !slices.Equal(problems, want) {
				t.Fatalf("err %v, problems %q, want %q", err, problems, want)
			}
		})
	}
}
