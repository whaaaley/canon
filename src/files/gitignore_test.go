package files

import (
	"strings"
	"testing"

	"github.com/whaaaley/canon/src/testtree"
)

func TestGitIgnore(t *testing.T) {
	g := ParseGitIgnore([]byte("# comment\n\n*.log\n!keep.log\nbuild/\n/only-root.txt\ndocs/**/draft.md\n\\#hash\ntrail \n*.tm[!p]\n**/cache\nvendor/**\ncafé.txt\n*/\x2f\n?/\x2f\n"))
	cases := []struct {
		path  string
		isDir bool
		want  bool
	}{
		{"a.log", false, true},
		{"deep/b.log", false, true},
		{"keep.log", false, false},
		{"build", true, true},
		{"build", false, false},
		{"src/build", true, true},
		{"only-root.txt", false, true},
		{"sub/only-root.txt", false, false},
		{"docs/draft.md", false, true},
		{"docs/a/b/draft.md", false, true},
		{"#hash", false, true},
		{"trail", false, true},
		{"x.tmx", false, true},
		{"x.tmp", false, false},
		{"a/cache", true, true},
		{"café.txt", false, true},
		{"cafe.txt", false, false},
		{"vendor/x/y.go", false, true},
		{"comment", false, false},
		{"src/a.go", false, false},
		{"src", true, false},
		{"src/lib", true, false},
		{"c", true, false},
	}
	for _, c := range cases {
		if got := g.Ignored(c.path, c.isDir); got != c.want {
			t.Errorf("Ignored(%q, %v) = %v, want %v", c.path, c.isDir, got, c.want)
		}
	}
	if race {
		return
	}
	for _, p := range []string{"deep/b.log", "café.txt"} {
		if n := testing.AllocsPerRun(20, func() { g.Ignored(p, false) }); n != 0 {
			t.Fatalf("Ignored(%q) allocates %v times, want 0", p, n)
		}
	}
}

func TestListSkipsGitIgnored(t *testing.T) {
	root := testtree.With(t, map[string]string{"build/out.o": "x", "a.log": "x", "keep.log": "x", "src/a.go": "x", "build/keep.log": "x"})
	got, _, err := List(root, nil, ParseGitIgnore([]byte("build/\n*.log\n!keep.log\n")))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"keep.log", "src/a.go"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("List = %v, want %v", got, want)
	}
}

func TestGitIgnorePatterns(t *testing.T) {
	for _, c := range []struct {
		pattern, path string
		want          bool
	}{
		{"[[:alpha:]].c", "a.c", true},
		{"[[:alpha:]].c", "1.c", false},
		{"[]x]", "x", true},
		{"[]x]", "]", true},
		{"[\\]]q", "]q", true},
		{"a[/]b", "a/b", false},
		{"a[!x]b", "a/b", false},
		{"a[!x]b", "ayb", true},
		{"a[.-0]b", "a/b", false},
		{"a[.-0]b", "a0b", true},
		{"a[[:punct:]]b", "a/b", false},
		{"a[[:punct:]]b", "a-b", true},
		{"[a-c].txt", "b.txt", true},
		{"[a-c].txt", "d.txt", false},
		{"a[/]x[bc]", "ax", false},
		{"a[/]x[bc]", "ab", false},
		{"[[:ascii:]]q", "aq", false},
		{"[[:word:]]q", "aq", false},
		{"[A-\\]]q", "Aq", true},
		{"[A-\\]]q", "Zq", true},
		{"[A-\\]]q", "]q", true},
		{"[A-\\]]q", "aq", false},
		{"a[[:space:]]b", "a b", true},
		{"a[[:space:]]b", "a\vb", false},
		{"a[![:space:]]b", "a\vb", true},
		{"a[![:space:]]b", "a b", false},
		{"[z-a]", "z", true},
		{"a[/]b", "a0b", false},
		{"a[.-/]b", "a0b", false},
		{"a[.-/]b", "a.b", true},
		{"a[/-.]b", "a0b", false},
		{"[z-a]", "a", false},
		{"x[!z-a]", "xz", false},
		{"x[!z-a]", "xa", true},
		{"x[", "x[", false},
		{"[?", "[a", false},
		{"**[", "b[", false},
		{"[", "[", false},
		{"[[:unknown:]]", "u]", false},
		{"[[:unknown:]]", "u", false},
		{"[[[[[\\]", "[[[[[]", false},
		{`a\\ `, `a\`, true},
		{`a\\ `, `a `, false},
		{`a\\ b`, `a\ b`, true},
		{`a\\ b`, `a b`, false},
		{`a\ `, `a `, true},
		{`a\`, `a\`, false},
		{"a?", "aé", false},
		{"a??", "aé", true},
		{"a[!b][!b]", "aé", true},
		{"[é][é]", "é", true},
		{"[é]", "é", false},
		{"[é]?", "é", true},
		{"???", "€", true},
		{"?", "€", false},
		{"****/b", "ab", false},
		{"****/b", "x/b", true},
		{"x**/b", "x/y/b", true},
		{"?**/b", "x/y/b", false},
		{"[ab]**/c", "a/x/c", false},
		{"a/***", "a/x/y", true},
		{`**\/b`, "a/x/b", true},
		{`**\/b`, "b", false},
		{"plain.txt\r\r", "plain.txt\r", true},
		{"plain.txt\r\r", "plain.txt", false},
		{"ab\x00cd", "ab", true},
		{"ab\x00cd", "abcd", false},
		{"a*\x00zz", "ax", true},
		{"ab\r\x00cd", "ab\r", true},
		{"ab \x00cd", "ab", true},
		{"ab\x00cd\r", "ab", true},
		{"x\x00\nab", "ab", true},
		{`\!**/b`, "!a/x/b", false},
		{`\#**/b`, "#a/x/b", false},
		{`\!**/b`, "!a/b", true},
		{"**/b", "x\ny/b", true},
		{"a/**", "a/x\ny", true},
	} {
		if got := ParseGitIgnore([]byte(c.pattern+"\n")).Ignored(c.path, false); got != c.want {
			t.Errorf("%q against %q = %v, want %v", c.pattern, c.path, got, c.want)
		}
	}
}

func TestGitIgnoreReadsPastALongLine(t *testing.T) {
	g := ParseGitIgnore([]byte("# " + strings.Repeat("x", 70000) + "\nplain.txt\n"))
	if !g.Ignored("plain.txt", false) {
		t.Fatal("a rule after a 70000-byte line was dropped")
	}
}

func TestGitIgnoreDropsEachFileByteOrderMark(t *testing.T) {
	g := ParseGitIgnore([]byte("\ufeffexcluded.txt\n")).Parse([]byte("\ufeffsecret.txt"))
	for _, p := range []string{"excluded.txt", "secret.txt"} {
		if !g.Ignored(p, false) {
			t.Errorf("%s is not ignored though its file's first rule, after a byte-order mark, names it", p)
		}
	}
}
