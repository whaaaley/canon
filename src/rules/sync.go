package rules

import (
	"fmt"
	"maps"
	gopath "path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/whaaaley/canon/lib/prefilter"
)

type SyncPattern struct {
	Item   *prefilter.Regexp
	Within *prefilter.Regexp
}

type Sync struct {
	Path     string
	Source   SyncPattern
	Target   SyncPattern
	Relation Relation
}

func readSync(entries []map[string]any, report func(string)) []Sync {
	if entries != nil && len(entries) == 0 {
		report("sync must not be empty")
	}
	var comparisons []Sync
	for i, entry := range entries {
		prefix := fmt.Sprintf("sync %d: ", i+1)
		problem := func(message string) { report(prefix + message) }
		for _, key := range slices.Sorted(maps.Keys(entry)) {
			switch key {
			case "path", "source", "target", "relation", "source_within", "target_within":
			default:
				problem("unknown key " + key)
			}
		}
		p, _ := entry["path"].(string)
		if !filepath.IsLocal(p) || p == "." || gopath.Clean(p) != p || strings.ContainsAny(p, "*?{}\\\x00") {
			problem("path must be a literal project-relative path")
		}
		text, _ := entry["relation"].(string)
		relation := Relation(text)
		switch relation {
		case RelationEqual, RelationSubset:
		default:
			problem("relation must be equal or subset")
		}
		comparisons = append(comparisons, Sync{
			Path: p,
			Source: SyncPattern{
				Item:   readSyncPattern(entry, "source", false, problem),
				Within: readSyncPattern(entry, "source_within", true, problem),
			},
			Target: SyncPattern{
				Item:   readSyncPattern(entry, "target", false, problem),
				Within: readSyncPattern(entry, "target_within", true, problem),
			},
			Relation: relation,
		})
	}
	return comparisons
}

func readSyncPattern(entry map[string]any, field string, optional bool, report func(string)) *prefilter.Regexp {
	value, present := entry[field]
	if optional && !present {
		return nil
	}
	pattern, ok := value.(string)
	if !ok {
		report(field + " must be a string")
		return nil
	}
	compiled, err := prefilter.Compile("(?m)" + pattern)
	if err != nil {
		report(fmt.Sprintf("%s does not compile: %v", field, err))
		return nil
	}
	if compiled.NumSubexp() != 1 {
		report(field + " must have exactly one capture group")
		return nil
	}
	return compiled
}
