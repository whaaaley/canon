package files

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/whaaaley/decide/src/testtree"
)

func TestList(t *testing.T) {
	t.Run("lists every file at any depth as a path relative to the root", func(t *testing.T) {
		root := testtree.With(t, map[string]string{"a.txt": "", "src/cli/cli.go": ""})

		got, err := List(root, nil)

		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"a.txt", "src/cli/cli.go"}; !slices.Equal(got, want) {
			t.Fatalf("List = %v, want %v", got, want)
		}
	})

	t.Run("leaves out a symlink to a file", func(t *testing.T) {
		root := testtree.With(t, map[string]string{"a.txt": ""})
		if err := os.Symlink(filepath.Join(root, "a.txt"), filepath.Join(root, "link.txt")); err != nil {
			t.Fatal(err)
		}

		got, err := List(root, nil)

		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"a.txt"}; !slices.Equal(got, want) {
			t.Fatalf("List = %v, want %v", got, want)
		}
	})

	t.Run("leaves out a file matching an ignore glob", func(t *testing.T) {
		root := testtree.With(t, map[string]string{"a.txt": "", "build/out.bin": ""})

		got, err := List(root, []string{"build/**"})

		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"a.txt"}; !slices.Equal(got, want) {
			t.Fatalf("List = %v, want %v", got, want)
		}
	})

	t.Run("treats a .git folder like any other folder", func(t *testing.T) {
		root := testtree.With(t, map[string]string{"a.txt": "", ".git/HEAD": ""})

		got, err := List(root, nil)

		if err != nil {
			t.Fatal(err)
		}
		if want := []string{".git/HEAD", "a.txt"}; !slices.Equal(got, want) {
			t.Fatalf("List = %v, want %v", got, want)
		}
	})
}
