package rules

import (
	"fmt"
	"maps"
	"slices"

	"github.com/whaaaley/canon/lib/prefilter"
	"github.com/whaaaley/canon/src/engine/path"
)

type Tree struct {
	Within *prefilter.Regexp
	Omit   []*path.Template
}

func readTree(value any, report func(string)) *Tree {
	entry, ok := value.(map[string]any)
	if !ok {
		report("tree must be a table")
		return nil
	}
	problem := func(message string) { report("tree: " + message) }
	for _, key := range slices.Sorted(maps.Keys(entry)) {
		if key != "within" && key != "omit" {
			problem("unknown key " + key)
		}
	}
	tree := &Tree{Within: readSyncPattern(entry, "within", false, problem)}
	omit, present := entry["omit"]
	if !present {
		return tree
	}
	patterns, ok := stringList(omit)
	if !ok {
		problem("omit must be an array of strings")
	}
	for _, pattern := range patterns {
		omitted, err := path.Parse(pattern)
		if err != nil {
			problem(fmt.Sprintf("omit: %v", err))
			continue
		}
		tree.Omit = append(tree.Omit, omitted)
	}
	return tree
}
