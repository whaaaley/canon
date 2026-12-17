package check

import (
	"fmt"
	"maps"
	gopath "path"
	"slices"

	"github.com/whaaaley/canon/src/engine"
	"github.com/whaaaley/canon/src/engine/path"
	"github.com/whaaaley/canon/src/engine/text"
	"github.com/whaaaley/canon/src/engine/value"
	"github.com/whaaaley/canon/src/rules"
)

// Run consumes each read buffer before calling read again, so read can reuse its storage.
func Run(file rules.File, paths []string, read func(string) ([]byte, error)) ([]string, []string) {
	var problems []string
	engineKeys := file.Keys
	tree := buildTree(paths)
	governedText := make([][]string, len(file.Rules))
	governedValue := make([][]string, len(file.Rules))
	var pathProblems []string

	for i, r := range file.Rules {
		name := r.Name
		entries := tree.entries(r.Kind)
		positive, negative, _ := path.Split(r.Paths)
		exemptStale := r.Forbidden || len(r.Absent) > 0
		var hit []bool
		unhit := 0
		if !exemptStale {
			hit = make([]bool, len(positive))
			unhit = len(positive)
		}
		for _, p := range entries {
			var captures map[string]string
			matched := false
			// The first matching pattern binds the captures, and the rest are tried only to mark them hit for the stale check.
			for j, tmpl := range positive {
				if matched && unhit == 0 {
					break
				}
				if matched && hit[j] {
					continue
				}
				c, ok := tmpl.Match(p)
				if !ok {
					continue
				}
				if !matched {
					captures, matched = c, true
				}
				if unhit > 0 && !hit[j] {
					hit[j] = true
					unhit--
				}
			}
			if !matched || path.AnyMatches(negative, p) || !tree.gatePasses(r, captures) {
				continue
			}
			if r.Forbidden {
				pathProblems = append(pathProblems, fmt.Sprintf("%s: %s is forbidden", name, engine.ShownPath(p)))
			}
			pathProblems = append(pathProblems, checkTargets(name, p, captures, r.Exists, true, tree)...)
			pathProblems = append(pathProblems, checkTargets(name, p, captures, r.Absent, false, tree)...)
			if tree.files[p] && r.Kind != path.KindDir {
				governedText[i] = append(governedText[i], p)
				governedValue[i] = append(governedValue[i], p)
			} else if r.Kind == path.KindDir {
				governedValue[i] = append(governedValue[i], p)
			}
		}
		if !exemptStale {
			for j, tmpl := range positive {
				if !hit[j] {
					noun := "file"
					if r.Kind == path.KindDir {
						noun = "folder"
					}
					problems = append(problems, name+": "+tmpl.Source+" matches no "+noun)
				}
			}
		}
		if len(r.Sync) > 0 {
			problems = append(problems, syncStale(name, positive, negative, tree.fileAll, hit)...)
		}
		problems = append(problems, ruleProblems(r, engineKeys)...)
	}

	compiled := make([][]*text.Claim, len(file.Rules))
	engineRules := make([]engine.Rule, len(file.Rules))
	for i, r := range file.Rules {
		name := r.Name
		for _, c := range r.Claims {
			claim, err := text.Compile(c.Op, c.Value)
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %s %q does not compile: %v", name, c.Op, c.Value, err))
				continue
			}
			compiled[i] = append(compiled[i], claim)
		}
		vals := r.Values
		governed := governedValue[i]
		if len(compiled[i]) > 0 && len(vals) == 0 {
			governed = governedText[i]
		}
		engineRules[i] = engine.Rule{
			Name:      name,
			Paths:     r.Paths,
			Kind:      r.Kind,
			Gated:     len(r.If) > 0 || len(r.Unless) > 0,
			Forbidden: r.Forbidden,
			Exists:    r.Exists,
			Absent:    r.Absent,
			Claims:    compiled[i],
			Values:    vals,
			Governed:  governed,
		}
	}

	conflicts, warnings := engine.Clashes(engineRules, engineKeys, tree.all)
	problems = append(problems, conflicts...)
	problems = append(problems, engine.TreeValueClashes(engineRules, engineKeys, tree.all)...)
	problems = append(problems, pathProblems...)
	problems = append(problems, fileProblems(file.Rules, compiled, governedText, tree.files, read)...)
	return problems, warnings
}

type fileTree struct {
	files   map[string]bool
	dirs    map[string]bool
	all     []string
	fileAll []string
	dirAll  []string
}

func buildTree(paths []string) fileTree {
	t := fileTree{
		files: map[string]bool{},
		dirs:  map[string]bool{},
	}
	for _, p := range paths {
		t.files[p] = true
		for d := gopath.Dir(p); d != "." && d != "/"; d = gopath.Dir(d) {
			t.dirs[d] = true
		}
	}
	t.fileAll = slices.Sorted(maps.Keys(t.files))
	t.dirAll = slices.Sorted(maps.Keys(t.dirs))
	t.all = slices.Concat(t.fileAll, t.dirAll)
	slices.Sort(t.all)
	t.all = slices.Compact(t.all)
	return t
}

func checkTargets(name, p string, captures map[string]string, targets []string, wantExists bool, tree fileTree) []string {
	var problems []string
	for _, target := range targets {
		resolved, err := path.Expand(target, captures)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		if tree.exists(resolved) != wantExists {
			suffix := ""
			if !wantExists {
				suffix = " absent"
			}
			problems = append(problems, fmt.Sprintf("%s: %s needs %s%s", name, engine.ShownPath(p), engine.ShownPath(resolved), suffix))
		}
	}
	return problems
}

func (t fileTree) entries(kind path.Kind) []string {
	switch kind {
	case path.KindFile:
		return t.fileAll
	case path.KindDir:
		return t.dirAll
	case path.KindAny:
		return t.all
	}
	return t.all
}

func (t fileTree) exists(p string) bool {
	return t.files[p] || t.dirs[p]
}

func (t fileTree) targetsMatch(targets []string, captures map[string]string, wantExists bool) bool {
	for _, target := range targets {
		resolved, err := path.Expand(target, captures)
		if err != nil || t.exists(resolved) != wantExists {
			return false
		}
	}
	return true
}

func (t fileTree) gatePasses(r rules.Rule, captures map[string]string) bool {
	return t.targetsMatch(r.If, captures, true) && t.targetsMatch(r.Unless, captures, false)
}

// Each file is read once for all its claims and comparisons, then its buffer can be reused.
func fileProblems(active []rules.Rule, compiled [][]*text.Claim, governed [][]string, files map[string]bool, read func(string) ([]byte, error)) []string {
	// Count each path's claims first, so every path's list is a window of one shared slice instead of a slice grown on its own.
	var order []string
	counts := map[string]int{}
	pairs := 0
	for i := range active {
		if len(compiled[i]) == 0 {
			continue
		}
		for _, p := range governed[i] {
			if _, known := counts[p]; !known {
				order = append(order, p)
			}
			counts[p] += len(compiled[i])
			pairs += len(compiled[i])
		}
	}
	shared := make([]*text.Claim, pairs)
	readers := make(map[string][]*text.Claim, len(order))
	offset := 0
	for _, p := range order {
		readers[p] = shared[offset : offset : offset+counts[p]]
		offset += counts[p]
	}
	for i := range active {
		for _, claim := range compiled[i] {
			for _, p := range governed[i] {
				readers[p] = append(readers[p], claim)
			}
		}
	}
	comparisons, syncReads := planSync(active, governed, files, func(p string) {
		if _, known := readers[p]; !known {
			order = append(order, p)
			readers[p] = nil
		}
	})
	held := map[result]bool{}
	failures := map[string]error{}
	scanFiles(order, readers, syncReads, read, held, failures)

	var problems []string
	reported := map[string]bool{}
	for i, r := range active {
		for _, claim := range compiled[i] {
			var holders []string
			for _, p := range governed[i] {
				if err, failed := failures[p]; failed {
					if !reported[p] {
						reported[p] = true
						problems = append(problems, fmt.Sprintf("%s: cannot read: %v", engine.ShownPath(p), err))
					}
					continue
				}
				if held[result{claim, p}] {
					holders = append(holders, p)
				}
			}
			gatedOff := (len(r.If) > 0 || len(r.Unless) > 0) && len(governed[i]) == 0
			if claim.Required() && len(holders) == 0 && !gatedOff {
				problems = append(problems, fmt.Sprintf("%s: %s %q is held by no governed file", r.Name, claim.Op, claim.Value))
			}
			if !claim.Required() && len(holders) > 0 {
				problems = append(problems, fmt.Sprintf("%s: %s %q is held by %s", r.Name, claim.Op, claim.Value, engine.ShownPaths(holders)))
			}
		}
	}
	return append(problems, syncProblems(comparisons, failures)...)
}

func ruleProblems(r rules.Rule, keys map[string]value.Key) []string {
	var problems []string
	name := r.Name
	for _, v := range r.Values {
		key, known := keys[v.Key]
		if !known {
			problems = append(problems, name+": rule key "+v.Key+" is not in keys")
			continue
		}
		for _, val := range value.Unlisted(v, key) {
			problems = append(problems, fmt.Sprintf("%s: rule %s value %#v is not in the key's values", name, v.Key, val))
		}
	}
	return problems
}
