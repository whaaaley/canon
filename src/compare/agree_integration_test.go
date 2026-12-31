package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/whaaaley/canon/src/cli"
)

func TestMain(m *testing.M) {
	if strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe") == "canon" {
		dir, err := os.Getwd()
		if err != nil {
			os.Exit(2)
		}
		os.Exit(cli.Run(os.Args[1:], dir, os.Stdout))
	}
	os.Exit(m.Run())
}

func useThisCanon(t *testing.T, beside ...string) {
	t.Helper()
	for _, program := range beside {
		if _, err := exec.LookPath(program); err != nil {
			t.Skipf("agreement requires %s on PATH", program)
		}
	}
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin, name := t.TempDir(), "canon"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if os.Link(program, filepath.Join(bin, name)) != nil {
		if err := os.Symlink(program, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestToolsAgreeOnSharedChecks(t *testing.T) {
	useThisCanon(t, "alint", "ast-grep")
	dir := t.TempDir()
	files := map[string]string{
		"a.go":     "package main\n",
		"panic.go": "package main\nfunc f() { panic(\"x\") }\n",
		"print.go": "package main\nfunc f() { fmt.Print(\"x\") }\n",
		"todo.go":  "package main\nvar s = \"TODO later\"\n",
		"fixme.go": "package main\nvar s = \"FIXME later\"\n",
		"kind.go":  "package main\nfunc f(kind string) {}\n",
		"op.go":    "package main\nfunc f() { if op == \"x\" {} }\n",
		"util.go":  "package util\n",
		"empty.go": "",
		"ok.md":    "# a\n## License\n",
		"lorem.md": "# b\nlorem ipsum\n## License\n",
		"nolic.md": "# c\n",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := exec.Command("git", "-C", dir, "init", "-q").Run(); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, dir, canonConfig, sharedChecks)
	writeConfig(t, dir, alintConfig, sharedChecks)
	writeConfig(t, dir, astGrepConfig, sharedChecks)

	want := []string{
		"check-1 panic.go", "check-2 print.go", "check-3 todo.go", "check-4 fixme.go", "check-5 lorem.md",
		"check-6 kind.go", "check-7 op.go", "check-8 empty.go", "check-8 util.go", "check-9 nolic.md",
	}
	skipsEmpty := slices.DeleteFunc(slices.Clone(want), func(pair string) bool { return strings.HasSuffix(pair, " empty.go") })
	for name, c := range map[string]struct{ got, want []string }{
		"canon":    {canonPairs(t, dir), want},
		"alint":    {alintPairs(t, dir), want},
		"ast-grep": {astGrepPairs(t, dir), skipsEmpty},
	} {
		slices.Sort(c.got)
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s reported %q, want %q", name, c.got, c.want)
		}
	}
}

func writeConfig(t *testing.T, dir string, config func([]check) ([]textFile, error), rules []check) {
	t.Helper()
	files, err := config(rules)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFiles(dir, files); err != nil {
		t.Fatal(err)
	}
}

func runTool(t *testing.T, dir string, args ...string) []byte {
	t.Helper()
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil && cmd.ProcessState.ExitCode() != 1 {
		t.Fatalf("%v: %v\n%s", args, err, out)
	}
	return out
}

var canonProblem = regexp.MustCompile(`^"check (\d+)": .* (?:is held by|is not held by) (.+)$`)

func canonPairs(t *testing.T, dir string) []string {
	var pairs []string
	for _, line := range strings.Split(string(runTool(t, dir, "canon", "check")), "\n") {
		m := canonProblem.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		for _, file := range strings.Split(m[2], ", ") {
			pairs = append(pairs, "check-"+m[1]+" "+file)
		}
	}
	return pairs
}

func alintPairs(t *testing.T, dir string) []string {
	var report struct {
		Results []struct {
			ID         string `json:"id"`
			Violations []struct {
				Path string `json:"path"`
			} `json:"violations"`
		} `json:"results"`
	}
	if err := json.Unmarshal(runTool(t, dir, "alint", "check", "--format", "json"), &report); err != nil {
		t.Fatal(err)
	}
	var pairs []string
	for _, r := range report.Results {
		for _, v := range r.Violations {
			pairs = append(pairs, r.ID+" "+v.Path)
		}
	}
	return pairs
}

func astGrepPairs(t *testing.T, dir string) []string {
	var report []struct {
		RuleID string `json:"ruleId"`
		File   string `json:"file"`
	}
	if err := json.Unmarshal(runTool(t, dir, "ast-grep", "scan", "--no-ignore", "vcs", "--json=compact"), &report); err != nil {
		t.Fatal(err)
	}
	var pairs []string
	for _, r := range report {
		pairs = append(pairs, r.RuleID+" "+r.File)
	}
	return pairs
}

func TestToolsAgreeOnCodeChecks(t *testing.T) {
	useThisCanon(t, "ast-grep")
	dir := t.TempDir()
	files := map[string]string{
		"panic.go":   "package main\nfunc f() { panic(\"x\") }\n",
		"fatal.go":   "package main\nfunc f() { log.Fatal(1, 2) }\n",
		"print.go":   "package main\nfunc f() { fmt.Print() }\n",
		"string.go":  "package main\nvar s = \"panic(1) log.Fatal(1) fmt.Print(1)\"\n",
		"println.go": "package main\nfunc f() { fmt.Println(1); log.Fatalf(\"x\") }\n",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := exec.Command("git", "-C", dir, "init", "-q").Run(); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, dir, canonConfig, codeChecks)
	writeConfig(t, dir, astGrepConfig, codeChecks)
	want := []string{"check-1 panic.go", "check-2 fatal.go", "check-3 print.go"}
	for name, got := range map[string][]string{"canon": canonPairs(t, dir), "ast-grep": astGrepPairs(t, dir)} {
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s reported %q, want %q", name, got, want)
		}
	}
}
