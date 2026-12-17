package check

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/whaaaley/canon/src/engine"
	"github.com/whaaaley/canon/src/engine/path"
	"github.com/whaaaley/canon/src/rules"
)

const syncMatchLimit = 1024

type syncResult struct {
	values  map[string]struct{}
	problem string
}

type syncTarget struct {
	path   string
	result syncResult
}

type syncComparison struct {
	name      string
	source    string
	relation  string
	available bool
	result    syncResult
	targets   []syncTarget
}

type syncRead struct {
	pattern rules.SyncPattern
	side    syncSide
	result  *syncResult
}

func syncStale(name string, positive, negative []*path.Template, files []string, hit []bool) []string {
	var problems []string
	for i, pattern := range positive {
		if len(hit) > 0 && !hit[i] {
			continue // The ordinary stale check already reported this pattern.
		}
		if !slices.ContainsFunc(files, func(p string) bool {
			return pattern.Matches(p) && !path.AnyMatches(negative, p)
		}) {
			problem := name + ": " + pattern.Source + " matches no file"
			if !slices.Contains(problems, problem) {
				problems = append(problems, problem)
			}
		}
	}
	return problems
}

func planSync(active []rules.Rule, governed [][]string, files map[string]bool, schedule func(string)) ([]*syncComparison, map[string][]syncRead) {
	var comparisons []*syncComparison
	var reads map[string][]syncRead
	add := func(p string, input syncRead) {
		schedule(p)
		reads[p] = append(reads[p], input)
	}
	for i, rule := range active {
		if len(governed[i]) == 0 {
			continue
		}
		for _, sync := range rule.Sync {
			comparison := &syncComparison{name: rule.Name, source: sync.Path, relation: sync.Relation, available: files[sync.Path]}
			comparisons = append(comparisons, comparison)
			if !comparison.available {
				continue
			}
			if reads == nil {
				reads = map[string][]syncRead{}
			}
			add(sync.Path, syncRead{sync.Source, sideSource, &comparison.result})
			comparison.targets = make([]syncTarget, len(governed[i]))
			for j, p := range governed[i] {
				target := &comparison.targets[j]
				target.path = p
				add(p, syncRead{sync.Target, sideTarget, &target.result})
			}
		}
	}
	return comparisons, reads
}

func extractSync(content []byte, pattern rules.SyncPattern, side syncSide) syncResult {
	regions := [][]byte{content}
	if pattern.Within != nil {
		field := string(side) + "_within"
		matches := pattern.Within.FindAllSubmatchIndex(content, syncMatchLimit+1)
		if len(matches) == 0 {
			return syncResult{problem: field + " matched no region"}
		}
		if len(matches) > syncMatchLimit {
			return syncResult{problem: fmt.Sprintf("%s matched more than %d regions", field, syncMatchLimit)}
		}
		regions = make([][]byte, 0, len(matches))
		for _, match := range matches {
			if match[2] < 0 {
				return syncResult{problem: field + " capture did not participate"}
			}
			regions = append(regions, content[match[2]:match[3]])
		}
	}

	values := map[string]struct{}{}
	remaining := syncMatchLimit
	for _, region := range regions {
		matches := pattern.Item.FindAllSubmatchIndex(region, remaining+1)
		if len(matches) > remaining {
			return syncResult{problem: fmt.Sprintf("%s matched more than %d items", side, syncMatchLimit)}
		}
		remaining -= len(matches)
		for _, match := range matches {
			if match[2] < 0 {
				return syncResult{problem: string(side) + " capture did not participate"}
			}
			values[string(region[match[2]:match[3]])] = struct{}{}
		}
	}
	if side == sideSource && len(values) == 0 {
		return syncResult{problem: "source matched no item"}
	}
	return syncResult{values: values}
}

func syncProblems(comparisons []*syncComparison, failures map[string]error) []string {
	var problems []string
	for _, comparison := range comparisons {
		prefix := comparison.name + ": "
		source := engine.ShownPath(comparison.source)
		if !comparison.available {
			problems = append(problems, prefix+"source "+source+" is not a regular file in the checked tree")
			continue
		}
		if problem := syncReadProblem(comparison.source, comparison.result, failures); problem != "" {
			problems = append(problems, prefix+problem)
			continue
		}
		for _, target := range comparison.targets {
			if problem := syncReadProblem(target.path, target.result, failures); problem != "" {
				problems = append(problems, prefix+problem)
				continue
			}
			var differences []string
			if missing := syncDifference(comparison.result.values, target.result.values); missing != "" {
				differences = append(differences, "missing "+missing)
			}
			if comparison.relation == "equal" {
				if extra := syncDifference(target.result.values, comparison.result.values); extra != "" {
					differences = append(differences, "extra "+extra)
				}
			}
			if len(differences) > 0 {
				problems = append(problems, prefix+engine.ShownPath(target.path)+" differs from "+source+": "+strings.Join(differences, "; "))
			}
		}
	}
	return problems
}

func syncReadProblem(p string, result syncResult, failures map[string]error) string {
	if err := failures[p]; err != nil {
		return fmt.Sprintf("%s: cannot read: %v", engine.ShownPath(p), err)
	}
	if result.problem != "" {
		return engine.ShownPath(p) + ": " + result.problem
	}
	return ""
}

func syncDifference(a, b map[string]struct{}) string {
	var values []string
	for item := range a {
		if _, present := b[item]; !present {
			values = append(values, item)
		}
	}
	slices.Sort(values)
	const previewItems = 8
	const previewBytes = 80
	shown := make([]string, 0, min(len(values), previewItems))
	for _, value := range values[:min(len(values), previewItems)] {
		quoted := strconv.Quote(value[:min(len(value), previewBytes)])
		if len(value) > previewBytes {
			quoted += "..."
		}
		shown = append(shown, quoted)
	}
	if len(values) > previewItems {
		shown = append(shown, fmt.Sprintf("(%d more)", len(values)-previewItems))
	}
	return strings.Join(shown, ", ")
}
