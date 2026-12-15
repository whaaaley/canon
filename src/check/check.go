package check

import (
	"fmt"
	"maps"
	gopath "path"
	"slices"
	"strconv"
	"strings"

	"github.com/whaaaley/canon/src/engine"
	"github.com/whaaaley/canon/src/engine/path"
	"github.com/whaaaley/canon/src/engine/text"
	"github.com/whaaaley/canon/src/engine/value"
	"github.com/whaaaley/canon/src/rules"
)

func Run(file rules.File, paths []string, read func(string) (string, error)) ([]string, []string) {
	return run(file, paths, read, (*text.Claim).Holds)
}

// RunBytes consumes each read buffer before calling read again, so read can reuse its storage.
func RunBytes(file rules.File, paths []string, read func(string) ([]byte, error)) ([]string, []string) {
	return run(file, paths, read, (*text.Claim).HoldsBytes)
}

func run[Content string | []byte](file rules.File, paths []string, read func(string) (Content, error), holds func(*text.Claim, Content) bool) ([]string, []string) {
	var problems []string
	count := map[string]int{}
	for _, r := range file.Rules {
		count[ruleName(r)]++
	}

	engineKeys := make(map[string]value.Key, len(file.Keys))
	for name, k := range file.Keys {
		engineKeys[name] = value.Key{Scope: k.Scope, Values: k.Values}
	}

	tree := buildTree(paths)
	governedText := make([][]string, len(file.Rules))
	governedValue := make([][]string, len(file.Rules))
	var pathProblems []string

	reported := map[string]bool{}
	for i, r := range file.Rules {
		name := ruleName(r)
		if count[name] > 1 && !reported[name] {
			reported[name] = true
			problems = append(problems, fmt.Sprintf("%s: used by %d rules", name, count[name]))
		}
		entries := tree.entries(r.Kind)
		positive, negative := compilePatterns(r.Paths)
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
			for j, tmpl := range positive {
				if !matched {
					if c, ok := tmpl.Match(p); ok {
						captures = c
						matched = true
						if unhit > 0 && !hit[j] {
							hit[j] = true
							unhit--
						}
						if unhit == 0 {
							break
						}
					}
					continue
				}
				if !hit[j] && tmpl.Matches(p) {
					hit[j] = true
					unhit--
					if unhit == 0 {
						break
					}
				}
			}
			if !matched || anyMatches(negative, p) || !tree.gatePasses(r, captures) {
				continue
			}
			if r.Forbidden {
				pathProblems = append(pathProblems, fmt.Sprintf("%s: %s is forbidden", name, engine.ShownPath(p)))
			}
			pathProblems = append(pathProblems, checkTargets(name, p, captures, r.Exists, true, tree)...)
			pathProblems = append(pathProblems, checkTargets(name, p, captures, r.Absent, false, tree)...)
			if tree.files[p] && r.Kind != "dir" {
				governedText[i] = append(governedText[i], p)
				governedValue[i] = append(governedValue[i], p)
			} else if r.Kind == "dir" {
				governedValue[i] = append(governedValue[i], p)
			}
		}
		if !exemptStale {
			for j, tmpl := range positive {
				if !hit[j] {
					noun := "file"
					if r.Kind == "dir" {
						noun = "folder"
					}
					problems = append(problems, name+": "+tmpl.Source+" matches no "+noun)
				}
			}
		}
		problems = append(problems, ruleProblems(r, engineKeys)...)
	}

	compiled := make([][]*text.Claim, len(file.Rules))
	engineRules := make([]engine.Rule, len(file.Rules))
	for i, r := range file.Rules {
		name := ruleName(r)
		for _, c := range r.Claims {
			claim, err := text.Compile(c.Op, c.Value)
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %s %q does not compile: %v", name, c.Op, c.Value, err))
				continue
			}
			compiled[i] = append(compiled[i], claim)
		}
		vals := make([]value.Rule, len(r.Values))
		for j, v := range r.Values {
			vals[j] = value.Rule{Key: v.Key, Op: v.Op, Value: v.Value}
		}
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
	problems = append(problems, fileProblems(file.Rules, compiled, governedText, read, holds)...)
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

func (t fileTree) entries(kind string) []string {
	switch kind {
	case "file":
		return t.fileAll
	case "dir":
		return t.dirAll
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

func compilePatterns(patterns []string) (positive, negative []*path.Template) {
	for _, p := range patterns {
		raw, negated := strings.CutPrefix(p, "!")
		tmpl, err := path.Parse(raw)
		if err != nil {
			continue
		}
		if negated {
			negative = append(negative, tmpl)
			continue
		}
		positive = append(positive, tmpl)
	}
	return positive, negative
}

func anyMatches(patterns []*path.Template, p string) bool {
	for _, tmpl := range patterns {
		if tmpl.Matches(p) {
			return true
		}
	}
	return false
}

// Each file is read once, in the order the claims first reach it, its text tested against every claim governing it and then dropped, so no run holds every file's text at once.
func fileProblems[Content string | []byte](active []rules.Rule, compiled [][]*text.Claim, governed [][]string, read func(string) (Content, error), holds func(*text.Claim, Content) bool) []string {
	var order []string
	readers := map[string][]*text.Claim{}
	for i := range active {
		for _, claim := range compiled[i] {
			for _, p := range governed[i] {
				if _, known := readers[p]; !known {
					order = append(order, p)
				}
				readers[p] = append(readers[p], claim)
			}
		}
	}
	type result struct {
		claim *text.Claim
		path  string
	}
	held := map[result]bool{}
	failures := map[string]error{}
	for _, p := range order {
		content, err := read(p)
		if err != nil {
			failures[p] = err
			continue
		}
		for _, claim := range readers[p] {
			if holds(claim, content) {
				held[result{claim, p}] = true
			}
		}
	}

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
				problems = append(problems, fmt.Sprintf("%s: %s %q is held by no governed file", ruleName(r), claim.Op, claim.Value))
			}
			if !claim.Required() && len(holders) > 0 {
				problems = append(problems, fmt.Sprintf("%s: %s %q is held by %s", ruleName(r), claim.Op, claim.Value, engine.ShownPaths(holders)))
			}
		}
	}
	return problems
}

func ruleName(r rules.Rule) string {
	if r.Name != "" {
		return r.Name
	}
	if r.Title != "" {
		return strconv.Quote(r.Title)
	}
	return ""
}

func ruleProblems(r rules.Rule, keys map[string]value.Key) []string {
	var problems []string
	name := ruleName(r)
	for _, v := range r.Values {
		key, known := keys[v.Key]
		if !known {
			problems = append(problems, name+": rule key "+v.Key+" is not in keys")
			continue
		}
		for _, val := range value.Unlisted(value.Rule{Key: v.Key, Op: v.Op, Value: v.Value}, key) {
			problems = append(problems, fmt.Sprintf("%s: rule %s value %#v is not in the key's values", name, v.Key, val))
		}
	}
	return problems
}
