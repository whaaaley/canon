package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

const (
	widePackages        = 20
	wideFilesPerPackage = 500
	wideFiles           = widePackages * wideFilesPerPackage
	codeWorkload        = "Code patterns, "
)

type options struct {
	keep, project         string
	canon, alint, astGrep string
	runs                  int
}

func parseArgs(args []string) (options, error) {
	var asked options
	if len(args) > 1 && args[0] == "--keep" {
		asked.keep, args = args[1], args[2:]
	}
	if len(args) != 5 {
		return options{}, errors.New("usage: compare [--keep <dir>] <runs> <canon> <alint> <ast-grep> <project>")
	}
	runs, err := strconv.Atoi(args[0])
	if err != nil || runs < 1 {
		return options{}, errors.New("runs must be a positive integer")
	}
	asked.runs, asked.canon, asked.alint, asked.astGrep, asked.project = runs, args[1], args[2], args[3], args[4]
	return asked, nil
}

type tool struct {
	name   string
	run    []string
	config func(rules []check) ([]textFile, error)
}

type corpus struct {
	name, dir string
	tools     []tool
	checks    []check
}

type corpora struct{ project, wide, skipped, parsed string }

func corporaOf(project string, at corpora, asked options) []corpus {
	tools := []tool{
		{"canon", []string{asked.canon, "check"}, canonConfig},
		{"alint", []string{asked.alint, "check", "--format", "json"}, alintConfig},
		{"ast-grep", []string{asked.astGrep, "scan", "--no-ignore", "vcs"}, astGrepConfig},
	}
	codeTools := []tool{tools[0], tools[2]}
	return []corpus{
		{project, at.project, tools, sharedChecks},
		{fmt.Sprintf("%d generated files", wideFiles), at.wide, tools, sharedChecks},
		{fmt.Sprintf("%s%d generated files lacking their words", codeWorkload, wideFiles), at.skipped, codeTools, codeChecks},
		{fmt.Sprintf("%s%d generated files parsed", codeWorkload, wideFiles), at.parsed, codeTools, codeChecks},
	}
}

func codeFile(line string) string {
	return "package sample\n" + strings.Repeat(line+"\n", 40)
}

type bench struct {
	scratch, gnuTime string
	runs             int
	progress         io.Writer
}

func (b bench) measure(c corpus) (workload, error) {
	if err := prepare(c); err != nil {
		return workload{}, err
	}
	files, err := countFiles(c.dir)
	if err != nil {
		return workload{}, err
	}
	commands := make([][]string, len(c.tools))
	for i, t := range c.tools {
		commands[i] = t.run
	}
	timed, err := hyperfine(c.dir, b.scratch, b.runs, commands)
	if err != nil {
		return workload{}, err
	}
	times, err := milliseconds(timed)
	if err != nil {
		return workload{}, err
	}
	w := workload{Name: c.name, Files: files}
	for i, t := range c.tools {
		r, err := b.rowOf(t, c.dir, times[i])
		if err != nil {
			return workload{}, err
		}
		w.Rows = append(w.Rows, r)
		fmt.Fprintf(b.progress, "%s: %s %.1f ms %.1f MiB\n", c.name, t.name, r.Time.Median, r.Memory.Median)
	}
	return w, cleanConfigs(c.dir)
}

func prepare(c corpus) error {
	if err := cleanConfigs(c.dir); err != nil {
		return err
	}
	for _, t := range c.tools {
		files, err := t.config(c.checks)
		if err != nil {
			return err
		}
		if err := writeFiles(c.dir, files); err != nil {
			return err
		}
	}
	for _, t := range c.tools {
		text, code, err := runIn(c.dir, t.run)
		if code != 0 && code != 1 {
			return fmt.Errorf("%s ended with %v in %s:\n%s", t.name, err, c.name, text)
		}
	}
	return nil
}

func (b bench) rowOf(t tool, dir string, times []float64) (row, error) {
	mib := make([]float64, b.runs)
	for n := range mib {
		text, err := peak(dir, b.scratch, b.gnuTime, t.run)
		if err != nil {
			return row{}, fmt.Errorf("measuring %s: %w", t.name, err)
		}
		kib, err := strconv.ParseFloat(strings.TrimSpace(string(text)), 64)
		if err != nil {
			return row{}, err
		}
		mib[n] = kib / 1024
	}
	version, commit, err := versionOf(t)
	return row{t.name, version, commit, spreadOf(times), spreadOf(mib)}, err
}

var versionPattern = regexp.MustCompile(`v?[0-9]+\.[0-9]+\.[0-9]+[^\s,)]*`)

func versionOf(t tool) (version, commit string, err error) {
	if t.name == "canon" {
		return canonVersion(t.run[0])
	}
	text, err := versionText(t.run[0])
	if err != nil {
		return "", "", fmt.Errorf("reading the %s version: %w", t.name, err)
	}
	version = versionPattern.FindString(string(text))
	if version == "" {
		return "", "", fmt.Errorf("no version in %s --version output: %q", t.name, text)
	}
	return version, "", nil
}

func canonVersion(program string) (version, commit string, err error) {
	info, err := readBuild(program)
	if err != nil {
		return "", "", fmt.Errorf("reading canon's build info: %w", err)
	}
	settings := map[string]string{}
	for _, s := range info.Settings {
		settings[s.Key] = s.Value
	}
	commit = settings["vcs.revision"]
	if commit == "" || settings["vcs.modified"] != "false" {
		return "", "", errors.New("canon was not built from a clean commit, so its numbers could not be tied to one")
	}
	name, err := nameCommit(commit)
	if err != nil {
		return "", "", fmt.Errorf("naming canon's commit %s: %w", commit, err)
	}
	return strings.TrimSpace(string(name)), commit, nil
}

func quoted(command []string) string {
	words := make([]string, len(command))
	for i, word := range command {
		words[i] = "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
	}
	return strings.Join(words, " ")
}

func loadOf(text []byte) float64 {
	first, _, _ := strings.Cut(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(text)), "{")), " ")
	value, err := strconv.ParseFloat(first, 64)
	if err != nil {
		return 0
	}
	return value
}

func maxLoad(goos string, cpus int) float64 {
	if goos == "darwin" {
		return float64(cpus) / 2
	}
	return 1.5
}

func busy(load float64, anyLoad bool) error {
	limit := maxLoad(runtime.GOOS, runtime.NumCPU())
	if anyLoad || load <= limit {
		return nil
	}
	return fmt.Errorf("the one-minute load is %.2f, above %.1f, so other work would skew the timings; wait for a quiet machine, or set BENCH_ANY_LOAD=1 to run anyway", load, limit)
}

func (out *results) measure(b bench, all []corpus, readLoad func() float64) error {
	out.Load.Before = readLoad()
	for _, c := range all {
		w, err := b.measure(c)
		if err != nil {
			return err
		}
		out.Workloads = append(out.Workloads, w)
	}
	out.Load.After = readLoad()
	return nil
}

func keepParsed(parsed, keep string) error {
	if keep == "" {
		return nil
	}
	files, err := canonConfig(codeChecks)
	if err != nil {
		return err
	}
	if err := writeFiles(parsed, files); err != nil {
		return err
	}
	return keepTree(parsed, keep)
}

func writeResults(out results) error {
	text, err := encode(out)
	if err != nil {
		return err
	}
	if err := writeFiles(".", []textFile{{"results.json", string(text)}}); err != nil {
		return err
	}
	return writeCharts(out)
}

func measureAll(asked options, project string, b bench) error {
	at, err := buildCorpora(b.scratch, project)
	if err != nil {
		return err
	}
	name := filepath.Base(project)
	out := results{Go: runtime.Version(), Platform: runtime.GOOS, Arch: runtime.GOARCH, Project: name, Checks: len(sharedChecks), Runs: asked.runs}
	if err := out.measure(b, corporaOf(name, at, asked), readLoad); err != nil {
		return err
	}
	if err := keepParsed(at.parsed, asked.keep); err != nil {
		return err
	}
	if err := writeResults(out); err != nil {
		return err
	}
	fmt.Printf("wrote results.json and its two charts for %s and %s\n", out.Workloads[0].Name, out.Workloads[1].Name)
	return nil
}
