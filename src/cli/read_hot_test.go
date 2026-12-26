package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/whaaaley/canon/src/check"
	"github.com/whaaaley/canon/src/testtree"
)

func openReader(t *testing.T, files map[string]string) *governedReader {
	t.Helper()
	reader, err := newGovernedReader(testtree.With(t, files))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reader.Close)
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
		got, err := reader.Read(p)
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

func TestReadTextStopsAtTheStartOfABigBinaryFile(t *testing.T) {
	start := "\x89PNG\x00" + strings.Repeat("a", check.BinaryPrefix-5)
	late := strings.Repeat("a", check.BinaryPrefix) + "\x00" + strings.Repeat("b", peekOver)
	files := map[string]string{
		"small.png":     "\x89PNG\x00 word",
		"big.png":       start + strings.Repeat("b", peekOver),
		"over.png":      start + strings.Repeat("b", fileLimit),
		"late.txt":      late,
		"big.txt":       strings.Repeat("text\n", fileLimit/5),
		"over.txt":      strings.Repeat("x", fileLimit+1),
		"after/one.txt": "one",
	}
	reader := openReader(t, files)
	for _, c := range []struct {
		name string
		path string
		want string
		err  error
	}{
		{"a binary file over the limit gives its first bytes", "over.png", start, nil},
		{"a small binary file is read whole", "small.png", files["small.png"], nil},
		{"a big binary file gives its first bytes", "big.png", start, nil},
		{"a zero byte after the first bytes leaves it text", "late.txt", late, nil},
		{"a big text file is read whole", "big.txt", files["big.txt"], nil},
		{"a text file over the limit is refused", "over.txt", "", errTooLarge},
		{"a small file after a refused one is read whole", "after/one.txt", "one", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := reader.ReadText(c.path)
			if !errors.Is(err, c.err) || string(got) != c.want {
				t.Fatalf("got %d bytes, %v; want %d bytes, %v", len(got), err, len(c.want), c.err)
			}
		})
	}
	if _, err := reader.Read("over.png"); !errors.Is(err, errTooLarge) {
		t.Fatalf("a whole read of a binary file over the limit: got %v, want %v", err, errTooLarge)
	}
}

func TestGovernedReaderAllocatesOncePerFile(t *testing.T) {
	files := map[string]string{"src/a.go": "package a", "src/b.go": "package b", "src/c.go": "package c"}
	reader := openReader(t, files)
	n := testing.AllocsPerRun(200, func() {
		for p := range files {
			if _, err := reader.Read(p); err != nil {
				t.Fatal(err)
			}
		}
	})
	if n > float64(len(files)) {
		t.Fatalf("reading %d files allocates %v times, want at most one per file", len(files), n)
	}
}

func BenchmarkGovernedReaderRead(b *testing.B) {
	reader, err := newGovernedReader(testtree.With(b, map[string]string{"src/a.go": "package a\n\nfunc A() {}\n"}))
	if err != nil {
		b.Fatal(err)
	}
	defer reader.Close()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := reader.Read("src/a.go"); err != nil {
			b.Fatal(err)
		}
	}
}
