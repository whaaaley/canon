package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestComparisonReportsAllTools(t *testing.T) {
	for _, program := range []string{"git", "rsync", "/usr/bin/time"} {
		if _, err := exec.LookPath(program); err != nil {
			t.Skipf("comparison requires %s", program)
		}
	}
	if out, err := exec.Command("/usr/bin/time", "--version").CombinedOutput(); err != nil || !strings.Contains(string(out), "GNU") {
		t.Skip("comparison requires GNU time at /usr/bin/time for its -f %M memory report")
	}
	root := t.TempDir()
	project := filepath.Join(root, "sample")
	if err := os.Mkdir(project, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(path, contents string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(path, []byte(contents), mode); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = project
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write(filepath.Join(project, "README.md"), "# Sample\n", 0o644)
	write(filepath.Join(project, "untracked.txt"), "skip\n", 0o644)
	write(filepath.Join(project, "canon.toml"), "old config\n", 0o644)
	git("init", "-q")
	git("add", "README.md", "canon.toml")
	git("-c", "user.name=Test", "-c", "user.email=test@example.invalid",
		"-c", "commit.gpgsign=false", "commit", "-qm", "fixture")
	git("tag", "v1.2.3")

	tools := []struct {
		name, version, config, marker string
	}{
		{"canon", "v1.2.3", "canon.toml", "not contains"},
		{"alint", "2.3.4", ".alint.yml", "file_content_forbidden"},
		{"Archgate", "3.4.5", ".archgate/adrs/ARCH-001-shared-checks.rules.ts", "ctx.report.violation"},
	}
	args := []string{"compare", "1"}
	for _, tool := range tools {
		executable := filepath.Join(root, tool.name)
		write(executable, "#!/bin/sh\nset -eu\n"+
			"if [ \"$1\" = --version ]; then echo '"+tool.name+" "+tool.version+"'; exit 0; fi\n"+
			"test \"$1\" = check || exit 2\n"+
			"test -f README.md || exit 2\n"+
			"test ! -e untracked.txt || exit 2\n"+
			"grep -q '"+tool.marker+"' '"+tool.config+"' || exit 2\n"+
			"exit 1\n", 0o755)
		args = append(args, executable)
	}
	types := filepath.Join(root, "rules.d.ts")
	write(types, "// fixture\n", 0o644)
	t.Chdir(project)
	originalArgs := os.Args
	t.Cleanup(func() { os.Args = originalArgs })
	os.Args = append(args, types, project)
	main()

	raw, err := os.ReadFile("results.json")
	if err != nil {
		t.Fatal(err)
	}
	var result results
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if result.Project != "sample" || result.Checks != 11 || result.Runs != 1 || len(result.Workloads) != 2 || result.Workloads[0].Files != 1 || result.Workloads[1].Files != widePackages*wideFilesPerPackage+3 {
		t.Fatalf("unexpected result: %+v", result)
	}
	svg, err := os.ReadFile("results.svg")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range result.Workloads {
		if len(w.Rows) != len(tools) {
			t.Fatalf("workload %s has %d rows, want %d", w.Name, len(w.Rows), len(tools))
		}
	}
	for i, row := range result.Workloads[1].Rows {
		want := tools[i]
		if row.Tool != want.name || row.Version != want.version || row.Time.Median <= 0 {
			t.Errorf("unexpected result row: %+v, want %s %s", row, want.name, want.version)
		}
		if !strings.Contains(string(svg), want.name) || !strings.Contains(string(svg), want.version) {
			t.Errorf("chart lacks %s %s", want.name, want.version)
		}
	}
}
