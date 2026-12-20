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

func Run(file rules.File, paths []string, open func() (Reader, error)) ([]string, []string, error) {
	problems := patternProblems(file)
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
				pathProblems = append(pathProblems, fmt.Sprintf("%s: %s is forbidden", name, shown.Path(p)))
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

	conflicts, warnings := engine.Clashes(engineRules, file.Keys, tree.all)
	problems = append(problems, conflicts...)
	problems = append(problems, engine.TreeValueClashes(engineRules, file.Keys, tree.all)...)
	problems = append(problems, pathProblems...)
	found, err := fileProblems(file.Rules, compiled, governedText, tree.files, open)
	if err != nil {
		return nil, nil, err
	}
	return append(problems, found...), warnings, nil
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

func fileProblems(active []rules.Rule, compiled [][]*text.Claim, governed [][]string, files map[string]bool, open func() (Reader, error)) ([]string, error) {
	size := 0
	for i := range active {
		if len(compiled[i]) > 0 {
			size = max(size, len(governed[i]))
		}
	}
	order := make([]string, 0, size)
	counts := make(map[string]int, size)
	pairs := 0
	for i := range active {
		if len(compiled[i]) == 0 {
			continue
		}
		for _, p := range governed[i] {
			if _, known := counts[p]; !known {
				order = append(order, p)
			}
			for _, claim := range compiled[i] {
				if claim.Accepts(p) {
					counts[p]++
					pairs++
				}
			}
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
				if claim.Accepts(p) {
					readers[p] = append(readers[p], claim)
				}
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
	unparsed := map[string]string{}
	if err := scanFiles(order, readers, syncReads, open, held, failures, unparsed); err != nil {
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
			var holders, lacking []string
			for _, p := range governed[i] {
				if !claim.Accepts(p) || unreadable(p) {
					continue
				}
				switch {
				case held[result{claim, p}]:
					holders = append(holders, p)
				case claim.Each:
					lacking = append(lacking, p)
				}
			}
			gatedOff := (len(r.If) > 0 || len(r.Unless) > 0) && len(governed[i]) == 0
			if claim.Each && len(lacking) > 0 {
				problems = append(problems, fmt.Sprintf("%s: each %s %s is not held by %s", r.Name, claim.Op, claim.ShownValue(), shown.Paths(lacking)))
				continue
			}
			if claim.Required() && len(holders) == 0 && !gatedOff {
				problems = append(problems, fmt.Sprintf("%s: %s %s is held by no governed file", r.Name, claim.Op, claim.ShownValue()))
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
		if !used[name] {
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
