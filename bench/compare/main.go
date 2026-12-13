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

var textAndPathChecks = []check{
	{"forbid", "**/*.go", "panic("},
	{"forbid", "**/*.go", "fmt.Print("},
	{"forbid", "**/*.go", "TODO"},
	{"forbid", "**/*.go", "FIXME"},
	{"forbid", "**/*.md", "lorem ipsum"},
	{"require", "**/*.go", "package main"},
	{"require", "**/*.md", "## License"},
	{"exists", "README.md", ""},
	{"exists", "go.mod", ""},
}

var pathChecks = []check{
	{"exists", "README.md", ""},
	{"exists", "go.mod", ""},
	{"exists", "main.go", ""},
	{"exists", "LICENSE", ""},
	{"forbid_path", ".acpxrc.json", ""},
}

type spread struct {
	Min    float64 `json:"min"`
	Median float64 `json:"median"`
	Max    float64 `json:"max"`
}

type suiteMeta struct {
	Name   string `json:"name"`
	Checks int    `json:"checks"`
}

type row struct {
	Suite  string `json:"suite"`
	Tool   string `json:"tool"`
	Time   spread `json:"time"`
	Memory spread `json:"memory"`
}

type results struct {
	Go       string      `json:"go"`
	Platform string      `json:"platform"`
	Arch     string      `json:"arch"`
	Project  string      `json:"project"`
	Files    int         `json:"files"`
	Runs     int         `json:"runs"`
	Suites   []suiteMeta `json:"suites"`
	Rows     []row       `json:"rows"`
}

type tool struct {
	name  string
	run   []string
	write func(dir string, rules []check)
}

type suite struct {
	name  string
	title string
	rules []check
	tools []tool
}

var ruleTypes []byte

func main() {
	if len(os.Args) != 8 {
		fail("usage: compare <runs> <canon> <alint> <archgate> <rules.d.ts> <konsistent> <project>")
	}
	runs, err := strconv.Atoi(os.Args[1])
	if err != nil || runs < 1 {
		fail("compare: runs must be a positive integer")
	}
	ruleTypes, err = os.ReadFile(os.Args[5])
	if err != nil {
		fail("compare: reading Archgate's rules.d.ts: " + err.Error())
	}
	canonTool := tool{"canon", []string{os.Args[2], "check"}, writeCanon}
	alintTool := tool{"alint", []string{os.Args[3], "check", "--format", "json"}, writeAlint}
	archgateTool := tool{"Archgate", []string{os.Args[4], "check"}, writeArchgate}
	konsistentTool := tool{"konsistent", []string{os.Args[6], "check"}, writeKonsistent}
	suites := []suite{
		{
			name:  "text-and-path",
			title: "Text and path",
			rules: textAndPathChecks,
			tools: []tool{canonTool, alintTool, archgateTool},
		},
		{
			name:  "path",
			title: "Path",
			rules: pathChecks,
			tools: []tool{canonTool, alintTool, archgateTool, konsistentTool},
		},
	}

	scratch, err := os.MkdirTemp("", "compare")
	if err != nil {
		fail(err.Error())
	}
	defer os.RemoveAll(scratch)

	abs, err := filepath.Abs(os.Args[7])
	must(err)
	project := filepath.Base(abs)
	dir := filepath.Join(scratch, project)
	must(os.MkdirAll(dir, 0o755))
	// Copying only tracked files excludes gitignored folders such as poc/ and PLAN.md that alint skips via .gitignore, so every tool scans the same file set.
	listed, err := exec.Command("git", "-C", abs, "ls-files", "-z").Output()
	must(err)
	cmd := exec.Command("rsync", "-a", "--from0", "--files-from=-", "--exclude=.archgate", "--exclude=.alint.yml", "--exclude=canon.toml", "--exclude=decisions.toml", "--exclude=konsistent.json", abs+"/", dir+"/")
	cmd.Stdin = strings.NewReader(string(listed))
	if outText, err := cmd.CombinedOutput(); err != nil {
		fail("compare: copying " + os.Args[7] + ": " + string(outText))
	}
	must(exec.Command("git", "-C", dir, "init", "-q").Run())

	cleanConfigs(dir)
	out := results{
		Go:       runtime.Version(),
		Platform: runtime.GOOS,
		Arch:     runtime.GOARCH,
		Project:  project,
		Files:    countFiles(dir),
		Runs:     runs,
	}
	for _, s := range suites {
		out.Suites = append(out.Suites, suiteMeta{Name: s.name, Checks: len(s.rules)})
	}

	for _, s := range suites {
		for _, t := range s.tools {
			cleanConfigs(dir)
			t.write(dir, s.rules)
			var seconds, mib []float64
			probe := exec.Command(t.run[0], t.run[1:]...)
			probe.Dir = dir
			text, _ := probe.CombinedOutput()
			// A tool that did not finish its check exits with neither 0 nor 1, so its time would measure the refusal.
			if code := probe.ProcessState.ExitCode(); code != 0 && code != 1 {
				fail(fmt.Sprintf("compare: %s exited %d in %s (%s):\n%s", t.name, code, project, s.name, text))
			}
			for range runs + 1 {
				seconds = append(seconds, timeWall(dir, t.run)*1000)
				mib = append(mib, measureRSS(dir, scratch, t.run))
			}
			// The first run warms the file cache for the others, so it is dropped.
			out.Rows = append(out.Rows, row{s.name, t.name, spreadOf(seconds[1:]), spreadOf(mib[1:])})
			fmt.Fprintf(os.Stderr, "%s %s %.1f ms %.1f MiB\n", s.name, t.name, out.Rows[len(out.Rows)-1].Time.Median, out.Rows[len(out.Rows)-1].Memory.Median)
		}
	}

	text, err := json.MarshalIndent(out, "", "  ")
	must(err)
	must(os.WriteFile("results.json", append(text, '\n'), 0o644))
	must(os.WriteFile("results.svg", []byte(draw(out, suites)), 0o644))
	fmt.Printf("wrote results.json and results.svg for %s (%d files)\n", project, out.Files)
}

func cleanConfigs(dir string) {
	_ = os.Remove(filepath.Join(dir, "canon.toml"))
	_ = os.Remove(filepath.Join(dir, "decisions.toml"))
	_ = os.Remove(filepath.Join(dir, ".alint.yml"))
	_ = os.Remove(filepath.Join(dir, "konsistent.json"))
	_ = os.RemoveAll(filepath.Join(dir, ".archgate"))
}

func timeWall(dir string, args []string) float64 {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	start := time.Now()
	_ = cmd.Run()
	return time.Since(start).Seconds()
}

// Linux fork inherits the parent process's high-water RSS, so measuring memory through /usr/bin/time avoids inflating smaller children with compare's own Go heap.
func measureRSS(dir, scratch string, args []string) float64 {
	rssFile := filepath.Join(scratch, "rss.txt")
	timeArgs := append([]string{"-q", "-o", rssFile, "-f", "%M", "--"}, args...)
	cmd := exec.Command("/usr/bin/time", timeArgs...)
	cmd.Dir = dir
	_ = cmd.Run()
	raw, err := os.ReadFile(rssFile)
	must(err)
	kb, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
	must(err)
	return kb / 1024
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
	lines := []string{"version = 3", `ignore = [".git/**", ".archgate/**", ".alint.yml", "canon.toml", "konsistent.json"]`, "uses = []", "", "[keys]"}
	for i, c := range rules {
		lines = append(lines, "", "[[rule]]", fmt.Sprintf("title = %q", "check "+strconv.Itoa(i+1)), fmt.Sprintf("paths = [%q]", c.glob))
		switch c.kind {
		case "forbid":
			lines = append(lines, fmt.Sprintf(`claims = [{ op = "not contains", value = %q }]`, c.text))
		case "require":
			lines = append(lines, fmt.Sprintf(`claims = [{ op = "contains", value = %q }]`, c.text))
		case "exists":
			lines = append(lines, `kind = "file"`, fmt.Sprintf("exists = [%q]", c.glob))
		case "forbid_path":
			lines = append(lines, "forbidden = true")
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
		case "require":
			lines = append(lines, "    kind: file_content_matches", fmt.Sprintf("    paths: %q", c.glob), fmt.Sprintf("    pattern: %q", regexp.QuoteMeta(c.text)))
		case "exists":
			lines = append(lines, "    kind: file_exists", fmt.Sprintf("    paths: %q", c.glob))
		case "forbid_path":
			lines = append(lines, "    kind: file_absent", fmt.Sprintf("    paths: %q", c.glob))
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
		pattern := "/" + strings.ReplaceAll(regexp.QuoteMeta(c.text), "/", `\/`) + "/"
		ts = append(ts, fmt.Sprintf("    %q: {", "check-"+strconv.Itoa(i+1)), `      description: "shared check",`, "      async check(ctx) {")
		switch c.kind {
		case "forbid":
			ts = append(ts, fmt.Sprintf("        for (const m of await ctx.grepFiles(%s, %q)) ctx.report.violation({ message: %q, file: m.file, line: m.line })", pattern, c.glob, "forbidden "+c.text))
		case "require":
			ts = append(ts, fmt.Sprintf("        if ((await ctx.grepFiles(%s, %q)).length === 0) ctx.report.violation({ message: %q })", pattern, c.glob, "missing "+c.text))
		case "exists":
			ts = append(ts, fmt.Sprintf("        if ((await ctx.glob(%q)).length === 0) ctx.report.violation({ message: %q })", c.glob, "missing "+c.glob))
		case "forbid_path":
			ts = append(ts, fmt.Sprintf("        if ((await ctx.glob(%q)).length > 0) ctx.report.violation({ message: %q })", c.glob, "forbidden "+c.glob))
		}
		ts = append(ts, "      },", "    },")
	}
	ts = append(ts, "  },", "} satisfies RuleSet;", "")
	must(os.WriteFile(filepath.Join(adrs, "ARCH-001-shared-checks.rules.ts"), []byte(strings.Join(ts, "\n")), 0o644))
}

func writeKonsistent(dir string, rules []check) {
	var files, forbidden []string
	for _, c := range rules {
		switch c.kind {
		case "exists":
			files = append(files, c.glob)
		case "forbid_path":
			forbidden = append(forbidden, c.glob)
		}
	}
	mustPred := map[string]any{"haveType": "file"}
	if len(files) > 0 {
		mustPred["haveFiles"] = files
	}
	conv := map[string]any{
		"name":  "shared-path-checks",
		"paths": "konsistent.json",
		"must":  mustPred,
	}
	if len(forbidden) > 0 {
		conv["mustNot"] = map[string]any{"haveFiles": forbidden}
	}
	cfg := map[string]any{
		"version":     "v1",
		"conventions": []any{conv},
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	must(err)
	must(os.WriteFile(filepath.Join(dir, "konsistent.json"), append(data, '\n'), 0o644))
}

func spreadOf(values []float64) spread {
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return spread{sorted[0], sorted[len(sorted)/2], sorted[len(sorted)-1]}
}

func draw(out results, suites []suite) string {
	const width, barX, barMax, barH, rowStep = 720, 110, 520.0, 14, 20
	title := "canon compared with alint, Archgate and konsistent"
	subtitle := fmt.Sprintf("Median of %d runs, %s on %s %s", out.Runs, out.Go, out.Platform, out.Arch)
	lines := []string{
		fmt.Sprintf(`<style>.label, .value, .title, .heading, .sub { font: 13px ui-sans-serif, system-ui, sans-serif; fill: #6e7781 } .title { font-size: 14px; font-weight: 600 } .value { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12px } .heading { font-weight: 600; fill: #8c959f } .sub { font-size: 12px; font-weight: 600 } .theirs { fill: #8c959f; fill-opacity: 0.6 } .ours { fill: #2f81f7 }</style>`),
		fmt.Sprintf(`<text x="0" y="16" class="title">%s</text>`, title),
		fmt.Sprintf(`<text x="%d" y="16" text-anchor="end" class="label">%s</text>`, width, subtitle),
		`<rect x="0" y="29" width="12" height="12" rx="2" class="ours"/>`,
		`<text x="18" y="40" class="label">canon</text>`,
		`<rect x="100" y="29" width="12" height="12" rx="2" class="theirs"/>`,
		`<text x="118" y="40" class="label">alint, Archgate, konsistent</text>`,
	}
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
		y += 24
		for si, s := range suites {
			if si > 0 {
				y += 18
			}
			var suiteRows []row
			longest := 0.0
			for _, r := range out.Rows {
				if r.Suite == s.name {
					suiteRows = append(suiteRows, r)
					longest = max(longest, m.value(r))
				}
			}
			lines = append(lines, fmt.Sprintf(`<text x="0" y="%d" class="sub">%s (%d checks)</text>`, y, s.title, len(s.rules)))
			y += 10
			for _, r := range suiteRows {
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
	}
	head := []string{
		fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" role="img" aria-label="%s. %s">`, width, y+12, title, subtitle),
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
