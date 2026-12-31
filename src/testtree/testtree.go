package testtree

import (
	"path/filepath"
	"testing"
)

func With(t testing.TB, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		if !filepath.IsLocal(name) {
			t.Fatalf("fixture path %q is outside the tree", name)
		}
		if err := write(filepath.Join(root, name), content); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func Symlink(t testing.TB, target, link string) {
	t.Helper()
	if err := symlink(target, link); err != nil {
		if symlinkPrivilegeMissing(err) {
			t.Skipf("creating a symlink needs a privilege this account lacks: %v", err)
		}
		t.Fatal(err)
	}
}
