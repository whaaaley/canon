//go:build unix

package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/whaaaley/canon/src/testtree"
)

func TestCheckReadsUnix(t *testing.T) {
	t.Run("reports a governed file larger than the file limit without reading it", func(t *testing.T) {
		if os.Getenv("CANON_SPARSE_CHILD") == "" {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			child := exec.CommandContext(ctx, os.Args[0], "-test.run", "^TestCheckReadsUnix$/^reports_a_governed_file_larger")
			child.Env = append(os.Environ(), "CANON_SPARSE_CHILD=1")
			if out, err := child.CombinedOutput(); err != nil {
				t.Fatalf("the check in a memory-capped child failed: %v\n%s", err, out)
			}
			return
		}
		limit := syscall.Rlimit{Cur: 4 << 30, Max: 4 << 30}
		if err := syscall.Setrlimit(syscall.RLIMIT_AS, &limit); err != nil {
			if errors.Is(err, syscall.EINVAL) {
				t.Skip("this system cannot cap the address space, so the check is not run without a memory cap")
			}
			t.Fatal(err)
		}
		files := rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "not contains", value = "panic(" }]`))
		files["src/big.txt"] = ""
		at := project(t, files)
		if err := os.Truncate(filepath.Join(at.root, "src/big.txt"), 1<<40); err != nil {
			t.Fatal(err)
		}

		code, out := at.run(t, "check")

		expect(t, code, out, 1)
		expectLine(t, out, "src/big.txt: cannot read: larger than the file limit")
	})

	t.Run("refuses a governed file replaced by a FIFO without waiting on it", func(t *testing.T) {
		root := testtree.With(t, map[string]string{})
		if err := syscall.Mkfifo(filepath.Join(root, "a.txt"), 0o600); err != nil {
			t.Fatal(err)
		}

		_, err := readFrom(t, root, "a.txt")

		if err == nil || err.Error() != "not a regular file" {
			t.Fatalf("err = %v, want not a regular file", err)
		}
	})

	t.Run("keeps an unreadable file's problem on one line when its name holds a newline", func(t *testing.T) {
		files := rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "not contains", value = "panic(" }]`))
		files["src/a\nb.go"] = "x"
		at := project(t, files)
		if err := os.Chmod(filepath.Join(at.root, "src/a\nb.go"), 0); err != nil {
			t.Fatal(err)
		}

		code, out := at.run(t, "check")

		expect(t, code, out, 1)
		expectLine(t, out, `"src/a\nb.go": cannot read: permission denied`)
	})
}

func TestRefusesWhatItCannotReadUnix(t *testing.T) {
	for blocked, says := range map[string]string{".gitignore": "canon could not read .gitignore", "src": "canon could not list the project's files", ".": "canon could not read .gitignore"} {
		files := rulesWith(rule("Rule one", `["src/**"]`, `claims = [{ op = "not contains", value = "panic(" }]`))
		files["canon.toml"] = strings.Replace(files["canon.toml"], "uses = []", "uses = []\ngitignore = true", 1)
		files[".gitignore"] = "*.md\n"
		at := project(t, files)
		if err := os.Chmod(filepath.Join(at.root, blocked), 0o100); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(filepath.Join(at.root, blocked), 0o755) })

		for _, command := range []string{"check", "uncovered"} {
			code, out := at.run(t, command)

			expect(t, code, out, 2, says, "permission denied")
		}
	}
}

func TestRefusesALinkedExcludeItCannotReadUnix(t *testing.T) {
	t.Run("unreadable commondir", func(t *testing.T) {
		at, gitDir, _ := linkedCheckout(t, false)
		if err := os.Chmod(filepath.Join(gitDir, "commondir"), 0); err != nil {
			t.Fatal(err)
		}

		code, out := at.run(t, "uncovered")

		expect(t, code, out, 2, "canon could not read .gitignore", "permission denied")
	})

	t.Run("symlinked exclude", func(t *testing.T) {
		at, _, common := linkedCheckout(t, false)
		exclude := filepath.Join(common, "info", "exclude")
		if err := os.Rename(exclude, exclude+".real"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(exclude+".real", exclude); err != nil {
			t.Fatal(err)
		}

		code, out := at.run(t, "uncovered")

		expect(t, code, out, 2, "canon could not read .gitignore")
	})
}

func TestGitIgnoreKeepsSpacesInLinkedPathsUnix(t *testing.T) {
	at, gitDir, _ := linkedCheckout(t, true)
	spaced := gitDir + " "
	if err := os.Rename(gitDir, spaced); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(at.root, ".git"), []byte("gitdir: "+spaced+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, out := at.run(t, "uncovered")

	if code != 0 || !strings.HasPrefix(out, "README.md\n1 file no rule governs\n") {
		t.Fatalf("exit %d, output %q, want the exclude read from the path ending in a space", code, out)
	}
}
