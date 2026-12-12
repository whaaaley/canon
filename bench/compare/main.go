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
	"syscall"
	"time"
)

// check is one rule every tool states the same way.
type check struct {
	kind string
	glob string
	text string
}

// The rules each tool states for every project, as text a file must not hold, text some file must hold, and a path that must exist.
var checks = []check{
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

type spread struct {
	Min    float64 `json:"min"`
	Median float64 `json:"median"`
	Max    float64 `json:"max"`
}

type row struct {
	Project string `json:"project"`
	Tool    string `json:"tool"`
	Files   int    `json:"files"`
	Time    spread `json:"time"`
	Memory  spread `json:"memory"`
}

type results struct {
	Platform string `json:"platform"`
	Arch     string `json:"arch"`
	Runs     int    `json:"runs"`
	Checks   int    `json:"checks"`
	Rows     []row  `json:"rows"`
}

// tool names a command and how to write the shared rules for it into a folder.
type tool struct {
	name  string
	run   []string
	write func(dir string, rules []check)
}

// ruleTypes is the rules.d.ts archgate init scaffolds, which every rules file references.
var ruleTypes []byte

// Copies each project named after the run count into a scratch folder, writes the shared rules for decide, alint and Archgate into each copy, times every tool there and on an empty folder holding one rule as startup, and writes results.json and results.svg.
// Usage: compare <runs> <decide> <alint> <archgate> <rules.d.ts> <project>...
func main() {
	if len(os.Args) < 7 {
		fail("usage: compare <runs> <decide> <alint> <archgate> <rules.d.ts> <project>...")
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
		{"decide", []string{os.Args[2], "check"}, writeDecide},
		{"alint", []string{os.Args[3], "check", "--format", "json"}, writeAlint},
		{"archgate", []string{os.Args[4], "check"}, writeArchgate},
	}
	scratch, err := os.MkdirTemp("", "compare")
	if err != nil {
		fail(err.Error())
	}
	defer os.RemoveAll(scratch)

	out := results{Platform: runtime.GOOS, Arch: runtime.GOARCH, Runs: runs, Checks: len(checks)}
	startup := filepath.Join(scratch, "startup")
	must(os.MkdirAll(startup, 0o755))
	must(os.WriteFile(filepath.Join(startup, "README.md"), []byte("# startup\n"), 0o644))
	targets := [][2]string{{"startup", startup}}
	for _, project := range os.Args[6:] {
		name := filepath.Base(filepath.Clean(project))
		copied := filepath.Join(scratch, name)
		cmd := exec.Command("rsync", "-a", "--exclude=.git", "--exclude=node_modules", "--exclude=target", "--exclude=.saga", "--exclude=.archgate", "--exclude=.alint.yml", "--exclude=decisions.toml", project+"/", copied+"/")
		if outText, err := cmd.CombinedOutput(); err != nil {
			fail("compare: copying " + project + ": " + string(outText))
		}
		targets = append(targets, [2]string{name, copied})
	}

	for _, target := range targets {
		name, dir := target[0], target[1]
		rules := checks
		if name == "startup" {
			rules = []check{{"exists", "README.md", ""}}
		}
		must(exec.Command("git", "-C", dir, "init", "-q").Run())
		count := countFiles(dir)
		for _, t := range tools {
			t.write(dir, rules)
			var seconds, mib []float64
			probe := exec.Command(t.run[0], t.run[1:]...)
			probe.Dir = dir
			text, _ := probe.CombinedOutput()
			// A tool that did not finish its check exits with neither 0 nor 1, so its time would measure the refusal.
			if code := probe.ProcessState.ExitCode(); code != 0 && code != 1 {
				fail(fmt.Sprintf("compare: %s exited %d in %s:\n%s", t.name, code, name, text))
			}
			for range runs + 1 {
				s, m := timeRun(dir, t.run)
				seconds = append(seconds, s*1000)
				mib = append(mib, m)
			}
			// The first run warms the file cache for the others, so it is dropped.
			out.Rows = append(out.Rows, row{name, t.name, count, spreadOf(seconds[1:]), spreadOf(mib[1:])})
			fmt.Fprintf(os.Stderr, "%s %s %.1f ms\n", name, t.name, out.Rows[len(out.Rows)-1].Time.Median)
		}
	}

	text, err := json.MarshalIndent(out, "", "  ")
	must(err)
	must(os.WriteFile("results.json", append(text, '\n'), 0o644))
	must(os.WriteFile("results.svg", []byte(draw(out)), 0o644))
	fmt.Printf("wrote results.json and results.svg for %d projects\n", len(targets)-1)
}

// Runs the command in dir once and returns its wall time in seconds and its peak resident memory in MiB, whatever it exits with.
func timeRun(dir string, args []string) (float64, float64) {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	start := time.Now()
	_ = cmd.Run()
	elapsed := time.Since(start).Seconds()
	usage, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		fail("compare: no resource usage for " + args[0])
	}
	return elapsed, float64(usage.Maxrss) / 1024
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

func writeDecide(dir string, rules []check) {
	lines := []string{"version = 3", `ignore = [".git/**", ".archgate/**", ".alint.yml", "decisions.toml"]`, "uses = []", "", "[keys]"}
	for i, c := range rules {
		lines = append(lines, "", "[[rule]]", fmt.Sprintf("title = %q", "check "+strconv.Itoa(i+1)), fmt.Sprintf("paths = [%q]", c.glob))
		switch c.kind {
		case "forbid":
			lines = append(lines, fmt.Sprintf(`claims = [{ op = "not contains", value = %q }]`, c.text))
		case "require":
			lines = append(lines, fmt.Sprintf(`claims = [{ op = "contains", value = %q }]`, c.text))
		case "exists":
			lines = append(lines, "kind = \"file\"", fmt.Sprintf("exists = [%q]", c.glob))
		}
	}
	must(os.WriteFile(filepath.Join(dir, "decisions.toml"), []byte(strings.Join(lines, "\n")+"\n"), 0o644))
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
		}
	}
	must(os.WriteFile(filepath.Join(dir, ".alint.yml"), []byte(strings.Join(lines, "\n")+"\n"), 0o644))
}

// Writes one ADR whose rules file holds each check as the plain test a user would write against Archgate's rule context.
func writeArchgate(dir string, rules []check) {
	adrs := filepath.Join(dir, ".archgate", "adrs")
	must(os.MkdirAll(adrs, 0o755))
	must(os.WriteFile(filepath.Join(dir, ".archgate", "rules.d.ts"), ruleTypes, 0o644))
	adr := []string{"---", "id: ARCH-001", "title: Shared checks", "domain: architecture", "rules: true", `files: ["**"]`, "---", "", "# Shared checks", ""}
	must(os.WriteFile(filepath.Join(adrs, "ARCH-001-shared-checks.md"), []byte(strings.Join(adr, "\n")), 0o644))
	ts := []string{"/// <reference path=\"../rules.d.ts\" />", "", "export default {", "  rules: {"}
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

// Draws one bar per tool and project, each labelled with its median time and peak memory.
func draw(out results) string {
	const width, barMax, rowHeight = 760, 420.0, 26
	longest := 0.0
	for _, r := range out.Rows {
		longest = max(longest, r.Time.Median)
	}
	colors := map[string]string{"decide": "#2f6fd6", "alint": "#d68a2f", "archgate": "#6b8e23"}
	lines := []string{}
	y := 40
	project := ""
	for _, r := range out.Rows {
		if r.Project != project {
			project = r.Project
			label := project + " (" + strconv.Itoa(r.Files) + " files)"
			if project == "startup" {
				label = "startup (an empty folder, one rule)"
			}
			lines = append(lines, fmt.Sprintf(`<text x="10" y="%d" font-family="sans-serif" font-size="14" font-weight="bold" fill="#888">%s</text>`, y+14, label))
			y += 24
		}
		w := r.Time.Median / longest * barMax
		lines = append(lines,
			fmt.Sprintf(`<text x="10" y="%d" font-family="sans-serif" font-size="13" fill="#888">%s</text>`, y+15, r.Tool),
			fmt.Sprintf(`<rect x="90" y="%d" width="%.1f" height="18" fill="%s"/>`, y+2, max(w, 1), colors[r.Tool]),
			fmt.Sprintf(`<text x="%.1f" y="%d" font-family="sans-serif" font-size="12" fill="#888">%.1f ms, %.1f MiB</text>`, 96+max(w, 1), y+15, r.Time.Median, r.Memory.Median))
		y += rowHeight
	}
	title := fmt.Sprintf("decide, alint and Archgate on the same %d checks: median of %d runs", out.Checks, out.Runs)
	head := []string{
		fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" role="img" aria-label="%s">`, width, y+10, title),
		fmt.Sprintf(`<text x="10" y="22" font-family="sans-serif" font-size="15" fill="#888">%s</text>`, title),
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
