package check

import (
	"fmt"
	"maps"
	gopath "path"
	"regexp"
	"slices"

	"github.com/whaaaley/canon/lib/shown"
	"github.com/whaaaley/canon/src/engine"
	"github.com/whaaaley/canon/src/engine/code"
	"github.com/whaaaley/canon/src/engine/path"
	"github.com/whaaaley/canon/src/engine/text"
	"github.com/whaaaley/canon/src/engine/value"
	"github.com/whaaaley/canon/src/rules"
)

func Run(file rules.File, paths, links []string, hasFolder func(string) (bool, error), open func() (Reader, error)) ([]string, []string, error) {
	problems := patternProblems(file)
	tree := buildTree(paths)
	governed, governedText := make([][]string, len(file.Rules)), make([][]string, len(file.Rules))
	active := make([]bool, len(file.Rules))
	var pathProblems []string

	for i, r := range file.Rules {
		name := r.Name
		entries, governable := tree.entries(r.Kind), tree.fileAll
		if r.Kind == path.KindDir {
			governable = tree.dirAll
		}
		next := 0
		positive, negative := path.MustSplit(r.Paths)
		_, skips := path.MustSplit(r.Scope()[len(r.Paths):])
		skipped := make([]bool, len(skips))
		exemptStale := r.Forbidden || len(r.Absent) > 0 || r.Shared
		var hit []bool
		unhit := 0
		if !exemptStale {
			hit = make([]bool, len(positive))
			unhit = len(positive)
		}
		for _, p := range entries {
			governs := next < len(governable) && governable[next] == p
			if governs {
				next++
			}
			var captures map[string]string
			matched := false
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
					if path.AnyMatches(negative, p) {
						break
					}
					captures, matched = c, true
				}
				if unhit > 0 && !hit[j] {
					hit[j] = true
					unhit--
				}
			}
			if !matched || !tree.gatePasses(r, captures) {
				continue
			}
			left := false
			for j, skip := range skips {
				if skip.Matches(p) {
					skipped[j], left = true, true
				}
			}
			if left {
				continue
			}
			active[i] = true
			if r.Forbidden {
				pathProblems = append(pathProblems, fmt.Sprintf("%s: %s is forbidden", name, shown.Path(p)))
			}
			pathProblems = append(pathProblems, checkTargets(name, p, captures, r.Exists, true, tree)...)
			pathProblems = append(pathProblems, checkTargets(name, p, captures, r.Absent, false, tree)...)
			if governs {
				governed[i] = extend(governed[i], governable[:next])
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
		for j, skip := range skips {
			if !skipped[j] {
				problems = append(problems, name+": skip "+skip.Source+" matches no path the rule governs")
			}
		}
		if len(r.Sync) > 0 && !r.Shared {
			problems = append(problems, stalePatterns(name, positive, negative, tree.fileAll, hit)...)
		}
		problems = append(problems, ruleProblems(r, file.Keys)...)
	}

	compiled := make([][]*text.Claim, len(file.Rules))
	engineRules := make([]engine.Rule, len(file.Rules))
	for i, r := range file.Rules {
		name := r.Name
		for _, c := range r.Claims {
			claim, err := compileClaim(c)
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %s %q does not compile: %v", name, c.Op, c.Value, err))
				continue
			}
			claim.Each = c.Each
			claim.Pattern = c.Pattern
			claim.Hits = file.Patterns[c.Pattern].Hits
			compiled[i] = append(compiled[i], claim)
		}
		vals := r.Values
		if r.Kind != path.KindDir {
			governedText[i] = governed[i]
		}
		ruleGoverned := governed[i]
		if len(compiled[i]) > 0 && len(vals) == 0 {
			ruleGoverned = governedText[i]
		}
		if len(r.Skips) > 0 && !active[i] {
			continue
		}
		engineRules[i] = engine.Rule{
			Name:      name,
			Paths:     r.Scope(),
			Kind:      r.Kind,
			Gated:     len(r.If) > 0 || len(r.Unless) > 0,
			Optional:  r.Shared,
			Forbidden: r.Forbidden,
			Exists:    r.Exists,
			Absent:    r.Absent,
			Claims:    compiled[i],
			Values:    vals,
			Governed:  ruleGoverned,
		}
	}

	conflicts, warnings := engine.Clashes(engineRules, file.Keys, tree.all)
	problems = append(problems, conflicts...)
	problems = append(problems, engine.TreeValueClashes(engineRules, file.Keys, tree.all)...)
	problems = append(problems, pathProblems...)
	idle := func(i int) bool {
		r := file.Rules[i]
		return (r.Shared || len(r.Skips) > 0 || len(r.If) > 0 || len(r.Unless) > 0) && len(governed[i]) == 0
	}
	settings, err := settingProblems(file, idle, tree, open)
	if err != nil {
		return nil, nil, err
	}
	problems = append(problems, settings...)
	trees, err := treeProblems(file.Rules, governed, paths, links, hasFolder, open)
	if err != nil {
		return nil, nil, err
	}
	problems = append(problems, trees...)
	found, err := fileProblems(file.Rules, compiled, governedText, tree.fileAll, open)
	if err != nil {
		return nil, nil, err
	}
	return append(problems, found...), warnings, nil
}

type fileTree struct {
	dirs    map[string]bool
	all     []string
	fileAll []string
	dirAll  []string
}

func buildTree(paths []string) fileTree {
	t := fileTree{dirs: map[string]bool{}, fileAll: slices.Clone(paths)}
	slices.Sort(t.fileAll)
	t.fileAll = slices.Compact(t.fileAll)
	for _, p := range t.fileAll {
		for d := gopath.Dir(p); d != "." && d != "/"; d = gopath.Dir(d) {
			t.dirs[d] = true
		}
	}
	t.dirAll = slices.Sorted(maps.Keys(t.dirs))
	t.all = slices.Concat(t.fileAll, t.dirAll)
	slices.Sort(t.all)
	t.all = slices.Compact(t.all)
	return t
}

func (t fileTree) hasFile(p string) bool {
	_, found := slices.BinarySearch(t.fileAll, p)
	return found
}

func extend(run, entries []string) []string {
	start := len(entries) - 1 - len(run)
	if len(run) == 0 || start >= 0 && &run[0] == &entries[start] {
		return entries[start:len(entries):len(entries)]
	}
	return append(run, entries[len(entries)-1])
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
			problems = append(problems, fmt.Sprintf("%s: %s needs %s%s", name, shown.Path(p), shown.Path(resolved), suffix))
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
	return t.dirs[p] || t.hasFile(p)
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

func fileProblems(active []rules.Rule, compiled [][]*text.Claim, governed [][]string, files []string, open func() (Reader, error)) ([]string, error) {
	reads := planReads(compiled, governed, files)
	comparisons, syncReads := planSync(active, governed, files, reads.schedule)
	held := map[result]bool{}
	failures := map[string]error{}
	unparsed := map[string]string{}
	binary := map[string]bool{}
	if err := scanFiles(reads, syncReads, open, held, failures, unparsed, binary); err != nil {
		return nil, err
	}

	var problems []string
	reported := map[string]bool{}
	for _, p := range slices.Sorted(maps.Keys(unparsed)) {
		problems = append(problems, fmt.Sprintf("%s: does not parse as %s", shown.Path(p), unparsed[p]))
	}
	unreadable := func(p string) bool {
		err, failed := failures[p]
		if failed && !reported[p] {
			reported[p] = true
			problems = append(problems, fmt.Sprintf("%s: cannot read: %v", shown.Path(p), err))
		}
		return failed
	}
	for i, r := range active {
		for _, claim := range compiled[i] {
			var holders, lacking, passed []string
			for _, p := range governed[i] {
				if !claim.Accepts(p) || unreadable(p) {
					continue
				}
				switch {
				case held[result{claim, p}]:
					holders = append(holders, p)
				case binary[p] && claim.TextOnly():
					passed = append(passed, p)
				case claim.Each:
					lacking = append(lacking, p)
				}
			}
			idle := (r.Shared || len(r.Skips) > 0 || len(r.If) > 0 || len(r.Unless) > 0) && len(governed[i]) == 0
			if claim.Each && len(lacking)+len(passed) > 0 {
				if len(lacking) > 0 {
					problems = append(problems, fmt.Sprintf("%s: each %s %s is not held by %s", r.Name, claim.Op, claim.ShownValue(), shown.Paths(lacking)))
				}
				if len(passed) > 0 {
					problems = append(problems, fmt.Sprintf("%s: each %s %s reads only text, and a file is binary: %s", r.Name, claim.Op, claim.ShownValue(), shown.Paths(passed)))
				}
				continue
			}
			if claim.Required() && len(holders) == 0 && !idle {
				problem := fmt.Sprintf("%s: %s %s is held by no governed file", r.Name, claim.Op, claim.ShownValue())
				if len(passed) > 0 {
					problem += ", and a file is binary: " + shown.Paths(passed)
				}
				problems = append(problems, problem)
			}
			if !claim.Required() && len(holders) > 0 {
				problems = append(problems, fmt.Sprintf("%s: %s %s is held by %s", r.Name, claim.Op, claim.ShownValue(), shown.Paths(holders)))
			}
		}
	}
	return append(problems, syncProblems(comparisons, unreadable)...), nil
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

func stalePatterns(name string, positive, negative []*path.Template, files []string, hit []bool) []string {
	var problems []string
	for i, pattern := range positive {
		if len(hit) > 0 && !hit[i] {
			continue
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

func patternProblems(file rules.File) []string {
	used := map[string]bool{}
	for _, r := range file.Rules {
		for _, c := range r.Claims {
			used[c.Pattern] = true
		}
	}
	var problems []string
	for _, name := range slices.Sorted(maps.Keys(file.Patterns)) {
		pattern := file.Patterns[name]
		prefix := "patterns." + name + ": "
		if !used[name] && !pattern.Shared {
			problems = append(problems, prefix+"no claim uses it")
		}
		problems = append(problems, sampleProblems(prefix, pattern)...)
	}
	return problems
}

func compileClaim(c rules.Claim) (*text.Claim, error) {
	if c.Language != "" {
		return text.CompileTree(c.Op, c.Language, c.Value)
	}
	return text.Compile(c.Op, c.Value)
}

func sampleProblems(prefix string, pattern rules.Pattern) []string {
	var problems []string
	if pattern.Language != "" {
		tree, err := code.Compile(pattern.Language, pattern.Code)
		if err != nil {
			return nil
		}
		test := func(sample string, want bool, list string) {
			hit, parsed := tree.MatchSnippet(sample)
			switch {
			case !parsed:
				problems = append(problems, fmt.Sprintf("%s%s sample %q does not parse as %s", prefix, list, sample, pattern.Language))
			case hit != want && want:
				problems = append(problems, fmt.Sprintf("%scode does not match its hits sample %q", prefix, sample))
			case hit != want:
				problems = append(problems, fmt.Sprintf("%scode matches its misses sample %q", prefix, sample))
			}
		}
		for _, sample := range pattern.Hits {
			test(sample, true, "hits")
		}
		for _, sample := range pattern.Misses {
			test(sample, false, "misses")
		}
		return problems
	}
	re, err := regexp.Compile("(?m)" + pattern.Regex)
	if err != nil {
		return nil
	}
	for _, sample := range pattern.Hits {
		if !re.MatchString(sample) {
			problems = append(problems, fmt.Sprintf("%sregex does not match its hits sample %q", prefix, sample))
		}
	}
	for _, sample := range pattern.Misses {
		if re.MatchString(sample) {
			problems = append(problems, fmt.Sprintf("%sregex matches its misses sample %q", prefix, sample))
		}
	}
	return problems
}
