package files

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/whaaaley/canon/src/testtree"
)

func TestList(t *testing.T) {
	t.Run("lists every file at any depth as a path relative to the root", func(t *testing.T) {
		root := testtree.With(t, map[string]string{"a.txt": "", "src/cli/cli.go": ""})

		got, err := List(root, nil, nil)

		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"a.txt", "src/cli/cli.go"}; !slices.Equal(got, want) {
			t.Fatalf("List = %v, want %v", got, want)
		}
	})

	t.Run("refuses an ignore pattern it cannot read", func(t *testing.T) {
		root := testtree.With(t, map[string]string{"a.txt": ""})

		_, err := List(root, []string{"${name}/**"}, nil)

		if err == nil {
			t.Fatal("List accepted an ignore pattern with ${...}")
		}
	})

	t.Run("lists the files of a root reached through a symlink", func(t *testing.T) {
		root := testtree.With(t, map[string]string{"a.txt": ""})
		link := filepath.Join(t.TempDir(), "link")
		testtree.Symlink(t, root, link)

		got, err := List(link, nil, nil)

		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"a.txt"}; !slices.Equal(got, want) {
			t.Fatalf("List = %v, want %v", got, want)
		}
	})

	t.Run("leaves out a symlink to a file", func(t *testing.T) {
		root := testtree.With(t, map[string]string{"a.txt": ""})
		testtree.Symlink(t, filepath.Join(root, "a.txt"), filepath.Join(root, "link.txt"))

		got, err := List(root, nil, nil)

		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"a.txt"}; !slices.Equal(got, want) {
			t.Fatalf("List = %v, want %v", got, want)
		}
	})

	t.Run("leaves out a file matching an ignore glob", func(t *testing.T) {
		root := testtree.With(t, map[string]string{"a.txt": "", "build/out.bin": ""})

		got, err := List(root, []string{"build/**"}, nil)

		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"a.txt"}; !slices.Equal(got, want) {
			t.Fatalf("List = %v, want %v", got, want)
		}
	})

	t.Run("treats a .git folder like any other folder", func(t *testing.T) {
		root := testtree.With(t, map[string]string{"a.txt": "", ".git/HEAD": ""})

		got, err := List(root, nil, nil)

		if err != nil {
			t.Fatal(err)
		}
		if want := []string{".git/HEAD", "a.txt"}; !slices.Equal(got, want) {
			t.Fatalf("List = %v, want %v", got, want)
		}
	})

	t.Run("skips ignored /** subtrees without descending while keeping sibling folders", func(t *testing.T) {
		root := testtree.With(t, map[string]string{
			"a.txt":                     "",
			".git/blocked/secret":       "",
			".github/workflows/ci.yaml": "",
			"pkg/vendor/blocked/dep.go": "",
			"pkg/src/main.go":           "",
		})
		for _, blocked := range []string{filepath.Join(root, ".git/blocked"), filepath.Join(root, "pkg/vendor/blocked")} {
			if err := os.Chmod(blocked, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(blocked, 0o700) })
		}

		got, err := List(root, []string{".git/**", "**/vendor/**"}, nil)

		if err != nil {
			t.Fatalf("List descended into ignored subtree: %v", err)
		}
		if want := []string{".github/workflows/ci.yaml", "a.txt", "pkg/src/main.go"}; !slices.Equal(got, want) {
			t.Fatalf("List = %v, want %v", got, want)
		}
	})

	t.Run("keeps files inside a folder matched only by a single-star ignore pattern", func(t *testing.T) {
		root := testtree.With(t, map[string]string{
			"a/top.txt":     "",
			"a/sub/deep.go": "",
		})

		got, err := List(root, []string{"a/*"}, nil)

		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"a/sub/deep.go"}; !slices.Equal(got, want) {
			t.Fatalf("List = %v, want %v", got, want)
		}
	})
}
