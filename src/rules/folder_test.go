package rules

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/whaaaley/canon/src/testtree"
)

func folder(t *testing.T, files map[string]string) (File, []string, error) {
	t.Helper()
	tree := map[string]string{}
	for name, text := range files {
		tree[filepath.Join(FolderName, name)] = text
	}
	return Load(testtree.With(t, tree))
}

func TestFolder(t *testing.T) {
	other := "version = 4\n" + rule

	t.Run("merges every file and tags each rule with its file", func(t *testing.T) {
		file, problems, err := folder(t, map[string]string{
			"canon.toml": header + "[patterns.word]\nregex = \"x+\"\nhits = [\"x\"]\nmisses = [\"y\"]\n",
			"docs.toml":  "version = 4\n[[rule]]\ntitle = \"u\"\npaths = [\"a\"]\nwhy = \"reason\"\nclaims = [{ op = \"matches\", pattern = \"word\" }]\n",
			"code.toml":  other,
		})
		if err != nil || len(problems) != 0 {
			t.Fatalf("err %v, problems %v", err, problems)
		}
		var got []string
		for _, r := range file.Rules {
			got = append(got, r.File+" "+r.Title)
		}
		if want := []string{".canon/code.toml t", ".canon/docs.toml u"}; !slices.Equal(got, want) {
			t.Fatalf("rules %v, want %v", got, want)
		}
		if _, ok := file.Keys["test.coverage"]; !ok {
			t.Fatalf("keys %v", file.Keys)
		}
	})

	t.Run("a lone root file in the folder works", func(t *testing.T) {
		file, problems, err := folder(t, map[string]string{"canon.toml": header + rule})
		if err != nil || len(problems) != 0 || file.Rules[0].File != ".canon/canon.toml" {
			t.Fatalf("err %v, problems %v, file %+v", err, problems, file.Rules)
		}
	})

	t.Run("reports file problems with the file's name", func(t *testing.T) {
		_, problems, err := folder(t, map[string]string{
			"canon.toml": header + rule,
			"a.toml":     "version = 4\nignore = []\n[keys]\n\"test.coverage\" = { scope = \"file\" }\n[patterns.word]\nregex = \"x\"\nhits = [\"x\"]\nmisses = [\"y\"]\n[[rule]]\ntitle = \"t\"\n",
			"b.toml":     "version = 4\n[patterns.word]\nregex = \"x\"\nhits = [\"x\"]\nmisses = [\"y\"]\n",
			"c.toml":     "version = 4\n",
		})
		want := []string{
			".canon/a.toml: ignore belongs only in .canon/canon.toml",
			".canon/a.toml: key test.coverage is also defined in .canon/canon.toml",
			".canon/b.toml: pattern word is also defined in .canon/a.toml",
			".canon/c.toml: holds no rules, keys or patterns",
			`.canon/a.toml: "t": missing paths`,
			`.canon/a.toml: "t": missing why`,
			`"t": used by 2 rules`,
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range want {
			if !slices.Contains(problems, w) {
				t.Errorf("missing %q in %q", w, problems)
			}
		}
	})

	t.Run("stops at files it cannot read as rules", func(t *testing.T) {
		_, problems, err := folder(t, map[string]string{"canon.toml": header + rule, "d.txt": "", "e.toml": "version = ["})
		want := []string{".canon/d.txt: .canon/ holds only .toml files", ".canon/e.toml: line 1: toml: array is incomplete"}
		if err != nil || !slices.Equal(problems, want) {
			t.Fatalf("err %v, problems %q", err, problems)
		}
	})

	t.Run("refuses a version that differs in any file", func(t *testing.T) {
		_, _, err := folder(t, map[string]string{"canon.toml": header + rule, "a.toml": "version = 3\n" + rule})
		if got := refusal(t, err); got != "canon: .canon/a.toml has version 3, and this canon reads version 4, where each matches and not matches claim names a pattern in [patterns]" {
			t.Fatal(got)
		}
	})

	t.Run("refuses a folder with no root file", func(t *testing.T) {
		_, _, err := folder(t, map[string]string{"a.toml": other})
		if got := refusal(t, err); got != "canon: .canon/ has no canon.toml" {
			t.Fatal(got)
		}
	})

	t.Run("refuses both forms together", func(t *testing.T) {
		root := testtree.With(t, map[string]string{FileName: header + rule, ".canon/canon.toml": header + rule})
		if _, _, err := Load(root); refusal(t, err) != "canon: canon.toml and .canon/ both exist; keep one" {
			t.Fatal(err)
		}
	})

	t.Run("refuses a .canon that is not a folder", func(t *testing.T) {
		root := testtree.With(t, map[string]string{FolderName: ""})
		if _, _, err := Load(root); refusal(t, err) != "canon: .canon must be a folder" {
			t.Fatal(err)
		}
	})

	t.Run("returns a read error", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows ignores folder permission bits, so chmod cannot make .canon unreadable")
		}
		for _, blocked := range []string{FolderName, FolderName + "/canon.toml", FolderName + "/docs.toml", FileName} {
			tree := map[string]string{".canon/canon.toml": header, ".canon/docs.toml": header}
			if blocked == FileName {
				tree = map[string]string{FileName: header}
			}
			root := testtree.With(t, tree)
			if err := os.Chmod(filepath.Join(root, blocked), 0o300); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(filepath.Join(root, blocked), 0o755) })
			if _, _, err := Load(root); !errors.Is(err, fs.ErrPermission) {
				t.Fatalf("an unreadable %s gave %v, want its read error", blocked, err)
			}
		}
	})
}
