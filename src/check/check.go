package check

import (
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/whaaaley/decide/src/claims"
	"github.com/whaaaley/decide/src/decisions"
	"github.com/whaaaley/decide/src/files"
)

var idPattern = regexp.MustCompile(`^D-\d{4}$`)

// Lists every consistency problem in the log over the given project files, read through read, any pair of claims left undecided, and the active decisions with no claim.
func Run(log decisions.Log, paths []string, read func(string) (string, error)) ([]string, []string, []string) {
	var problems []string
	byID := map[string][]decisions.Decision{}
	for _, d := range log.Decisions {
		byID[d.ID] = append(byID[d.ID], d)
	}
	unclaimed := set(log.Unclaimed)
	governed := map[string][]string{}

	reported := map[string]bool{}
	for _, d := range log.Decisions {
		if count := len(byID[d.ID]); count > 1 && !reported[d.ID] {
			reported[d.ID] = true
			problems = append(problems, fmt.Sprintf("%s: used by %d decisions", d.ID, count))
		}
		if !idPattern.MatchString(d.ID) {
			problems = append(problems, fmt.Sprintf("%q: id must be D- and four digits", d.ID))
		}
		for _, glob := range d.Files {
			matched := false
			pattern := files.Compile(glob)
			for _, path := range paths {
				if pattern.MatchString(path) {
					matched = true
					if !slices.Contains(governed[d.ID], path) {
						governed[d.ID] = append(governed[d.ID], path)
					}
				}
			}
			if !matched {
				problems = append(problems, d.ID+": "+glob+" matches no file")
			}
		}
		for _, glob := range d.Except {
			pattern := files.Compile(glob)
			for _, path := range paths {
				if pattern.MatchString(path) {
					governed[d.ID] = slices.DeleteFunc(governed[d.ID], func(p string) bool { return p == path })
				}
			}
		}
		problems = append(problems, ruleProblems(d, log.Keys)...)
		problems = append(problems, linkProblem(d, "supersedes", d.Supersedes, byID, func(o decisions.Decision) string { return o.SupersededBy })...)
		problems = append(problems, linkProblem(d, "superseded_by", d.SupersededBy, byID, func(o decisions.Decision) string { return o.Supersedes })...)
	}

	var active []decisions.Decision
	var noClaim []string
	for _, d := range log.Decisions {
		if !d.Active() {
			continue
		}
		active = append(active, d)
		if d.HasClaim() {
			continue
		}
		noClaim = append(noClaim, d.ID)
		if !unclaimed[d.ID] {
			problems = append(problems, d.ID+": an active decision needs a claim, or its id in unclaimed")
		}
	}

	compiled := map[string][]*claims.Claim{}
	for _, d := range active {
		for _, c := range d.Claims {
			claim, err := claims.Compile(c)
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %s %q does not compile: %v", d.ID, c.Op, c.Value, err))
				continue
			}
			compiled[d.ID] = append(compiled[d.ID], claim)
		}
	}
	conflicts, warnings := claimConflicts(active, compiled, governed)
	problems = append(problems, conflicts...)
	problems = append(problems, fileProblems(active, compiled, governed, read)...)
	problems = append(problems, ruleConflicts(log.Keys, active, governed, paths)...)
	return problems, warnings, noClaim
}

// Lists each required and forbidden claim pair of two active decisions that no text can satisfy together, compared only where every file the required claim governs is governed by the forbidden one, and warns of each pair the search leaves undecided.
func claimConflicts(active []decisions.Decision, compiled map[string][]*claims.Claim, governed map[string][]string) ([]string, []string) {
	var problems, warnings []string
	sets := make(map[string]map[string]bool, len(active))
	for _, d := range active {
		sets[d.ID] = set(governed[d.ID])
	}
	for _, a := range active {
		for _, b := range active {
			if a.ID == b.ID || len(governed[a.ID]) == 0 || !covers(sets[b.ID], governed[a.ID]) {
				continue
			}
			for _, required := range compiled[a.ID] {
				if !required.Required() || required.Empty() {
					continue
				}
				for _, forbidden := range compiled[b.ID] {
					if forbidden.Required() {
						continue
					}
					verdict, witness := claims.Contradiction(required, forbidden)
					switch verdict {
					case claims.Contradicts:
						problems = append(problems, fmt.Sprintf("Conflict: %s and %s cannot both hold on %s: %s %s %q requires %q, which %s %s %q forbids", a.ID, b.ID, shownPaths(governed[a.ID]), a.ID, required.Op, required.Value, witness, b.ID, forbidden.Op, forbidden.Value))
					case claims.Undecided:
						warnings = append(warnings, fmt.Sprintf("warning: %s and %s were not decided within the search limit", a.ID, b.ID))
					}
				}
			}
		}
	}
	return problems, warnings
}

// Tests each active decision's claims against the files it governs, reading each file once, and reports a required pattern no text can match.
func fileProblems(active []decisions.Decision, compiled map[string][]*claims.Claim, governed map[string][]string, read func(string) (string, error)) []string {
	// Each file is read once, in the order the claims first reach it, its text tested against every claim governing it and then dropped, so no run holds every file's text at once.
	var order []string
	readers := map[string][]*claims.Claim{}
	for _, d := range active {
		for _, claim := range compiled[d.ID] {
			for _, path := range governed[d.ID] {
				if _, known := readers[path]; !known {
					order = append(order, path)
				}
				readers[path] = append(readers[path], claim)
			}
		}
	}
	type result struct {
		claim *claims.Claim
		path  string
	}
	held := map[result]bool{}
	failures := map[string]error{}
	for _, path := range order {
		text, err := read(path)
		if err != nil {
			failures[path] = err
			continue
		}
		for _, claim := range readers[path] {
			if claim.Holds(text) {
				held[result{claim, path}] = true
			}
		}
	}

	var problems []string
	reported := map[string]bool{}
	for _, d := range active {
		for _, claim := range compiled[d.ID] {
			if claim.Required() && claim.Empty() {
				problems = append(problems, fmt.Sprintf("%s: %s %q can hold on no file", d.ID, claim.Op, claim.Value))
			}
			var holders []string
			for _, path := range governed[d.ID] {
				if err, failed := failures[path]; failed {
					if !reported[path] {
						reported[path] = true
						problems = append(problems, fmt.Sprintf("%s: cannot read: %v", shownPath(path), err))
					}
					continue
				}
				if held[result{claim, path}] {
					holders = append(holders, path)
				}
			}
			if claim.Required() && len(holders) == 0 {
				problems = append(problems, fmt.Sprintf("%s: %s %q is held by no governed file", d.ID, claim.Op, claim.Value))
			}
			if !claim.Required() && len(holders) > 0 {
				problems = append(problems, fmt.Sprintf("%s: %s %q is held by %s", d.ID, claim.Op, claim.Value, shownPaths(holders)))
			}
		}
	}
	return problems
}

// Reports a link naming no decision, or a decision that does not state the opposite link back.
func linkProblem(d decisions.Decision, field, target string, byID map[string][]decisions.Decision, back func(decisions.Decision) string) []string {
	if target == "" {
		return nil
	}
	if target == d.ID {
		return []string{fmt.Sprintf("%s: %s names the decision itself", d.ID, field)}
	}
	others := byID[target]
	if len(others) == 0 {
		return []string{fmt.Sprintf("%s: %s names %s, which is no decision", d.ID, field, target)}
	}
	if back(others[0]) != d.ID {
		return []string{fmt.Sprintf("%s: %s names %s, which does not name %s back", d.ID, field, target, d.ID)}
	}
	return nil
}

// Reports rules naming a key the log does not list, or a value outside the key's values.
func ruleProblems(d decisions.Decision, keys map[string]decisions.Key) []string {
	var problems []string
	for _, rule := range d.Rules {
		key, known := keys[rule.Key]
		if !known {
			problems = append(problems, d.ID+": rule key "+rule.Key+" is not in keys")
			continue
		}
		for _, value := range unlisted(rule, key) {
			problems = append(problems, fmt.Sprintf("%s: rule %s value %#v is not in the key's values", d.ID, rule.Key, value))
		}
	}
	return problems
}

// Lists the values a rule names that the key's values leave out, which check reports rather than compares.
func unlisted(rule decisions.Rule, key decisions.Key) []any {
	if len(key.Values) == 0 {
		return nil
	}
	var out []any
	for _, value := range listed(rule) {
		if !slices.ContainsFunc(key.Values, func(v any) bool { return equal(v, value) }) {
			out = append(out, value)
		}
	}
	return out
}

type ruled struct {
	id    string
	rules []decisions.Rule
}

// Lists every group of decisions whose rules on one key no single value satisfies, per file for a file key and once for a project key.
func ruleConflicts(keys map[string]decisions.Key, active []decisions.Decision, governed map[string][]string, paths []string) []string {
	var problems []string
	for _, name := range sortedNames(keys) {
		key := keys[name]
		var all []ruled
		kinds := map[string]bool{}
		for _, d := range active {
			var own []decisions.Rule
			for _, rule := range d.Rules {
				if rule.Key == name && len(unlisted(rule, key)) == 0 {
					own = append(own, rule)
					for _, value := range listed(rule) {
						kinds[decisions.KindOf(value)] = true
					}
				}
			}
			if len(own) > 0 {
				all = append(all, ruled{d.ID, own})
			}
		}
		if len(kinds) > 1 {
			var named []string
			for _, kind := range []string{"text", "number", "bool"} {
				if kinds[kind] {
					named = append(named, kind)
				}
			}
			problems = append(problems, name+": rules mix "+strings.Join(named, " and ")+" values")
			continue
		}
		if key.Scope == "project" {
			if group := conflicting(all, key.Values); group != nil {
				problems = append(problems, fmt.Sprintf("Conflict: %s for %s across the project", cannotHold(group), name))
			}
			continue
		}
		var order []string
		filesOf := map[string][]string{}
		for _, path := range paths {
			var here []ruled
			for _, entry := range all {
				if slices.Contains(governed[entry.id], path) {
					here = append(here, entry)
				}
			}
			group := conflicting(here, key.Values)
			if group == nil {
				continue
			}
			line := cannotHold(group)
			if _, seen := filesOf[line]; !seen {
				order = append(order, line)
			}
			filesOf[line] = append(filesOf[line], path)
		}
		for _, line := range order {
			problems = append(problems, fmt.Sprintf("Conflict: %s for %s on %s", line, name, shownPaths(filesOf[line])))
		}
	}
	return problems
}

// Returns a smallest set of the decisions whose rules together allow no value, or nil when some value satisfies all.
func conflicting(entries []ruled, values []any) []string {
	if satisfiable(entries, values) {
		return nil
	}
	kept := slices.Clone(entries)
	for i := 0; i < len(kept); {
		without := slices.Delete(slices.Clone(kept), i, i+1)
		if !satisfiable(without, values) {
			kept = without
			continue
		}
		i++
	}
	ids := make([]string, len(kept))
	for i, entry := range kept {
		ids[i] = entry.id
	}
	return ids
}

func cannotHold(ids []string) string {
	if len(ids) == 1 {
		return ids[0] + " cannot hold"
	}
	return strings.Join(ids[:len(ids)-1], ", ") + " and " + ids[len(ids)-1] + " cannot both hold"
}

// Reports whether one value satisfies every rule, drawn from the key's values when it lists any.
func satisfiable(entries []ruled, values []any) bool {
	var rules []decisions.Rule
	for _, entry := range entries {
		rules = append(rules, entry.rules...)
	}
	candidates, finite := values, len(values) > 0
	for _, rule := range rules {
		if rule.Op != "=" && rule.Op != "in" {
			continue
		}
		if !finite {
			candidates, finite = listed(rule), true
			continue
		}
		candidates = slices.DeleteFunc(slices.Clone(candidates), func(c any) bool {
			return !slices.ContainsFunc(listed(rule), func(v any) bool { return equal(c, v) })
		})
	}
	if !finite && len(rules) > 0 && decisions.KindOf(listed(rules[0])[0]) == "bool" {
		candidates, finite = []any{true, false}, true
	}
	if finite {
		return slices.ContainsFunc(candidates, func(c any) bool { return holdsAll(c, rules) })
	}
	return openRangeHolds(rules)
}

func holdsAll(value any, rules []decisions.Rule) bool {
	for _, rule := range rules {
		if !holds(value, rule) {
			return false
		}
	}
	return true
}

func holds(value any, rule decisions.Rule) bool {
	switch rule.Op {
	case "=":
		return equal(value, rule.Value)
	case "!=":
		return !equal(value, rule.Value)
	case "in":
		return slices.ContainsFunc(listed(rule), func(v any) bool { return equal(value, v) })
	case "not in":
		return !slices.ContainsFunc(listed(rule), func(v any) bool { return equal(value, v) })
	}
	order, ok := compare(value, rule.Value)
	if !ok {
		return false
	}
	switch rule.Op {
	case "<":
		return order < 0
	case "<=":
		return order <= 0
	case ">":
		return order > 0
	}
	return order >= 0
}

// Reports whether some value satisfies rules that fix no finite set: only exclusions and bounds over the reals.
func openRangeHolds(rules []decisions.Rule) bool {
	var low, high *big.Float
	lowOpen, highOpen := false, false
	for _, rule := range rules {
		bound, ok := exact(rule.Value)
		if !ok {
			continue
		}
		switch rule.Op {
		case ">", ">=":
			if order := bound.Cmp(orZero(low)); low == nil || order > 0 || (order == 0 && rule.Op == ">") {
				low, lowOpen = bound, rule.Op == ">"
			}
		case "<", "<=":
			if order := bound.Cmp(orZero(high)); high == nil || order < 0 || (order == 0 && rule.Op == "<") {
				high, highOpen = bound, rule.Op == "<"
			}
		}
	}
	if low == nil || high == nil {
		return true
	}
	order := low.Cmp(high)
	if order != 0 {
		return order < 0
	}
	if lowOpen || highOpen {
		return false
	}
	return holdsAll(low, rules)
}

func orZero(value *big.Float) *big.Float {
	if value == nil {
		return new(big.Float)
	}
	return value
}

// Lists the values a rule names: its list for in and not in, else its one value.
func listed(rule decisions.Rule) []any {
	if items, ok := rule.Value.([]any); ok {
		return items
	}
	return []any{rule.Value}
}

// Reports whether two values are the same, comparing numbers by value so 1 equals 1.0.
func equal(a, b any) bool {
	if order, ok := compare(a, b); ok {
		return order == 0
	}
	return decisions.KindOf(a) != "number" && a == b
}

func compare(a, b any) (int, bool) {
	x, xOK := exact(a)
	y, yOK := exact(b)
	if !xOK || !yOK {
		return 0, false
	}
	return x.Cmp(y), true
}

func sortedNames(keys map[string]decisions.Key) []string {
	names := make([]string, 0, len(keys))
	for name := range keys {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Holds an integer, a float, or a bound already exact, with no rounding.
func exact(value any) (*big.Float, bool) {
	switch number := value.(type) {
	case int64:
		return new(big.Float).SetInt64(number), true
	case float64:
		return new(big.Float).SetFloat64(number), true
	case *big.Float:
		return number, true
	}
	return nil, false
}

// Writes a path holding invalid UTF-8 or any rune that is not printable in Go's quoted form, so a file name cannot break a problem onto a second line.
func shownPath(path string) string {
	if !utf8.ValidString(path) || strings.IndexFunc(path, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return strconv.Quote(path)
	}
	return path
}

func shownPaths(paths []string) string {
	shown := make([]string, len(paths))
	for i, path := range paths {
		shown[i] = shownPath(path)
	}
	return strings.Join(shown, ", ")
}

func overlaps(a, b []string) bool {
	in := set(b)
	for _, item := range a {
		if in[item] {
			return true
		}
	}
	return false
}

// Reports whether every item is in the set.
func covers(in map[string]bool, items []string) bool {
	for _, item := range items {
		if !in[item] {
			return false
		}
	}
	return true
}

func set(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, item := range items {
		out[item] = true
	}
	return out
}
