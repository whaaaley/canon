package main

import (
	"fmt"
	"regexp"
	"strings"
)

type metric struct {
	heading string
	unit    string
	value   func(row) float64
}

type chartPart struct {
	file, title string
	metric
}

var chartParts = []chartPart{
	{"assets/results-time.svg", "Time: canon, alint and ast-grep", metric{"Time per check, in ms (shorter is faster)", "ms", func(r row) float64 { return r.Time.Median }}},
	{"assets/results-memory.svg", "Peak memory: canon, alint and ast-grep", metric{"Peak memory per check, in MiB (shorter is less)", "MiB", func(r row) float64 { return r.Memory.Median }}},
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
	y := 52
	for _, w := range out.Workloads {
		y += 26
		lines = append(lines, fmt.Sprintf(`<text x="0" y="%d" class="section">%s</text>`, y, grouped(fmt.Sprintf("%s, %d files", w.Name, w.Files))))
		y += 24
		lines = append(lines, fmt.Sprintf(`<text x="0" y="%d" class="heading">%s</text>`, y, part.heading))
		y += 8
		longest := 0.0
		for _, r := range w.Rows {
			longest = max(longest, part.value(r))
		}
		for _, r := range w.Rows {
			val := part.value(r)
			bar := max(val/longest*barMax, 2.0)
			cls := "theirs"
			if r.Tool == "canon" {
				cls = "ours"
			}
			lines = append(lines,
				fmt.Sprintf(`<text x="0" y="%d" class="label">%s</text>`, y+11, r.Tool),
				fmt.Sprintf(`<rect x="%d" y="%d" width="%.1f" height="%d" rx="3" class="%s"/>`, barX, y, bar, barH, cls),
				fmt.Sprintf(`<text x="%d" y="%d" text-anchor="end" class="value">%s</text>`, width, y+11, grouped(fmt.Sprintf("%.1f %s", val, part.unit))))
			y += rowStep
		}
	}
	head := []string{
		fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" role="img" aria-label="%s. %s">`, width, y+10, title, subtitle),
	}
	return strings.Join(append(append(head, lines...), "</svg>", ""), "\n")
}

var long = regexp.MustCompile(`\d{4,}`)

func grouped(text string) string {
	return long.ReplaceAllStringFunc(text, func(n string) string {
		for at := len(n) - 3; at > 0; at -= 3 {
			n = n[:at] + "," + n[at:]
		}
		return n
	})
}
