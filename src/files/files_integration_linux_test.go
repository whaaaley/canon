package files

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestListWalksFoldersNamedOutsideUTF8(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "a\xff"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a\xff", "b"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got, _, err := List(root, nil, nil)
	if want := []string{"a\xff/b"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("List = %q, %v, want %q", got, err, want)
	}
}
