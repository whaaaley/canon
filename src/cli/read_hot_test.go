package cli

import (
	"os"
	"testing"

	"github.com/whaaaley/canon/src/testtree"
)

func openReader(t *testing.T, files map[string]string) *governedReader {
	t.Helper()
	dir, err := os.Open(testtree.With(t, files))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dir.Close() })
	reader := newGovernedReader(int(dir.Fd()))
	t.Cleanup(reader.close)
	return reader
}

func TestGovernedReaderSwitchesFolders(t *testing.T) {
	files := map[string]string{
		"top.txt":       "top",
		"a/one.txt":     "a one",
		"a/two.txt":     "a two",
		"b/c/three.txt": "b c three",
	}
	reader := openReader(t, files)
	for _, p := range []string{"a/one.txt", "a/two.txt", "b/c/three.txt", "top.txt", "a/one.txt", "missing/x.txt", "a/two.txt"} {
		got, err := reader.read(p)
		want, ok := files[p]
		if !ok {
			if err == nil {
				t.Fatalf("%s: read a missing file", p)
			}
			continue
		}
		if err != nil || string(got) != want {
			t.Fatalf("%s: got %q, %v; want %q", p, got, err, want)
		}
	}
}

// Openat converts each file name to a C string, the one allocation per file Go's syscall package does not let canon avoid.
func TestGovernedReaderAllocatesOncePerFile(t *testing.T) {
	files := map[string]string{"src/a.go": "package a", "src/b.go": "package b", "src/c.go": "package c"}
	reader := openReader(t, files)
	n := testing.AllocsPerRun(200, func() {
		for p := range files {
			if _, err := reader.read(p); err != nil {
				t.Fatal(err)
			}
		}
	})
	if n > float64(len(files)) {
		t.Fatalf("reading %d files allocates %v times, want at most one per file", len(files), n)
	}
}
