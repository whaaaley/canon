package main

import (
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
	kind string
	glob string
	text string
}

var sharedChecks = []check{
	{"forbid", "**/*.go", "panic("},
	{"forbid", "**/*.go", "fmt.Print("},
	{"forbid", "**/*.go", "TODO"},
	{"forbid", "**/*.go", "FIXME"},
	{"forbid", "**/*.md", "lorem ipsum"},
	{"forbidPattern", "**/*.go", `[\t(,] ?([Kk]ind|[Oo]p|[Ss]cope|[Ss]ide)(, \w+)* string\b`},
	{"forbidPattern", "**/*.go", `\b([Kk]ind|[Oo]p|[Ss]cope|[Ss]ide) ?[!=]= ?"`},
	{"require", "**/*.go", "package main"},
	{"require", "**/*.md", "## License"},
	{"exists", "README.md", ""},
	{"exists", "go.mod", ""},
}

type spread struct {
	Min    float64 `json:"min"`
	Median float64 `json:"median"`
	Max    float64 `json:"max"`
}

type row struct {
	Tool    string `json:"tool"`
	Version string `json:"version"`
	Time    spread `json:"time"`
	Memory  spread `json:"memory"`
}

type results struct {
	Go       string `json:"go"`
	Platform string `json:"platform"`
	Arch     string `json:"arch"`
	Project  string `json:"project"`
	Files    int    `json:"files"`
	Checks   int    `json:"checks"`
	Runs     int    `json:"runs"`
	Rows     []row  `json:"rows"`
}

type tool struct {
	name  string
	run   []string
	write func(dir string, rules []check)
}

var ruleTypes []byte

func main() {
	if len(os.Args) != 7 {
		fail("usage: compare <runs> <canon> <alint> <archgate> <rules.d.ts> <project>")
	}
	runs, err := strconv.Atoi(os.Args[1])
	if err != nil || runs < 1 {
		fail("compare: runs must be a positive integer")
	}
	ruleTypes, err = os.ReadFile(os.Args[5])
	if err != nil {
		fail("compare: reading Archgate's rules.d.ts: " + err.Error())
	}
	tools := []tool{
		{"canon", []string{os.Args[2], "check"}, writeCanon},
		{"alint", []string{os.Args[3], "check", "--format", "json"}, writeAlint},
		{"Archgate", []string{os.Args[4], "check"}, writeArchgate},
	}

	scratch, err := os.MkdirTemp("", "compare")
	if err != nil {
		fail(err.Error())
	}
	defer os.RemoveAll(scratch)

	abs, err := filepath.Abs(os.Args[6])
	must(err)
	project := filepath.Base(abs)
	dir := filepath.Join(scratch, project)
	must(os.MkdirAll(dir, 0o755))
	// Copying only tracked files excludes gitignored folders such as poc/ and PLAN.md that alint skips via .gitignore, so every tool scans the same file set.
	listed, err := exec.Command("git", "-C", abs, "ls-files", "-z").Output()
	must(err)
	cmd := exec.Command("rsync", "-a", "--from0", "--files-from=-", "--exclude=.archgate", "--exclude=.alint.yml", "--exclude=canon.toml", "--exclude=decisions.toml", abs+"/", dir+"/")
	cmd.Stdin = strings.NewReader(string(listed))
	if outText, err := cmd.CombinedOutput(); err != nil {
		fail("compare: copying " + os.Args[6] + ": " + string(outText))
	}
	must(exec.Command("git", "-C", dir, "init", "-q").Run())

	cleanConfigs(dir)
	out := results{
		Go:       runtime.Version(),
		Platform: runtime.GOOS,
		Arch:     runtime.GOARCH,
		Project:  project,
		Files:    countFiles(dir),
		Checks:   len(sharedChecks),
		Runs:     runs,
	}

	for _, t := range tools {
		cleanConfigs(dir)
		t.write(dir, sharedChecks)
		var seconds, mib []float64
		probe := exec.Command(t.run[0], t.run[1:]...)
		probe.Dir = dir
		text, _ := probe.CombinedOutput()
		// A tool that did not finish its check exits with neither 0 nor 1, so its time would measure the refusal.
		if code := probe.ProcessState.ExitCode(); code != 0 && code != 1 {
			fail(fmt.Sprintf("compare: %s exited %d in %s:\n%s", t.name, code, project, text))
		}
		for range runs + 1 {
			seconds = append(seconds, timeWall(dir, t.run)*1000)
			mib = append(mib, measureRSS(dir, scratch, t.run))
		}
		// The first run warms the file cache for the others, so it is dropped.
		out.Rows = append(out.Rows, row{t.name, versionOf(t), spreadOf(seconds[1:]), spreadOf(mib[1:])})
		fmt.Fprintf(os.Stderr, "%s %.1f ms %.1f MiB\n", t.name, out.Rows[len(out.Rows)-1].Time.Median, out.Rows[len(out.Rows)-1].Memory.Median)
	}

	text, err := json.MarshalIndent(out, "", "  ")
	must(err)
	must(os.WriteFile("results.json", append(text, '\n'), 0o644))
	must(os.WriteFile("results.svg", []byte(draw(out)), 0o644))
	fmt.Printf("wrote results.json and results.svg for %s (%d files)\n", project, out.Files)
}

var versionPattern = regexp.MustCompile(`v?[0-9]+\.[0-9]+\.[0-9]+[^\s,)]*`)

// canon is built from the working tree, so its version is the checkout's; alint and Archgate report their own.
func versionOf(t tool) string {
	cmd := exec.Command(t.run[0], "--version")
	if t.name == "canon" {
		cmd = exec.Command("git", "describe", "--tags", "--always", "--dirty")
	}
	text, err := cmd.Output()
	if err != nil {
		fail(fmt.Sprintf("compare: reading the %s version: %v", t.name, err))
	}
	if t.name == "canon" {
		return strings.TrimSpace(string(text))
	}
	v := versionPattern.FindString(string(text))
	if v == "" {
		fail(fmt.Sprintf("compare: no version in %s --version output: %q", t.name, text))
	}
	return v
}

func cleanConfigs(dir string) {
	_ = os.Remove(filepath.Join(dir, "canon.toml"))
	_ = os.Remove(filepath.Join(dir, "decisions.toml"))
	_ = os.Remove(filepath.Join(dir, ".alint.yml"))
	_ = os.RemoveAll(filepath.Join(dir, ".archgate"))
}

func timeWall(dir string, args []string) float64 {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	start := time.Now()
	runMeasured(cmd, args[0])
	return time.Since(start).Seconds()
}

// Linux fork inherits the parent process's high-water RSS, so measuring memory through /usr/bin/time avoids inflating smaller children with compare's own Go heap.
func measureRSS(dir, scratch string, args []string) float64 {
	rssFile := filepath.Join(scratch, "rss.txt")
	must(os.WriteFile(rssFile, nil, 0o600))
	timeArgs := append([]string{"-q", "-o", rssFile, "-f", "%M", "--"}, args...)
	cmd := exec.Command("/usr/bin/time", timeArgs...)
	cmd.Dir = dir
	runMeasured(cmd, args[0])
	raw, err := os.ReadFile(rssFile)
	must(err)
	kb, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
	must(err)
	return kb / 1024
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
	lines := []string{"version = 3", `ignore = [".git/**", ".archgate/**", ".alint.yml", "canon.toml"]`, "uses = []", "", "[keys]"}
	for i, c := range rules {
		lines = append(lines, "", "[[rule]]", fmt.Sprintf("title = %q", "check "+strconv.Itoa(i+1)), fmt.Sprintf("paths = [%q]", c.glob), `why = "shared check"`)
		switch c.kind {
		case "forbid":
			lines = append(lines, fmt.Sprintf(`claims = [{ op = "not contains", value = %q }]`, c.text))
		case "forbidPattern":
			lines = append(lines, fmt.Sprintf(`claims = [{ op = "not matches", value = %q }]`, c.text))
		case "require":
			lines = append(lines, fmt.Sprintf(`claims = [{ op = "contains", value = %q }]`, c.text))
		case "exists":
			lines = append(lines, `kind = "file"`, fmt.Sprintf("exists = [%q]", c.glob))
		}
	}
	must(os.WriteFile(filepath.Join(dir, "canon.toml"), []byte(strings.Join(lines, "\n")+"\n"), 0o644))
}

func writeAlint(dir string, rules []check) {
	lines := []string{"version: 1", "rules:"}
	for i, c := range rules {
		lines = append(lines, fmt.Sprintf("  - id: check-%d", i+1), "    level: error")
		switch c.kind {
		case "forbid":
			lines = append(lines, "    kind: file_content_forbidden", fmt.Sprintf("    paths: %q", c.glob), fmt.Sprintf("    pattern: %q", regexp.QuoteMeta(c.text)))
		case "forbidPattern":
			lines = append(lines, "    kind: file_content_forbidden", fmt.Sprintf("    paths: %q", c.glob), fmt.Sprintf("    pattern: %q", c.text))
		case "require":
			lines = append(lines, "    kind: file_content_matches", fmt.Sprintf("    paths: %q", c.glob), fmt.Sprintf("    pattern: %q", regexp.QuoteMeta(c.text)))
		case "exists":
			lines = append(lines, "    kind: file_exists", fmt.Sprintf("    paths: %q", c.glob))
		}
	}
	must(os.WriteFile(filepath.Join(dir, ".alint.yml"), []byte(strings.Join(lines, "\n")+"\n"), 0o644))
}

func writeArchgate(dir string, rules []check) {
	adrs := filepath.Join(dir, ".archgate", "adrs")
	must(os.MkdirAll(adrs, 0o755))
	must(os.WriteFile(filepath.Join(dir, ".archgate", "rules.d.ts"), ruleTypes, 0o644))
	adr := []string{"---", "id: ARCH-001", "title: Shared checks", "domain: architecture", "rules: true", `files: ["**"]`, "---", "", "# Shared checks", ""}
	must(os.WriteFile(filepath.Join(adrs, "ARCH-001-shared-checks.md"), []byte(strings.Join(adr, "\n")), 0o644))
	ts := []string{`/// <reference path="../rules.d.ts" />`, "", "export default {", "  rules: {"}
	for i, c := range rules {
		source := regexp.QuoteMeta(c.text)
		if c.kind == "forbidPattern" {
			source = c.text
		}
		pattern := "/" + strings.ReplaceAll(source, "/", `\/`) + "/"
		ts = append(ts, fmt.Sprintf("    %q: {", "check-"+strconv.Itoa(i+1)), `      description: "shared check",`, "      async check(ctx) {")
		switch c.kind {
		case "forbid", "forbidPattern":
			ts = append(ts, fmt.Sprintf("        for (const m of await ctx.grepFiles(%s, %q)) ctx.report.violation({ message: %q, file: m.file, line: m.line })", pattern, c.glob, "forbidden "+c.text))
		case "require":
			ts = append(ts, fmt.Sprintf("        if ((await ctx.grepFiles(%s, %q)).length === 0) ctx.report.violation({ message: %q })", pattern, c.glob, "missing "+c.text))
		case "exists":
			ts = append(ts, fmt.Sprintf("        if ((await ctx.glob(%q)).length === 0) ctx.report.violation({ message: %q })", c.glob, "missing "+c.glob))
		}
		ts = append(ts, "      },", "    },")
	}
	ts = append(ts, "  },", "} satisfies RuleSet;", "")
	must(os.WriteFile(filepath.Join(adrs, "ARCH-001-shared-checks.rules.ts"), []byte(strings.Join(ts, "\n")), 0o644))
}

func spreadOf(values []float64) spread {
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return spread{sorted[0], sorted[len(sorted)/2], sorted[len(sorted)-1]}
}

func draw(out results) string {
	const width, barX, barMax, barH, rowStep = 720, 110, 520.0, 14, 22
	title := "Canon compared with alint and Archgate"
	subtitle := fmt.Sprintf("Median of %d runs, %s on %s %s", out.Runs, out.Go, out.Platform, out.Arch)
	lines := []string{
		`<style>.label, .value, .title, .heading { font: 13px ui-sans-serif, system-ui, sans-serif; fill: #6e7781 } .title { font-size: 14px; font-weight: 600 } .value { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12px } .heading { font-weight: 600; fill: #8c959f } .theirs { fill: #8c959f; fill-opacity: 0.6 } .ours { fill: #2f81f7 }</style>`,
		fmt.Sprintf(`<text x="0" y="16" class="title">%s</text>`, title),
		fmt.Sprintf(`<text x="%d" y="16" text-anchor="end" class="label">%s</text>`, width, subtitle),
	}
	var ours string
	var theirs []string
	for _, r := range out.Rows {
		if r.Tool == "canon" {
			ours = "canon " + r.Version
		} else {
			theirs = append(theirs, r.Tool+" "+r.Version)
		}
	}
	// The second key starts past the first label, at about 7px per character of the label font.
	theirsX := 18 + 7*len(ours) + 24
	lines = append(lines,
		`<rect x="0" y="29" width="12" height="12" rx="2" class="ours"/>`,
		fmt.Sprintf(`<text x="18" y="40" class="label">%s</text>`, ours),
		fmt.Sprintf(`<rect x="%d" y="29" width="12" height="12" rx="2" class="theirs"/>`, theirsX),
		fmt.Sprintf(`<text x="%d" y="40" class="label">%s</text>`, theirsX+18, strings.Join(theirs, ", ")))
	metrics := []struct {
		heading string
		unit    string
		value   func(row) float64
	}{
		{"Time per check, in ms (shorter is faster)", "ms", func(r row) float64 { return r.Time.Median }},
		{"Peak memory per check, in MiB (shorter is less)", "MiB", func(r row) float64 { return r.Memory.Median }},
	}
	y := 74
	for mi, m := range metrics {
		if mi > 0 {
			y += 32
		}
		lines = append(lines, fmt.Sprintf(`<text x="0" y="%d" class="heading">%s</text>`, y, m.heading))
		y += 14
		longest := 0.0
		for _, r := range out.Rows {
			longest = max(longest, m.value(r))
		}
		for _, r := range out.Rows {
			val := m.value(r)
			w := max(val/longest*barMax, 2.0)
			cls := "theirs"
			if r.Tool == "canon" {
				cls = "ours"
			}
			lines = append(lines,
				fmt.Sprintf(`<text x="0" y="%d" class="label">%s</text>`, y+11, r.Tool),
				fmt.Sprintf(`<rect x="%d" y="%d" width="%.1f" height="%d" rx="3" class="%s"/>`, barX, y, w, barH, cls),
				fmt.Sprintf(`<text x="%d" y="%d" text-anchor="end" class="value">%.1f %s</text>`, width, y+11, val, m.unit))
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
