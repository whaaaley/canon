package files

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/whaaaley/decide/src/testtree"
)

func TestCompile(t *testing.T) {
	cases := []struct {
		name  string
		glob  string
		path  string
		match bool
	}{
		{"a star matches within one segment", "src/*.go", "src/main.go", true},
		{"a star stops at a slash", "src/*.go", "src/cli/cli.go", false},
		{"a double star matches any number of segments", "src/**", "src/cli/cli.go", true},
		{"a double star matches a file directly inside", "src/**", "src/main.go", true},
		{"a literal glob matches only its own path", "README.md", "README.md", true},
		{"a literal glob matches no other path", "README.md", "docs/README.md", false},
		{"a glob keeps spaces in a path", "my tools/**", "my tools/a.txt", true},
		{"a double star matches a name holding a newline", "src/**", "src/a\nb.go", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Compile(c.glob).MatchString(c.path); got != c.match {
				t.Fatalf("Compile(%q) matching %q = %v, want %v", c.glob, c.path, got, c.match)
			}
		})
	}
}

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
