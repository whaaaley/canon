package main

import (
	"debug/buildinfo"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

type check struct {
	kind checkKind
	glob string
	text string
}

type spread struct {
	Min    float64 `json:"min"`
	Median float64 `json:"median"`
	Max    float64 `json:"max"`
}

type row struct {
	Tool    string `json:"tool"`
	Version string `json:"version"`
	Commit  string `json:"commit,omitempty"`
	Time    spread `json:"time"`
	Memory  spread `json:"memory"`
}

type workload struct {
	Name  string `json:"name"`
	Files int    `json:"files"`
	Rows  []row  `json:"rows"`
}

type results struct {
	Go        string     `json:"go"`
	Platform  string     `json:"platform"`
	Arch      string     `json:"arch"`
	Project   string     `json:"project"`
	Checks    int        `json:"checks"`
	Runs      int        `json:"runs"`
	Workloads []workload `json:"workloads"`
	Sizes     []size     `json:"sizes"`
	Load      load       `json:"load"`
}

type load struct {
	Before float64 `json:"before"`
	After  float64 `json:"after"`
}

var readLoad = func() float64 {
	text, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0
	}
	first, _, _ := strings.Cut(string(text), " ")
	value, err := strconv.ParseFloat(first, 64)
	if err != nil {
		return 0
	}
	return value
}

type size struct {
	Tool    string `json:"tool"`
	Version string `json:"version"`
	Lines   int    `json:"lines"`
}

type upstream struct {
	repo, tag, ext string
}

var upstreams = map[string]upstream{
	"alint":    {"https://github.com/asamarts/alint", "v%s", ".rs"},
	"ast-grep": {"https://github.com/ast-grep/ast-grep", "%s", ".rs"},
}

const (
	widePackages        = 20
	wideFilesPerPackage = 500
)

type tool struct {
	name  string
	run   []string
	write func(dir string, rules []check)
}

func main() {
	if err := busy(readLoad(), os.Getenv("BENCH_ANY_LOAD") != ""); err != nil {
		fail(err.Error())
	}
	keep := ""
	if len(os.Args) > 2 && os.Args[1] == "--keep" {
		keep = os.Args[2]
		os.Args = append(os.Args[:1], os.Args[3:]...)
		must(checkKeep(keep))
	}
	if len(os.Args) != 6 {
		fail("usage: compare [--keep <dir>] <runs> <canon> <alint> <ast-grep> <project>")
	}
	runs, err := strconv.Atoi(os.Args[1])
	if err != nil || runs < 1 {
		fail("compare: runs must be a positive integer")
	}
	steadyPages()
	if gnuTime == "" {
		fail("compare: needs GNU time, as /usr/bin/time on Linux or gtime from Homebrew's gnu-time on macOS")
	}
	tools := []tool{
		{"canon", []string{os.Args[2], "check"}, writeCanon},
		{"alint", []string{os.Args[3], "check", "--format", "json"}, writeAlint},
		{"ast-grep", []string{os.Args[4], "scan", "--no-ignore", "vcs"}, writeAstGrep},
	}
	codeTools := []tool{tools[0], tools[2]}

	scratch, err := os.MkdirTemp("", "compare")
	if err != nil {
		fail(err.Error())
	}
	defer os.RemoveAll(scratch)

	abs, err := filepath.Abs(os.Args[5])
	must(err)
	project := filepath.Base(abs)
	dir := filepath.Join(scratch, project)
	must(os.MkdirAll(dir, 0o755))
	listed, err := exec.Command("git", "-C", abs, "ls-files", "-z").Output()
	must(err)
	cmd := exec.Command("rsync", "-a", "--from0", "--ignore-missing-args", "--files-from=-", "--exclude=sgconfig.yml", "--exclude=sgrules", "--exclude=.alint.yml", "--exclude=canon.toml", "--exclude=.canon", "--exclude=decisions.toml", abs+"/", dir+"/")
	cmd.Stdin = strings.NewReader(string(listed))
	if outText, err := cmd.CombinedOutput(); err != nil {
		fail("compare: copying " + os.Args[5] + ": " + string(outText))
	}
	must(exec.Command("git", "-C", dir, "init", "-q").Run())

	wide := filepath.Join(scratch, "wide")
	writeWide(wide)
	skipped := filepath.Join(scratch, "skipped")
	writeCode(skipped, "var example = \"text without the prohibited token\"")
	parsed := filepath.Join(scratch, "parsed")
	writeCode(parsed, "var example = \"text naming panic and Fatal and Print\"")
	files := widePackages * wideFilesPerPackage
	before := readLoad()
	out := results{
		Go:       runtime.Version(),
		Platform: runtime.GOOS,
		Arch:     runtime.GOARCH,
		Project:  project,
		Checks:   len(sharedChecks),
		Runs:     runs,
		Workloads: []workload{
			measure(project, dir, scratch, runs, tools, sharedChecks),
			measure(fmt.Sprintf("%d generated files", files), wide, scratch, runs, tools, sharedChecks),
			measure(fmt.Sprintf("Code patterns, %d generated files lacking their words", files), skipped, scratch, runs, codeTools, codeChecks),
			measure(fmt.Sprintf("Code patterns, %d generated files parsed", files), parsed, scratch, runs, codeTools, codeChecks),
		},
	}
	out.Load = load{before, readLoad()}
	if keep != "" {
		writeCanon(parsed, codeChecks)
		must(keepTree(parsed, keep))
	}

	for _, r := range out.Workloads[0].Rows {
		source := abs
		ext := ".go"
		if u, ok := upstreams[r.Tool]; ok {
			source, ext = filepath.Join(scratch, "source-"+r.Tool), u.ext
			clone := exec.Command("git", "clone", "-q", "--depth", "1", "--branch", fmt.Sprintf(u.tag, r.Version), u.repo, source)
			if text, err := clone.CombinedOutput(); err != nil {
				fail("compare: cloning " + u.repo + ": " + string(text))
			}
		}
		out.Sizes = append(out.Sizes, size{r.Tool, r.Version, countLines(source, ext)})
		fmt.Fprintf(os.Stderr, "size: %s %d lines\n", r.Tool, out.Sizes[len(out.Sizes)-1].Lines)
	}

	text, err := json.MarshalIndent(out, "", "  ")
	must(err)
	must(os.WriteFile("results.json", append(text, '\n'), 0o644))
	for _, part := range chartParts {
		must(os.WriteFile(part.file, []byte(draw(out, part)), 0o644))
	}
	fmt.Printf("wrote results.json and its three charts for %s and %s\n", out.Workloads[0].Name, out.Workloads[1].Name)
}

func writeWide(dir string) {
	body := []byte("package sample\n" + strings.Repeat("var example = \"text without the prohibited token\"\n", 40))
	for i := range widePackages {
		folder := filepath.Join(dir, "src", fmt.Sprintf("pkg%02d", i))
		must(os.MkdirAll(folder, 0o755))
		for j := range wideFilesPerPackage {
			must(os.WriteFile(filepath.Join(folder, fmt.Sprintf("file%04d.go", j)), body, 0o644))
		}
	}
	must(os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module sample\n"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Sample\n\n## License\n"), 0o644))
	must(exec.Command("git", "-C", dir, "init", "-q").Run())
}

func writeCode(dir, line string) {
	body := []byte("package sample\n" + strings.Repeat(line+"\n", 40))
	for i := range widePackages {
		folder := filepath.Join(dir, "src", fmt.Sprintf("pkg%02d", i))
		must(os.MkdirAll(folder, 0o755))
		for j := range wideFilesPerPackage {
			must(os.WriteFile(filepath.Join(folder, fmt.Sprintf("file%04d.go", j)), body, 0o644))
		}
	}
	must(os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Sample\n"), 0o644))
	must(exec.Command("git", "-C", dir, "init", "-q").Run())
}

func measure(name, dir, scratch string, runs int, tools []tool, checks []check) workload {
	cleanConfigs(dir)
	for _, t := range tools {
		t.write(dir, checks)
	}
	w := workload{Name: name, Files: countFiles(dir)}
	for _, t := range tools {
		probe := exec.Command(t.run[0], t.run[1:]...)
		probe.Dir = dir
		text, _ := probe.CombinedOutput()
		if code := probe.ProcessState.ExitCode(); code != 0 && code != 1 {
			fail(fmt.Sprintf("compare: %s exited %d in %s:\n%s", t.name, code, name, text))
		}
	}
	seconds := make([][]float64, len(tools))
	mib := make([][]float64, len(tools))
	for range runs + 1 {
		for i, t := range tools {
			seconds[i] = append(seconds[i], timeWall(dir, t.run)*1000)
			mib[i] = append(mib[i], measureRSS(dir, scratch, t.run))
		}
	}
	for i, t := range tools {
		version, commit := versionOf(t)
		r := row{t.name, version, commit, spreadOf(seconds[i][1:]), spreadOf(mib[i][1:])}
		w.Rows = append(w.Rows, r)
		fmt.Fprintf(os.Stderr, "%s: %s %.1f ms %.1f MiB\n", name, t.name, r.Time.Median, r.Memory.Median)
	}
	cleanConfigs(dir)
	return w
}

var versionPattern = regexp.MustCompile(`v?[0-9]+\.[0-9]+\.[0-9]+[^\s,)]*`)

func versionOf(t tool) (string, string) {
	if t.name == "canon" {
		return canonVersion(t.run[0])
	}
	text, err := exec.Command(t.run[0], "--version").Output()
	if err != nil {
		fail(fmt.Sprintf("compare: reading the %s version: %v", t.name, err))
	}
	v := versionPattern.FindString(string(text))
	if v == "" {
		fail(fmt.Sprintf("compare: no version in %s --version output: %q", t.name, text))
	}
	return v, ""
}

var readBuild = buildinfo.ReadFile

func canonVersion(path string) (string, string) {
	info, err := readBuild(path)
	if err != nil {
		fail(fmt.Sprintf("compare: reading canon's build info: %v", err))
	}
	settings := map[string]string{}
	for _, s := range info.Settings {
		settings[s.Key] = s.Value
	}
	commit := settings["vcs.revision"]
	if commit == "" || settings["vcs.modified"] != "false" {
		fail("compare: canon was not built from a clean commit, so its numbers could not be tied to one")
	}
	text, err := exec.Command("git", "describe", "--tags", "--always", commit).Output()
	if err != nil {
		fail(fmt.Sprintf("compare: naming canon's commit %s: %v", commit, err))
	}
	return strings.TrimSpace(string(text)), commit
}

func cleanConfigs(dir string) {
	_ = os.Remove(filepath.Join(dir, "canon.toml"))
	_ = os.RemoveAll(filepath.Join(dir, ".canon"))
	_ = os.Remove(filepath.Join(dir, "decisions.toml"))
	_ = os.Remove(filepath.Join(dir, ".alint.yml"))
	_ = os.Remove(filepath.Join(dir, "sgconfig.yml"))
	_ = os.RemoveAll(filepath.Join(dir, "sgrules"))
}

func timeWall(dir string, args []string) float64 {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	start := time.Now()
	runMeasured(cmd, args[0])
	return time.Since(start).Seconds()
}

func measureRSS(dir, scratch string, args []string) float64 {
	rssFile := filepath.Join(scratch, "rss.txt")
	must(os.WriteFile(rssFile, nil, 0o600))
	timeArgs := append([]string{"-q", "-o", rssFile, "-f", "%M", "--"}, args...)
	cmd := exec.Command(gnuTime, timeArgs...)
	cmd.Dir = dir
	runMeasured(cmd, args[0])
	raw, err := os.ReadFile(rssFile)
	must(err)
	kb, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
	must(err)
	return kb / 1024
}

var gnuTime = findGNUTime()

func findGNUTime() string {
	for _, name := range []string{"/usr/bin/time", "gtime"} {
		found, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		if out, err := exec.Command(found, "--version").CombinedOutput(); err == nil && strings.Contains(string(out), "GNU") {
			return found
		}
	}
	return ""
}

func runMeasured(cmd *exec.Cmd, tool string) {
	if err := cmd.Run(); err != nil && cmd.ProcessState.ExitCode() != 1 {
		fail(fmt.Sprintf("compare: measuring %s: %v", tool, err))
	}
}

func countFiles(dir string) int {
	count := 0
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() {
			count++
		}
		return nil
	})
	return count
}

func writeCanon(dir string, rules []check) {
	lines := []string{"version = 4", `ignore = [".git/**"]`, "uses = []", "", "[keys]"}
	var patterns []string
	for i, c := range rules {
		lines = append(lines, "", "[[rule]]", fmt.Sprintf("title = %q", "check "+strconv.Itoa(i+1)), fmt.Sprintf("paths = [%q]", c.glob), `why = "shared check"`)
		switch c.kind {
		case forbid:
			lines = append(lines, fmt.Sprintf(`claims = [{ op = "not contains", value = %q }]`, c.text))
		case forbidPattern:
			name := "pattern-" + strconv.Itoa(len(patterns)/5+1)
			lines = append(lines, fmt.Sprintf(`claims = [{ op = "not matches", pattern = %q }]`, name))
			samples := patternSamples[c.text]
			patterns = append(patterns, "", "[patterns."+name+"]", fmt.Sprintf("regex = %q", c.text), fmt.Sprintf("hits = [%q]", samples[0]), fmt.Sprintf("misses = [%q]", samples[1]))
		case forbidCode:
			name := "code-" + strconv.Itoa(i+1)
			lines = append(lines, fmt.Sprintf(`claims = [{ op = "not matches", pattern = %q }]`, name))
			samples := codeSamples[c.text]
			patterns = append(patterns, "", "[patterns."+name+"]", `language = "go"`, fmt.Sprintf("code = %q", c.text), fmt.Sprintf("hits = [%q]", samples[0]), fmt.Sprintf("misses = [%q]", samples[1]))
		case require:
			lines = append(lines, fmt.Sprintf(`claims = [{ op = "contains", value = %q, each = true }]`, c.text))
		}
	}
	lines = append(lines, patterns...)
	must(os.WriteFile(filepath.Join(dir, "canon.toml"), []byte(strings.Join(lines, "\n")+"\n"), 0o644))
}

func writeAlint(dir string, rules []check) {
	lines := []string{"version: 1", "rules:"}
	for i, c := range rules {
		lines = append(lines, fmt.Sprintf("  - id: check-%d", i+1), "    level: error")
		switch c.kind {
		case forbid:
			lines = append(lines, "    kind: file_content_forbidden", fmt.Sprintf("    paths: %q", c.glob), fmt.Sprintf("    pattern: %q", regexp.QuoteMeta(c.text)))
		case forbidPattern:
			lines = append(lines, "    kind: file_content_forbidden", fmt.Sprintf("    paths: %q", c.glob), fmt.Sprintf("    pattern: %q", c.text))
		case require:
			lines = append(lines, "    kind: file_content_matches", fmt.Sprintf("    paths: %q", c.glob), fmt.Sprintf("    pattern: %q", regexp.QuoteMeta(c.text)))
		case forbidCode:
			fail("alint has no code checks")
		}
	}
	must(os.WriteFile(filepath.Join(dir, ".alint.yml"), []byte(strings.Join(lines, "\n")+"\n"), 0o644))
}

func writeAstGrep(dir string, rules []check) {
	var lines []string
	for i, c := range rules {
		if c.kind == forbidCode {
			context := "'func f() { " + c.text + " }'"
			lines = append(lines, "---", fmt.Sprintf("id: check-%d", i+1), "language: go", "severity: error", "message: shared check", fmt.Sprintf("files: [%q]", c.glob), "rule:", "  pattern:", "    context: "+context, "    selector: call_expression")
			continue
		}
		pattern := regexp.QuoteMeta(c.text)
		if c.kind == forbidPattern {
			pattern = c.text
		}
		language, root := "go", "source_file"
		if strings.HasSuffix(c.glob, ".md") {
			language, root = "markdown", "document"
		}
		lines = append(lines, "---", fmt.Sprintf("id: check-%d", i+1), "language: "+language, "severity: error", "message: shared check", fmt.Sprintf("files: [%q]", c.glob), "rule:", "  kind: "+root)
		quoted := "'" + strings.ReplaceAll(pattern, "'", "''") + "'"
		if c.kind == require {
			lines = append(lines, "  not:", "    regex: "+quoted)
		} else {
			lines = append(lines, "  regex: "+quoted)
		}
	}
	must(os.MkdirAll(filepath.Join(dir, "sgrules"), 0o755))
	must(os.WriteFile(filepath.Join(dir, "sgrules", "shared.yml"), []byte(strings.Join(lines, "\n")+"\n"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "sgconfig.yml"), []byte("ruleDirs: [sgrules]\n"), 0o644))
}

func spreadOf(values []float64) spread {
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return spread{sorted[0], sorted[len(sorted)/2], sorted[len(sorted)-1]}
}

var skippedDir = regexp.MustCompile(`(^|/)(vendor|third_party|testdata|fixtures|grammars)/`)

func countLines(dir, ext string) int {
	listed, err := exec.Command("git", "-C", dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard").Output()
	must(err)
	total := 0
	for name := range strings.SplitSeq(strings.TrimRight(string(listed), "\x00"), "\x00") {
		if filepath.Ext(name) != ext || skippedDir.MatchString(name) {
			continue
		}
		text, err := os.ReadFile(filepath.Join(dir, name))
		must(err)
		total += codeLines(string(text))
	}
	return total
}

func codeLines(text string) int {
	if strings.Contains(text, "Code generated") || strings.Contains(text, "@generated") {
		return 0
	}
	n, block := 0, false
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case block:
			if _, after, ok := strings.Cut(line, "*/"); ok {
				block = false
				if strings.TrimSpace(after) != "" {
					n++
				}
			}
		case line == "" || strings.HasPrefix(line, "//"):
		case strings.HasPrefix(line, "/*"):
			block = !strings.Contains(line, "*/")
		default:
			n++
		}
	}
	return n
}

func draw(out results, part chartPart) string {
	const width, barX, barMax, barH, rowStep = 720, 110, 520.0, 14, 22
	title := part.title
	subtitle := fmt.Sprintf("Median of %d runs, %s on %s %s", out.Runs, out.Go, out.Platform, out.Arch)
	lines := []string{
		`<style>.label, .value, .title, .heading { font: 13px ui-sans-serif, system-ui, sans-serif; fill: #6e7781 } .title { font-size: 14px; font-weight: 600 } .value { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12px } .heading { font-weight: 600; fill: #8c959f } .section { font: 600 13px ui-sans-serif, system-ui, sans-serif; fill: #6e7781 } .theirs { fill: #8c959f; fill-opacity: 0.6 } .ours { fill: #2f81f7 }</style>`,
		fmt.Sprintf(`<text x="0" y="16" class="title">%s</text>`, title),
		fmt.Sprintf(`<text x="%d" y="16" text-anchor="end" class="label">%s</text>`, width, subtitle),
	}
	var ours string
	var theirs []string
	for _, r := range out.Workloads[0].Rows {
		if r.Tool == "canon" {
			ours = "canon " + r.Version
		} else {
			theirs = append(theirs, r.Tool+" "+r.Version)
		}
	}
	theirsX := 18 + 7*len(ours) + 24
	lines = append(lines,
		`<rect x="0" y="29" width="12" height="12" rx="2" class="ours"/>`,
		fmt.Sprintf(`<text x="18" y="40" class="label">%s</text>`, ours),
		fmt.Sprintf(`<rect x="%d" y="29" width="12" height="12" rx="2" class="theirs"/>`, theirsX),
		fmt.Sprintf(`<text x="%d" y="40" class="label">%s</text>`, theirsX+18, strings.Join(theirs, ", ")))
	metrics := part.metrics
	y := 52
	for _, w := range out.Workloads {
		if len(metrics) == 0 {
			break
		}
		y += 26
		lines = append(lines, fmt.Sprintf(`<text x="0" y="%d" class="section">%s, %d files</text>`, y, w.Name, w.Files))
		for _, m := range metrics {
			y += 24
			lines = append(lines, fmt.Sprintf(`<text x="0" y="%d" class="heading">%s</text>`, y, m.heading))
			y += 8
			longest := 0.0
			for _, r := range w.Rows {
				longest = max(longest, m.value(r))
			}
			for _, r := range w.Rows {
				val := m.value(r)
				bar := max(val/longest*barMax, 2.0)
				cls := "theirs"
				if r.Tool == "canon" {
					cls = "ours"
				}
				lines = append(lines,
					fmt.Sprintf(`<text x="0" y="%d" class="label">%s</text>`, y+11, r.Tool),
					fmt.Sprintf(`<rect x="%d" y="%d" width="%.1f" height="%d" rx="3" class="%s"/>`, barX, y, bar, barH, cls),
					fmt.Sprintf(`<text x="%d" y="%d" text-anchor="end" class="value">%.1f %s</text>`, width, y+11, val, m.unit))
				y += rowStep
			}
		}
	}
	if part.sizes && len(out.Sizes) > 0 {
		y += 24
		lines = append(lines, fmt.Sprintf(`<text x="0" y="%d" class="heading">Lines of code, without blanks, comments or generated code (shorter is smaller)</text>`, y))
		y += 8
		longest := 0
		for _, sz := range out.Sizes {
			longest = max(longest, sz.Lines)
		}
		for _, sz := range out.Sizes {
			cls := "theirs"
			if sz.Tool == "canon" {
				cls = "ours"
			}
			lines = append(lines,
				fmt.Sprintf(`<text x="0" y="%d" class="label">%s</text>`, y+11, sz.Tool),
				fmt.Sprintf(`<rect x="%d" y="%d" width="%.1f" height="%d" rx="3" class="%s"/>`, barX, y, max(float64(sz.Lines)/float64(longest)*barMax, 2.0), barH, cls),
				fmt.Sprintf(`<text x="%d" y="%d" text-anchor="end" class="value">%d lines</text>`, width, y+11, sz.Lines))
			y += rowStep
		}
	}
	head := []string{
		fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" role="img" aria-label="%s. %s">`, width, y+10, title, subtitle),
	}
	return strings.Join(append(append(head, lines...), "</svg>", ""), "\n")
}

func must(err error) {
	if err != nil {
		fail("compare: " + err.Error())
	}
}

func fail(message string) {
	fmt.Fprintln(os.Stderr, message)
	os.Exit(2)
}

func checkKeep(dir string) error {
	if _, err := os.Lstat(dir); err == nil {
		return fmt.Errorf("compare: --keep folder %s exists", dir)
	}
	return nil
}

func keepTree(src, dst string) error {
	if err := checkKeep(dst); err != nil {
		return err
	}
	return exec.Command("cp", "-a", src, dst).Run()
}

type metric struct {
	heading string
	unit    string
	value   func(row) float64
}

type chartPart struct {
	file    string
	title   string
	metrics []metric
	sizes   bool
}

var chartParts = []chartPart{
	{"results-time.svg", "Time per check: canon, alint and ast-grep", []metric{{"Time per check, in ms (shorter is faster)", "ms", func(r row) float64 { return r.Time.Median }}}, false},
	{"results-memory.svg", "Peak memory per check: canon, alint and ast-grep", []metric{{"Peak memory per check, in MiB (shorter is less)", "MiB", func(r row) float64 { return r.Memory.Median }}}, false},
	{"results-size.svg", "Size of each project: canon, alint and ast-grep", nil, true},
}

const maxLoad = 1.5

func busy(load float64, anyLoad bool) error {
	if anyLoad || load <= maxLoad {
		return nil
	}
	return fmt.Errorf("compare: the one-minute load is %.2f, above %.1f, so other work would skew the timings; wait for a quiet machine, or set BENCH_ANY_LOAD=1 to run anyway", load, maxLoad)
}
