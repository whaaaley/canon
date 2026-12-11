package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

type spread struct {
	Min    float64 `json:"min"`
	Median float64 `json:"median"`
	Max    float64 `json:"max"`
}

type row struct {
	Project string `json:"project"`
	Version string `json:"version"`
	Time    spread `json:"time"`
	Memory  spread `json:"memory"`
}

type results struct {
	Go       string `json:"go"`
	Platform string `json:"platform"`
	Arch     string `json:"arch"`
	Runs     int    `json:"runs"`
	Rows     []row  `json:"rows"`
}

const (
	labelWidth = 110
	barWidth   = 520
	valueWidth = 90
	barHeight  = 14
	barGap     = 4
	groupGap   = 16
	width      = labelWidth + barWidth + valueWidth
)

// Mid-tone colors that read on both GitHub's light and dark backgrounds.
var palette = map[string]string{"text": "#6e7781", "heading": "#8c959f", "before": "#8c959f", "after": "#2f81f7"}

// Reads lines of "<project> <version> <seconds> <MiB>" from scripts/bench and writes results.json and results.svg, os.Args[1] naming the runs per version and os.Args[2] the version compared against, drawn first.
func main() {
	runs, err := strconv.Atoi(os.Args[1])
	if err != nil {
		fail("chart: the first argument is the number of runs")
	}
	times := map[[2]string][]float64{}
	memories := map[[2]string][]float64{}
	var projects, versions []string
	lines := bufio.NewScanner(os.Stdin)
	for lines.Scan() {
		fields := strings.Fields(lines.Text())
		if len(fields) != 4 {
			fail("chart: each line is <project> <version> <seconds> <MiB>, not " + strconv.Quote(lines.Text()))
		}
		seconds, timeErr := strconv.ParseFloat(fields[2], 64)
		mib, memoryErr := strconv.ParseFloat(fields[3], 64)
		if timeErr != nil || memoryErr != nil {
			fail("chart: seconds and MiB are numbers in " + strconv.Quote(lines.Text()))
		}
		key := [2]string{fields[0], fields[1]}
		if !slices.Contains(projects, fields[0]) {
			projects = append(projects, fields[0])
		}
		if !slices.Contains(versions, fields[1]) {
			versions = append(versions, fields[1])
		}
		times[key] = append(times[key], seconds*1000)
		memories[key] = append(memories[key], mib)
	}
	if len(versions) != 2 || !slices.Contains(versions, os.Args[2]) {
		fail("chart: the input holds versions " + strings.Join(versions, ", ") + ", not " + os.Args[2] + " and one other")
	}
	if versions[0] != os.Args[2] {
		slices.Reverse(versions)
	}

	out := results{Go: runtime.Version(), Platform: runtime.GOOS, Arch: runtime.GOARCH, Runs: runs}
	for _, project := range projects {
		for _, version := range versions {
			key := [2]string{project, version}
			out.Rows = append(out.Rows, row{Project: project, Version: version, Time: spreadOf(times[key]), Memory: spreadOf(memories[key])})
		}
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		fail("chart: " + err.Error())
	}
	write("results.json", string(data)+"\n")
	write("results.svg", draw(out, projects, versions))
	fmt.Printf("wrote results.json and results.svg for %d projects\n", len(projects))
}

func spreadOf(values []float64) spread {
	sorted := slices.Sorted(slices.Values(values))
	return spread{Min: sorted[0], Median: sorted[len(sorted)/2], Max: sorted[len(sorted)-1]}
}

func draw(out results, projects, versions []string) string {
	classes := []string{"before", "after"}
	sections := []struct{ measure, heading string }{
		{"time", "Time per decision log, in ms (shorter is faster)"},
		{"memory", "Peak memory per decision log, in MiB (shorter is less)"},
	}
	var parts []string
	y := 0

	// The legend names each version's color once, above both sections.
	y += 40
	for index, version := range versions {
		x := index * 200
		parts = append(parts, fmt.Sprintf(`<rect x="%d" y="%d" width="12" height="12" rx="2" class="%s"/>`, x, y-11, classes[index]))
		parts = append(parts, fmt.Sprintf(`<text x="%d" y="%d" class="label">decide %s</text>`, x+18, y, version))
	}

	// Each project's two bars share one scale, set by the larger value, so their lengths compare directly.
	for _, section := range sections {
		y += 34
		parts = append(parts, fmt.Sprintf(`<text x="0" y="%d" class="heading">%s</text>`, y, section.heading))
		y += 12
		for _, project := range projects {
			values := make([]float64, len(versions))
			for index, version := range versions {
				values[index] = medianOf(out, project, version, section.measure)
			}
			largest := slices.Max(values)
			groupHeight := len(versions)*barHeight + barGap
			parts = append(parts, fmt.Sprintf(`<text x="0" y="%d" class="label">%s</text>`, y+groupHeight/2+4, project))
			for index, value := range values {
				length := max(2, value/largest*barWidth)
				top := y + index*(barHeight+barGap)
				parts = append(parts, fmt.Sprintf(`<rect x="%d" y="%d" width="%.1f" height="%d" rx="3" class="%s"/>`, labelWidth, top, length, barHeight, classes[index]))
				parts = append(parts, fmt.Sprintf(`<text x="%d" y="%d" text-anchor="end" class="value">%s</text>`, width, top+barHeight-3, format(section.measure, value)))
			}
			y += groupHeight + groupGap
		}
	}

	title := "decide " + versions[1] + " compared with decide " + versions[0]
	subtitle := fmt.Sprintf("Median of %d runs, %s on %s %s", out.Runs, out.Go, out.Platform, out.Arch)
	style := strings.Join([]string{
		fmt.Sprintf(".label, .value, .title, .heading { font: 13px ui-sans-serif, system-ui, sans-serif; fill: %s }", palette["text"]),
		".title { font-size: 14px; font-weight: 600 }",
		".value { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12px }",
		fmt.Sprintf(".heading { font-weight: 600; fill: %s }", palette["heading"]),
		fmt.Sprintf(".before { fill: %s; fill-opacity: 0.6 }", palette["before"]),
		fmt.Sprintf(".after { fill: %s }", palette["after"]),
	}, " ")
	lines := []string{
		// Only a viewBox, with no fixed width or height, so the chart scales to fill the page it sits on.
		fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" role="img" aria-label="%s. %s">`, width, y, title, subtitle),
		"<style>" + style + "</style>",
		fmt.Sprintf(`<text x="0" y="16" class="title">%s</text>`, title),
		fmt.Sprintf(`<text x="%d" y="16" text-anchor="end" class="label">%s</text>`, width, subtitle),
	}
	lines = append(lines, parts...)
	lines = append(lines, "</svg>", "")
	return strings.Join(lines, "\n")
}

func medianOf(out results, project, version, measure string) float64 {
	for _, r := range out.Rows {
		if r.Project == project && r.Version == version {
			if measure == "time" {
				return r.Time.Median
			}
			return r.Memory.Median
		}
	}
	fail("chart: no " + version + " row for " + project)
	return 0
}

// Every value keeps one decimal, so the right-aligned monospaced column lines up on the decimal point.
func format(measure string, value float64) string {
	if measure == "time" {
		return fmt.Sprintf("%.1f ms", value)
	}
	return fmt.Sprintf("%.1f MiB", value)
}

func write(name, text string) {
	if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
		fail("chart: " + err.Error())
	}
}

func fail(message string) {
	fmt.Fprintln(os.Stderr, message)
	os.Exit(2)
}
