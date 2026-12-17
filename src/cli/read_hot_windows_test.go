package cli

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/whaaaley/canon/src/testtree"
)

func TestGovernedReaderRefusesJunctions(t *testing.T) {
	root := testtree.With(t, map[string]string{"real/a.txt": "secret", "plain/b.txt": "ok"})
	for _, link := range []string{"src", filepath.Join("plain", "sub")} {
		out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(root, link), filepath.Join(root, "real")).CombinedOutput()
		if err != nil {
			t.Fatalf("mklink /J: %v\n%s", err, out)
		}
	}
	reader, err := newGovernedReader(root)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.close()

	for _, p := range []string{"src/a.txt", "plain/sub/a.txt"} {
		if _, err := reader.read(p); err == nil {
			t.Fatalf("%s: read through a junction", p)
		}
	}
	got, err := reader.read("plain/b.txt")
	if err != nil || string(got) != "ok" {
		t.Fatalf("plain/b.txt: got %q, %v", got, err)
	}
}
