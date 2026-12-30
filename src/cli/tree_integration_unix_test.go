//go:build unix

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/whaaaley/canon/src/testtree"
)

func TestTreeNamesAFolderItCannotRead(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every folder")
	}
	files := rulesWith(rule("The tree is true", `["README.md"]`, treeEntry))
	files["canon.toml"] = strings.Replace(files["canon.toml"], "ignore = [", `ignore = ["packages/**", `, 1)
	files["README.md"], files["packages/components/index.ts"] = drawn("README.md", "src/", "packages/<name>/"), ""
	root := testtree.With(t, files)
	packages := filepath.Join(root, "packages")
	if err := os.Chmod(packages, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(packages, 0o755) })

	var out strings.Builder
	code := Run([]string{"check"}, root, &out)

	expect(t, code, out.String(), 1, "README.md: cannot read: ", "permission denied")
}
