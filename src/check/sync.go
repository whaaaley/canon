package check

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/whaaaley/canon/lib/shown"
	"github.com/whaaaley/canon/src/rules"
)

const syncMatchLimit = 1024

type syncResult struct {
	values  map[string]struct{}
	problem string
}

type syncComparison struct {
	name      string
	source    string
	relation  rules.Relation
	available bool
	result    syncResult
	targets   []string
	results   []syncResult
}

type syncRead struct {
	pattern rules.SyncPattern
	side    syncSide
	result  *syncResult
}

func planSync(active []rules.Rule, governed [][]string, files []string, schedule func(string)) ([]*syncComparison, map[string][]syncRead) {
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
			_, available := slices.BinarySearch(files, sync.Path)
			comparison := &syncComparison{name: rule.Name, source: sync.Path, relation: sync.Relation, available: available}
			comparisons = append(comparisons, comparison)
			if !comparison.available {
				continue
			}
			if reads == nil {
				reads = map[string][]syncRead{}
			}
			add(sync.Path, syncRead{sync.Source, sideSource, &comparison.result})
			comparison.targets = governed[i]
			comparison.results = make([]syncResult, len(governed[i]))
			for j, p := range governed[i] {
				add(p, syncRead{sync.Target, sideTarget, &comparison.results[j]})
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

func syncProblems(comparisons []*syncComparison, unreadable func(string) bool) []string {
	var problems []string
	for _, comparison := range comparisons {
		prefix := comparison.name + ": "
		source := shown.Path(comparison.source)
		if !comparison.available {
			problems = append(problems, prefix+"source "+source+" is not a regular file in the checked tree")
			continue
		}
		if unreadable(comparison.source) {
			continue
		}
		if problem := syncReadProblem(comparison.source, comparison.result); problem != "" {
			problems = append(problems, prefix+problem)
			continue
		}
		for j, target := range comparison.targets {
			result := comparison.results[j]
			if unreadable(target) {
				continue
			}
			if problem := syncReadProblem(target, result); problem != "" {
				problems = append(problems, prefix+problem)
				continue
			}
			var differences []string
			if missing := syncDifference(comparison.result.values, result.values); missing != "" {
				differences = append(differences, "missing "+missing)
			}
			if comparison.relation == rules.RelationEqual {
				if extra := syncDifference(result.values, comparison.result.values); extra != "" {
					differences = append(differences, "extra "+extra)
				}
			}
			if len(differences) > 0 {
				problems = append(problems, prefix+shown.Path(target)+" differs from "+source+": "+strings.Join(differences, "; "))
			}
		}
	}
	return problems
}

func syncReadProblem(p string, result syncResult) string {
	if result.problem != "" {
		return shown.Path(p) + ": " + result.problem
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
		cut := min(len(value), previewBytes)
		for cut < len(value) && cut > 0 && !utf8.RuneStart(value[cut]) {
			cut--
		}
		quoted := strconv.Quote(value[:cut])
		if cut < len(value) {
			quoted += "..."
		}
		shown = append(shown, quoted)
	}
	if len(values) > previewItems {
		shown = append(shown, fmt.Sprintf("(%d more)", len(values)-previewItems))
	}
	return strings.Join(shown, ", ")
}
