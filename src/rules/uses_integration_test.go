package rules

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/whaaaley/canon/src/testtree"
)

const sharedRule = "version = 4\n[[rule]]\ntitle = \"shared\"\npaths = [\"**/*.go\"]\nwhy = \"reason\"\nclaims = [{ op = \"contains\", value = \"x\" }]\n"

func using(entries string) string {
	return "version = 4\nignore = []\nuses = [" + entries + "]\n[keys]\n"
}

func TestUses(t *testing.T) {
	t.Run("reads each shared file after the project's own and marks its rules and patterns", func(t *testing.T) {
		pattern := "[patterns.word]\nregex = \"x+\"\nhits = [\"x\"]\nmisses = [\"y\"]\n"
		for _, own := range []string{FileName, ".canon/canon.toml"} {
			root := testtree.With(t, map[string]string{own: using(`"shared/go.toml"`) + rule, "shared/go.toml": sharedRule + pattern})

			file, problems, err := Load(root)

			if err != nil || len(problems) != 0 || len(file.Rules) != 2 {
				t.Fatalf("err %v, problems %q, rules %+v", err, problems, file.Rules)
			}
			if r := file.Rules[0]; r.Shared || r.File != own {
				t.Errorf("own rule %+v", r)
			}
			if r := file.Rules[1]; !r.Shared || r.File != "shared/go.toml" {
				t.Errorf("shared rule %+v", r)
			}
			if !file.Patterns["word"].Shared || !slices.Equal(file.Uses, []string{"shared/go.toml"}) {
				t.Errorf("patterns %+v, uses %q", file.Patterns, file.Uses)
			}
		}
	})

	t.Run("reports entries it will not read", func(t *testing.T) {
		root := testtree.With(t, map[string]string{
			".canon/canon.toml": using(`"../go.toml", "/go.toml", "shared", "a/./b.toml", "a\\b.toml", ".canon/docs.toml", "s.toml", "s.toml"`) + rule,
			".canon/docs.toml":  sharedRule,
			"s.toml":            sharedRule,
		})

		_, problems, err := Load(root)

		want := []string{
			`uses "../go.toml" must be the path of a .toml file inside the project`,
			`uses "/go.toml" must be the path of a .toml file inside the project`,
			`uses "shared" must be the path of a .toml file inside the project`,
			`uses "a/./b.toml" must be the path of a .toml file inside the project`,
			`uses "a\\b.toml" must be the path of a .toml file inside the project`,
			`uses ".canon/docs.toml", which is read already`,
			`uses "s.toml", which is read already`,
		}
		for i := range want {
			want[i] = ".canon/canon.toml: " + want[i]
		}
		if err != nil || !slices.Equal(problems, want) {
			t.Fatalf("err %v, problems %q, want %q", err, problems, want)
		}
	})

	t.Run("holds a shared file to what a second rules file may hold", func(t *testing.T) {
		shared := "version = 4\nignore = []\nuses = []\n[keys]\n\"test.coverage\" = { scope = \"file\" }\n" + rule
		root := testtree.With(t, map[string]string{FileName: using(`"s.toml"`) + "\"test.coverage\" = { scope = \"file\" }\n" + rule, "s.toml": shared})

		_, problems, err := Load(root)

		want := []string{
			"s.toml: ignore belongs only in canon.toml",
			"s.toml: uses belongs only in canon.toml",
			"s.toml: key test.coverage is also defined in canon.toml",
			`"t": used by 2 rules, in canon.toml and s.toml`,
		}
		if err != nil || !slices.Equal(problems, want) {
			t.Fatalf("err %v, problems %q, want %q", err, problems, want)
		}
	})

	t.Run("names no file for a title one file holds twice", func(t *testing.T) {
		root := testtree.With(t, map[string]string{FileName: using(`"s.toml"`) + rule + rule, "s.toml": sharedRule})
		if _, problems, err := Load(root); err != nil || !slices.Equal(problems, []string{`"t": used by 2 rules`}) {
			t.Fatalf("err %v, problems %q", err, problems)
		}
	})

	t.Run("refuses a shared file that is missing or has another version", func(t *testing.T) {
		missing := testtree.With(t, map[string]string{FileName: using(`"s.toml"`) + rule})
		if _, _, err := Load(missing); refusal(t, err) != "canon: s.toml not found" {
			t.Error(err)
		}
		other := testtree.With(t, map[string]string{FileName: using(`"s.toml"`) + rule, "s.toml": "version = 5\n"})
		if _, _, err := Load(other); refusal(t, err) != "canon: s.toml has version 5, and this canon reads version 4" {
			t.Error(err)
		}
	})

	t.Run("refuses the project's own version before reading any shared file", func(t *testing.T) {
		for _, entries := range []string{`"missing.toml"`, `"../s.toml"`} {
			other := strings.Replace(using(entries), "version = 4", "version = 5", 1) + rule
			if _, err := load(t, other); refusal(t, err) != "canon: canon.toml has version 5, and this canon reads version 4" {
				t.Error(err)
			}
		}
	})

	t.Run("reports a shared file reached through a symlink, inside the project or out", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("making a symlink on Windows needs a right the tests may lack")
		}
		outside := testtree.With(t, map[string]string{"s.toml": sharedRule})
		for link, target := range map[string]string{"team.toml": "shared/s.toml", "team": "shared", "out.toml": filepath.Join(outside, "s.toml"), "out": outside} {
			name := link
			if !strings.HasSuffix(link, ".toml") {
				name += "/s.toml"
			}
			root := testtree.With(t, map[string]string{FileName: using(`"`+name+`"`) + rule, "shared/s.toml": sharedRule})
			if err := os.Symlink(target, filepath.Join(root, link)); err != nil {
				t.Fatal(err)
			}

			_, problems, err := Load(root)

			if want := []string{`canon.toml: uses "` + name + `" must not pass through a symlink`}; err != nil || !slices.Equal(problems, want) {
				t.Errorf("err %v, problems %q, want %q", err, problems, want)
			}
		}
	})
}
