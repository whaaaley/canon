package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

func TestRunReportsAllToolsAndLoad(t *testing.T) {
	for _, program := range []string{"git", "hyperfine", "rsync"} {
		if _, err := exec.LookPath(program); err != nil {
			t.Skipf("comparison requires %s", program)
		}
	}
	if _, err := findGNUTime(); err != nil {
		t.Skip("comparison requires GNU time, as /usr/bin/time or gtime, for its -f %M memory report")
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
	head, err := exec.Command("git", "-C", project, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	originalRead := readBuild
	t.Cleanup(func() { readBuild = originalRead })
	readBuild = func(string) (*debug.BuildInfo, error) {
		return &debug.BuildInfo{Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: strings.TrimSpace(string(head))}, {Key: "vcs.modified", Value: "false"}}}, nil
	}

	tools := []struct {
		name, version, config, marker string
	}{
		{"canon", "v1.2.3", "canon.toml", "not (contains|matches)"},
		{"alint", "2.3.4", ".alint.yml", "file_content_forbidden"},
		{"ast-grep", "3.4.5", "sgrules/shared.yml", "kind: source_file|selector: call_expression"},
	}
	args := []string{"compare", "1"}
	for _, tool := range tools {
		executable := filepath.Join(root, tool.name)
		write(executable, "#!/bin/sh\nset -eu\n"+
			"if [ \"$1\" = --version ]; then echo '"+tool.name+" "+tool.version+"'; exit 0; fi\n"+
			"case \"$1\" in check|scan) ;; *) exit 2 ;; esac\n"+
			"test -f README.md || exit 2\n"+
			"test ! -e untracked.txt || exit 2\n"+
			"grep -qE '"+tool.marker+"' '"+tool.config+"' || exit 2\n"+
			"exit 1\n", 0o755)
		args = append(args, executable)
	}
	loads := []float64{1.25, 1.25, 3.5}
	originalLoad := readLoad
	t.Cleanup(func() { readLoad = originalLoad })
	readLoad = func() float64 {
		value := loads[0]
		loads = loads[1:]
		return value
	}
	t.Chdir(project)
	originalArgs := os.Args
	t.Cleanup(func() { os.Args = originalArgs })
	os.Args = append(args, project)
	main()

	raw, err := os.ReadFile("results.json")
	if err != nil {
		t.Fatal(err)
	}
	var result results
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if result.Project != "sample" || result.Checks != 9 || result.Runs != 1 || len(result.Workloads) != 4 || result.Workloads[0].Files != 1+configFiles || result.Workloads[1].Files != widePackages*wideFilesPerPackage+3+configFiles {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.Load.Before != 1.25 || result.Load.After != 3.5 {
		t.Fatalf("load before %v and after %v, want 1.25 and 3.5", result.Load.Before, result.Load.After)
	}
	for i, w := range result.Workloads {
		want := len(tools)
		if i >= 2 {
			want = 2
		}
		if len(w.Rows) != want {
			t.Fatalf("workload %s has %d rows, want %d", w.Name, len(w.Rows), want)
		}
	}
	for i, row := range result.Workloads[1].Rows {
		want := tools[i]
		if (row.Tool == "canon") != (row.Commit != "") {
			t.Errorf("row %s has commit %q; only canon's row names one", row.Tool, row.Commit)
		}
		if row.Tool != want.name || row.Version != want.version || row.Time.Median <= 0 {
			t.Errorf("unexpected result row: %+v, want %s %s", row, want.name, want.version)
		}
	}
	write("charts.json", chartsWith(4, []string{"canon", "alint", "ast-grep"}), 0o644)
	os.Args = []string{"compare", "--fill", root}
	main()
	charts, err := os.ReadFile("charts.json")
	if err != nil || strings.Count(string(charts), `"version":"v1.2.3"`) != 8 {
		t.Fatalf("charts.json names canon's version %d times, want 8: %v", strings.Count(string(charts), `"version":"v1.2.3"`), err)
	}
	peaks, err := os.ReadFile(filepath.Join(root, "peaks.txt"))
	if err != nil || strings.Count(string(peaks), "Maximum resident set size") != 30 {
		t.Fatalf("got the error %v and the peaks\n%s", err, peaks)
	}
	if _, err := os.Stat(filepath.Join(root, "times.json")); err != nil {
		t.Fatal(err)
	}
}

const configFiles = 4

func TestKeep(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "parsed")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Run("refuses a folder that exists", func(t *testing.T) {
		dst := filepath.Join(root, "old")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		err := keepTree(src, dst)
		if err == nil || !strings.Contains(err.Error(), dst) {
			t.Fatalf("keepTree into an existing folder: %v", err)
		}
		if _, err := os.Stat(filepath.Join(dst, "parsed")); err == nil {
			t.Fatal("keepTree copied into an existing folder")
		}
	})
	t.Run("copies into a new folder", func(t *testing.T) {
		dst := filepath.Join(root, "new")
		if err := keepTree(src, dst); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dst, "a.go")); err != nil {
			t.Fatal(err)
		}
	})
}

func TestRefusesWhenBusy(t *testing.T) {
	load := maxLoad(runtime.GOOS, runtime.NumCPU()) + 1
	if os.Getenv("COMPARE_BUSY_CHILD") == "1" {
		readLoad = func() float64 { return load }
		os.Args = []string{"compare", "x", "a", "b", "c", "d"}
		main()
		return
	}
	run := func(extra ...string) (int, string, bool) {
		t.Helper()
		dir := t.TempDir()
		cmd := exec.Command(os.Args[0], "-test.run=^TestRefusesWhenBusy$")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), append([]string{"COMPARE_BUSY_CHILD=1"}, extra...)...)
		out, _ := cmd.CombinedOutput()
		_, err := os.Stat(filepath.Join(dir, "results.json"))
		return cmd.ProcessState.ExitCode(), string(out), err == nil
	}
	code, out, wrote := run("BENCH_ANY_LOAD=")
	if code != 2 || !strings.Contains(out, fmt.Sprintf("load is %.2f", load)) || wrote {
		t.Fatalf("busy: exit %d, wrote results %v, output %q", code, wrote, out)
	}
	code, out, _ = run("BENCH_ANY_LOAD=1")
	if code != 2 || strings.Contains(out, "load is") || !strings.Contains(out, "runs must be a positive integer") {
		t.Fatalf("BENCH_ANY_LOAD=1: exit %d, output %q", code, out)
	}
}

func TestCountFilesStopsAtAFolderItCannotRead(t *testing.T) {
	absent := filepath.Join(t.TempDir(), "absent")
	if count, err := countFiles(absent); err == nil || !strings.Contains(err.Error(), absent) {
		t.Fatalf("counted %d with %v", count, err)
	}
}

func TestReadLoadFallsBackToSysctlMacLoad(t *testing.T) {
	originalPath, originalSysctl := loadavgPath, sysctlLoad
	t.Cleanup(func() { loadavgPath, sysctlLoad = originalPath, originalSysctl })
	loadavgPath = filepath.Join(t.TempDir(), "absent")
	sysctlLoad = func() ([]byte, error) { return []byte("{ 1.23 4.56 7.89 }\n"), nil }
	if got := readLoad(); got != 1.23 {
		t.Fatalf("readLoad with sysctl output = %v, want 1.23", got)
	}
	sysctlLoad = func() ([]byte, error) { return nil, nil }
	if got := readLoad(); got != 0 {
		t.Fatalf("readLoad with empty sysctl output = %v, want 0", got)
	}
}

func TestMaxLoadAllowsAnIdleMac(t *testing.T) {
	if got := maxLoad("linux", 12); got != 1.5 {
		t.Fatalf("linux limit %v, want 1.5", got)
	}
	if got := maxLoad("darwin", 8); got != 4 {
		t.Fatalf("darwin limit %v, want 4", got)
	}
}

func TestSpreadOfTakesTheMiddle(t *testing.T) {
	for _, c := range []struct {
		values []float64
		want   spread
	}{
		{[]float64{3, 1, 2}, spread{1, 2, 3}},
		{[]float64{4, 1, 3, 2}, spread{1, 2.5, 4}},
	} {
		if got := spreadOf(c.values); got != c.want {
			t.Errorf("spreadOf(%v) is %v, want %v", c.values, got, c.want)
		}
	}
}

func TestMillisecondsReadsEachRunOfEachCommand(t *testing.T) {
	got, err := milliseconds([]byte(`{"results":[{"command":"a","times":[0.0015,0.0020004],"exit_codes":[1,1]},{"command":"b","times":[1],"exit_codes":[0]}]}`))
	if want := "[[1.5 2] [1000]]"; err != nil || fmt.Sprint(got) != want {
		t.Fatalf("milliseconds gives %v and %v, want %s", got, err, want)
	}
}

func TestMillisecondsRefusesACommandThatEndsDifferently(t *testing.T) {
	if got, err := milliseconds([]byte(`{"results":[{"command":"a","times":[1,1],"exit_codes":[0,2]}]}`)); err == nil {
		t.Fatalf("milliseconds gives %v for a command that failed once", got)
	}
}

func TestQuotedKeepsEachWordWhole(t *testing.T) {
	if got, want := quoted([]string{"a b", "it's"}), `'a b' 'it'\''s'`; got != want {
		t.Fatalf("quoted gives %s, want %s", got, want)
	}
}

func TestParseArgsRefusesWhatItCannotRun(t *testing.T) {
	for _, args := range [][]string{nil, {"3", "a", "b", "c"}, {"--keep", "dir"}, {"x", "a", "b", "c", "d"}, {"0", "a", "b", "c", "d"}} {
		if got, err := parseArgs(args); err == nil {
			t.Errorf("parseArgs(%q) gives %+v", args, got)
		}
	}
	got, err := parseArgs([]string{"--keep", "dir", "3", "a", "b", "c", "d"})
	if want := (options{keep: "dir", project: "d", canon: "a", alint: "b", astGrep: "c", runs: 3}); err != nil || got != want {
		t.Fatalf("parseArgs gives %+v and %v, want %+v", got, err, want)
	}
}
