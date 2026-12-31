package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

var chartFiles = []string{"assets/results-time.svg", "assets/results-memory.svg"}

func fill(text []byte, out results, date, computer string) ([]byte, error) {
	var file struct {
		Version int              `json:"version"`
		Charts  []map[string]any `json:"charts"`
	}
	if err := json.Unmarshal(text, &file); err != nil {
		return nil, err
	}
	found := 0
	for _, chart := range file.Charts {
		name, _ := chart["file"].(string)
		if !slices.Contains(chartFiles, name) {
			continue
		}
		found++
		chart["date"], chart["computer"] = date, computer
		groups, _ := chart["groups"].([]any)
		if len(groups) != len(out.Workloads) {
			return nil, fmt.Errorf("charts.json, %s: %d groups for %d workloads", name, len(groups), len(out.Workloads))
		}
		for i, w := range out.Workloads {
			if err := versions(groups[i], i, w.Rows); err != nil {
				return nil, fmt.Errorf("charts.json, %s: %w", name, err)
			}
		}
	}
	if found != len(chartFiles) {
		return nil, fmt.Errorf("charts.json has %d of the charts %s", found, strings.Join(chartFiles, ", "))
	}
	return json.Marshal(file)
}

func versions(group any, workload int, rows []row) error {
	fields, _ := group.(map[string]any)
	bars, _ := fields["rows"].([]any)
	for _, r := range rows {
		at := slices.IndexFunc(bars, func(bar any) bool {
			fields, _ := bar.(map[string]any)
			return fields["measured"] == measured(workload, r)
		})
		if at < 0 {
			return fmt.Errorf("no row has %q as measured", measured(workload, r))
		}
		bars[at].(map[string]any)["version"] = r.Version
	}
	return nil
}

func measured(workload int, r row) string {
	return fmt.Sprintf("%d %s", workload+1, r.Tool)
}

func timesOf(out results) ([]byte, error) {
	type timed struct {
		Command string  `json:"command"`
		Median  float64 `json:"median"`
		Min     float64 `json:"min"`
		Max     float64 `json:"max"`
	}
	var all []timed
	for i, w := range out.Workloads {
		for _, r := range w.Rows {
			all = append(all, timed{measured(i, r), r.Time.Median / 1000, r.Time.Min / 1000, r.Time.Max / 1000})
		}
	}
	return json.Marshal(map[string]any{"results": all})
}

func peaksOf(out results) string {
	var lines strings.Builder
	for i, w := range out.Workloads {
		for _, r := range w.Rows {
			for _, mib := range []float64{r.Memory.Min, r.Memory.Median, r.Memory.Max} {
				fmt.Fprintf(&lines, "Command being timed: %q\nMaximum resident set size (kbytes): %.0f\n", measured(i, r), mib*1024)
			}
		}
	}
	return lines.String()
}

func processor(cpuinfo string) string {
	for line := range strings.Lines(cpuinfo) {
		key, name, _ := strings.Cut(line, ":")
		if strings.TrimSpace(key) != "model name" {
			continue
		}
		name, _, _ = strings.Cut(strings.NewReplacer("Intel(R) ", "", "(R)", "", "(TM)", "").Replace(name), " CPU")
		return strings.TrimSpace(name)
	}
	return "unknown processor"
}
