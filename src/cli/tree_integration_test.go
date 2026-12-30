package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/whaaaley/canon/src/testtree"
)

const treeEntry = `tree = { within = '(?s)## Structure\n+` + "```" + `\n(.*?)` + "```" + `', omit = ["LICENSE", "canon.toml", ".*", "**/*.lock"] }`

func drawn(lines ...string) string {
	return "# Shop\n\n## Structure\n\n```\n" + strings.Join(lines, "\n") + "\n```\n\nMore, such as src/gone.go.\n"
}

func TestTreeIsComparedWithTheFiles(t *testing.T) {
	for _, test := range []struct {
		name     string
		tree     []string
		problems []string
	}{
		{
			name: "passes when both hold the same",
			tree: []string{"main.go     entry point", "README.md", "src/", "  cli/      the command", "  read.go   reads", "docs/       the pages"},
		},
		{
			name: "takes the lines that tree draws",
			tree: []string{".", "├── docs", "├── main.go", "├── README.md", "└── src", "    ├── cli", "    │   └── cli.go", "    └── read.go"},
		},
		{
			name:     "names all below a missing folder that tree drew",
			tree:     []string{".", "├── docs", "├── main.go", "├── README.md", "├── old", "│   ├── cli", "│   │   └── cli.go", "│   └── read.go", "└── src"},
			problems: []string{"README.md lists old, which isn't there", "README.md lists old/cli, which isn't there", "README.md lists old/cli/cli.go, which isn't there", "README.md lists old/read.go, which isn't there"},
		},
		{
			name: "takes a path of several folders",
			tree: []string{"main.go", "README.md", "src/cli/cli.go", "src/read.go", "docs/"},
		},
		{
			name: "takes a star for all it matches",
			tree: []string{"*.go", "*.md", "src/", "  *", "docs/"},
		},
		{
			name: "takes a placeholder for each folder it matches, and what one of them holds",
			tree: []string{"main.go", "README.md", "src/<part>/", "  cli.go", "src/read.go", "docs/<page>.md"},
		},
		{
			name:     "names a file that is drawn as a folder",
			tree:     []string{"main.go/", "README.md", "src/", "docs/"},
			problems: []string{"README.md lists main.go/, which isn't there"},
		},
		{
			name:     "takes a placeholder for folders alone",
			tree:     []string{"main.go", "README.md", "src/<part>/", "  cli.go", "docs/"},
			problems: []string{"README.md leaves out src/read.go"},
		},
		{
			name:     "takes a placeholder on the way to a file for folders alone",
			tree:     []string{"main.go", "README.md", "src/<part>/cli.go", "docs/"},
			problems: []string{"README.md leaves out src/read.go"},
		},
		{
			name: "asks for nothing more in the folders a placeholder stands for",
			tree: []string{"main.go", "README.md", "<part>/", "  read.go", "docs/"},
		},
		{
			name:     "names a missing folder below what it would hold",
			tree:     []string{"main.go", "README.md", "src/", "docs/", "old/settings.toml", "old/"},
			problems: []string{"README.md lists old/settings.toml, which isn't there", "README.md lists old/, which isn't there"},
		},
		{
			name:     "names a placeholder that holds what no folder has",
			tree:     []string{"main.go", "README.md", "src/<part>/", "  gone.go", "src/read.go", "docs/"},
			problems: []string{"README.md lists src/<part>/gone.go, which isn't there"},
		},
		{
			name: "takes a description that goes on below its file",
			tree: []string{"main.go     entry point,", "            which starts the command", "README.md", "src/", "docs/"},
		},
		{
			name: "lets a left out name stand in the tree",
			tree: []string{"main.go", "README.md", "src/", "docs/", "LICENSE", ".hooks/"},
		},
		{
			name:     "names what isn't there",
			tree:     []string{"main.go", "README.md", "src/", "  cli/", "  read.go", "  gone.go", "docs/", "  old/", ".old/", "*.rs"},
			problems: []string{"README.md lists src/gone.go, which isn't there", "README.md lists docs/old/, which isn't there", "README.md lists .old/, which isn't there", "README.md lists *.rs, which isn't there", "README.md leaves out docs/start.md"},
		},
		{
			name:     "names what the tree leaves out, a folder once",
			tree:     []string{"README.md", "docs/", "src/", "  read.go"},
			problems: []string{"README.md leaves out main.go", "README.md leaves out src/cli/"},
		},
		{
			name:     "names a folder at the root",
			tree:     []string{"main.go", "README.md", "docs/"},
			problems: []string{"README.md leaves out src/"},
		},
		{
			name:     "names all of an empty tree",
			tree:     []string{""},
			problems: []string{"README.md leaves out README.md", "README.md leaves out docs/", "README.md leaves out main.go", "README.md leaves out src/"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			files := rulesWith(rule("The tree is true", `["README.md"]`, treeEntry))
			for _, name := range []string{"main.go", "src/read.go", "src/cli/cli.go", "docs/start.md", "docs/go.lock", "LICENSE", ".hooks/pre-commit"} {
				files[name] = ""
			}
			delete(files, "src/a.go")
			delete(files, "src/b.go")
			files["README.md"] = drawn(test.tree...)
			code, out := run(t, files, "check")
			want := 0
			if len(test.problems) > 0 {
				want = 1
			}
			expect(t, code, out, want, test.problems...)
			if got := strings.Count(out, `"The tree is true": `); got != len(test.problems) {
				t.Errorf("%d problems, want %d:\n%s", got, len(test.problems), out)
			}
		})
	}
}

func TestTreeKnowsALinkAndNoIgnoredFile(t *testing.T) {
	files := rulesWith(rule("The tree is true", `["README.md"]`, treeEntry))
	files["canon.toml"] = strings.Replace(files["canon.toml"], "ignore = [", `ignore = ["PLAN.md", `, 1)
	files["README.md"], files["PLAN.md"] = drawn("README.md", "AGENTS.md", "src/"), ""
	root := testtree.With(t, files)
	testtree.Symlink(t, filepath.Join(root, "README.md"), filepath.Join(root, "AGENTS.md"))
	testtree.Symlink(t, filepath.Join(root, "README.md"), filepath.Join(root, "CLAUDE.md"))

	var out strings.Builder
	code := Run([]string{"check"}, root, &out)

	expect(t, code, out.String(), 1, "README.md leaves out CLAUDE.md")
	if strings.Contains(out.String(), "AGENTS.md") || strings.Contains(out.String(), "PLAN.md") {
		t.Error(out.String())
	}
}

func TestTreeSchema(t *testing.T) {
	for _, test := range []struct{ name, paths, entry, problem string }{
		{"no group", `["README.md"]`, `tree = { within = 'a' }`, "tree: within must have exactly one capture group"},
		{"no within", `["README.md"]`, `tree = { omit = [] }`, "tree: within must be a string"},
		{"an unknown key", `["README.md"]`, `tree = { within = '(a)', skip = [] }`, "tree: unknown key skip"},
		{"omit as text", `["README.md"]`, `tree = { within = '(a)', omit = "a" }`, "tree: omit must be an array of strings"},
		{"a broken path in omit", `["README.md"]`, `tree = { within = '(a)', omit = ["${a}"] }`, "tree: "},
		{"no table", `["README.md"]`, `tree = "README.md"`, "tree must be a table"},
		{"folders", `["src"]`, "kind = \"dir\"\ntree = { within = '(a)' }", "tree requires regular files"},
		{"forbidden", `["README.md"]`, "forbidden = true\ntree = { within = '(a)' }", "tree cannot be used with forbidden"},
		{"no such part", `["README.md"]`, `tree = { within = '<tree>(.*)</tree>' }`, "README.md: within matched nothing"},
	} {
		t.Run(test.name, func(t *testing.T) {
			files := rulesWith(rule("The tree is true", test.paths, test.entry))
			files["README.md"], files["src/a.go"] = "a", ""
			code, out := run(t, files, "check")
			expect(t, code, out, 1, test.problem)
		})
	}
}

func TestTreeTakesAFolderCanonReadsNothingIn(t *testing.T) {
	for _, test := range []struct {
		name     string
		tree     []string
		problems []string
	}{
		{"an ignored folder", []string{"packages/", "vendor/"}, nil},
		{"a submodule below an ignored folder", []string{"packages/", "  components/"}, nil},
		{"a submodule by its whole path", []string{"packages/components/"}, nil},
		{"a submodule that is not cloned", []string{"modules/shared/"}, nil},
		{"folders without a slash", []string{"packages", "  components", "vendor"}, nil},
		{"a placeholder for submodules", []string{"packages/", "  <name>/"}, nil},
		{"a placeholder on the way to a submodule", []string{"<kind>/components/"}, nil},
		{"a star for submodules", []string{"modules/*/"}, nil},
		{"two stars for no folder", []string{"modules/**/shared/"}, nil},
		{"two stars for several folders", []string{"**/deep/"}, nil},
		{"two stars before what is not there", []string{"modules/**/gone/"}, []string{"README.md lists modules/**/gone/, which isn't there"}},
		{"what a folder below a placeholder lacks", []string{"<kind>/", "  components", "    gone/"}, []string{"README.md lists <kind>/components/gone/, which isn't there"}},
		{"none of them", nil, nil},
		{"a folder that is not there", []string{"packages/gone/"}, []string{"README.md lists packages/gone/, which isn't there"}},
		{"a placeholder no folder stands for", []string{"packages/components/<name>/"}, []string{"README.md lists packages/components/<name>/, which isn't there"}},
		{"a placeholder that only a folder Git ignores stands for", []string{"build/<name>/"}, []string{"README.md lists build/<name>/, which isn't there"}},
		{"a file in an ignored folder", []string{"packages/components/index.ts"}, []string{"README.md lists packages/components/index.ts, which isn't there"}},
		{"an ignored file drawn as a folder", []string{"packages/components/index.ts/"}, []string{"README.md lists packages/components/index.ts/, which isn't there"}},
		{"a folder outside the project", []string{"../"}, []string{"README.md lists ../, which isn't there"}},
		{"a folder Git ignores", []string{"build/"}, []string{"README.md lists build/, which isn't there"}},
		{"a folder below one Git ignores", []string{"build/web/"}, []string{"README.md lists build/web/, which isn't there"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			files := rulesWith(rule("The tree is true", `["README.md"]`, treeEntry))
			files["canon.toml"] = strings.Replace(files["canon.toml"], "ignore = [", "gitignore = true\nignore = [\"packages/**\", \"vendor/**\", ", 1)
			files[".gitignore"] = "build/\n"
			files["README.md"] = drawn(append([]string{"main.go", "README.md", "src/"}, test.tree...)...)
			files["main.go"] = ""
			files["packages/components/index.ts"] = ""
			files["vendor/a.go"] = ""
			files["build/web/index.html"] = ""
			root := testtree.With(t, files)
			if err := os.MkdirAll(filepath.Join(root, "modules", "shared", "a", "deep"), 0o755); err != nil {
				t.Fatal(err)
			}
			want := 0
			if len(test.problems) > 0 {
				want = 1
			}

			var out strings.Builder
			code := Run([]string{"check"}, root, &out)

			expect(t, code, out.String(), want, test.problems...)
			if got := strings.Count(out.String(), `"The tree is true": `); got != len(test.problems) {
				t.Errorf("%d problems, want %d:\n%s", got, len(test.problems), out.String())
			}
		})
	}
}
