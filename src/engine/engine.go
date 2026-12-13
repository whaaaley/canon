package engine

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/whaaaley/canon/src/engine/path"
	"github.com/whaaaley/canon/src/engine/text"
	"github.com/whaaaley/canon/src/engine/value"
)

type Rule struct {
	Name      string
	Paths     []string
	Kind      string
	Gated     bool
	Forbidden bool
	Exists    []string
	Absent    []string
	Claims    []*text.Claim
	Values    []value.Rule
	Governed  []string
}

func Clashes(rules []Rule, keys map[string]value.Key, paths []string) (problems, warnings []string) {
	problems = append(problems, emptyClaimProblems(rules)...)
	textProblems, textWarnings := textClashes(rules)
	problems = append(problems, textProblems...)
	warnings = append(warnings, textWarnings...)
	problems = append(problems, valueClashes(rules, keys, paths)...)
	pathProblems, pathWarnings := pathClashes(rules)
	problems = append(problems, pathProblems...)
	warnings = append(warnings, pathWarnings...)
	return problems, warnings
}

func pathClashes(rules []Rule) ([]string, []string) {
	var problems, warnings []string
	type forbiddenScope struct {
		rule  Rule
		lang  string
		neg   bool
		exact bool
	}
	var forbidden []forbiddenScope
	for _, b := range rules {
		if b.Gated || !b.Forbidden || b.Kind != "" {
			continue
		}
		forbLang, forbNeg, forbExact, err := path.ScopeLanguage(b.Paths)
		if err != nil {
			continue
		}
		forbidden = append(forbidden, forbiddenScope{rule: b, lang: forbLang, neg: forbNeg, exact: forbExact})
	}
	for _, a := range rules {
		if a.Gated || len(a.Exists) == 0 {
			continue
		}
		for _, f := range forbidden {
			b := f.rule
			forbLang, forbNeg, forbExact := f.lang, f.neg, f.exact
			if forbNeg {
				warnings = append(warnings, fmt.Sprintf("warning: %s and %s were not compared, since %s has ! patterns", a.Name, b.Name, b.Name))
				continue
			}
			if !forbExact || forbLang == "" {
				continue
			}
			for _, target := range a.Exists {
				reqLang, _, err := path.TargetLanguage(target)
				if err != nil {
					continue
				}
				verdict, witness := text.SubsetWitness(reqLang, forbLang)
				switch verdict {
				case text.Clashes:
					problems = append(problems, fmt.Sprintf("Conflict: %s: %s needs %s, which %s forbids", clashHead(a.Name, b.Name), a.Name, ShownPath(witness), b.Name))
				case text.Undecided:
					warnings = append(warnings, fmt.Sprintf("warning: %s and %s were not decided within the search limit", a.Name, b.Name))
				}
			}
		}
		if len(a.Absent) == 0 || a.Kind != "" {
			continue
		}
		if path.HasNegation(a.Paths) {
			warnings = append(warnings, fmt.Sprintf("warning: %s was not compared, since %s has ! patterns", a.Name, a.Name))
			continue
		}
		markers := captureMarkers(a)
		for _, target := range a.Exists {
			reqLang, _, err := path.TargetLanguageWith(target, markers)
			if err != nil {
				continue
			}
			for _, absent := range a.Absent {
				forbLang, exact, err := path.TargetLanguageWith(absent, markers)
				if err != nil || !exact {
					continue
				}
				verdict, witness := text.SubsetWitness(reqLang, forbLang)
				switch verdict {
				case text.Clashes:
					problems = append(problems, fmt.Sprintf("Conflict: %s cannot hold: %s needs %s, which %s forbids", a.Name, a.Name, ShownPath(readableWitness(witness)), a.Name))
				case text.Undecided:
					warnings = append(warnings, fmt.Sprintf("warning: %s was not decided within the search limit", a.Name))
				}
			}
		}
	}
	return problems, warnings
}

func captureMarkers(r Rule) map[string]string {
	markers := map[string]string{}
	idx := 0
	for _, p := range r.Paths {
		raw := strings.TrimPrefix(p, "!")
		tmpl, err := path.Parse(raw)
		if err != nil {
			continue
		}
		for _, name := range tmpl.Captures() {
			if _, ok := markers[name]; !ok {
				markers[name] = string(rune(0xE000+idx)) + "+"
				idx++
			}
		}
	}
	return markers
}

func readableWitness(w string) string {
	var out strings.Builder
	for _, r := range w {
		if r >= 0xE000 && r <= 0xF8FF {
			out.WriteByte('a')
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

func emptyClaimProblems(rules []Rule) []string {
	var problems []string
	for _, r := range rules {
		for _, c := range r.Claims {
			if c.Required() && c.Empty() {
				problems = append(problems, fmt.Sprintf("%s: %s %q can hold on no file", r.Name, c.Op, c.Value))
			}
		}
	}
	return problems
}

func textClashes(rules []Rule) ([]string, []string) {
	var problems, warnings []string
	type scoped struct {
		rule   Rule
		scope  *path.Scope
		claims []*text.Claim
	}
	var reqRules, forbRules []scoped
	for _, r := range rules {
		if r.Gated || r.Kind == "dir" || path.HasNegation(r.Paths) {
			continue
		}
		var req, forb []*text.Claim
		for _, c := range r.Claims {
			if c.Required() {
				if !c.Empty() {
					req = append(req, c)
				}
				continue
			}
			forb = append(forb, c)
		}
		if len(req) == 0 && len(forb) == 0 {
			continue
		}
		scope, err := path.ParseScope(r.Paths)
		if err != nil {
			continue
		}
		if len(req) > 0 {
			reqRules = append(reqRules, scoped{rule: r, scope: scope, claims: req})
		}
		if len(forb) > 0 {
			forbRules = append(forbRules, scoped{rule: r, scope: scope, claims: forb})
		}
	}
	for _, a := range reqRules {
		target := a.rule.Governed
		if len(target) == 0 {
			target = a.rule.Paths
		}
		for _, b := range forbRules {
			if !a.scope.Contains(b.scope) {
				continue
			}
			for _, required := range a.claims {
				for _, forbidden := range b.claims {
					verdict, witness := text.Clash(required, forbidden)
					switch verdict {
					case text.Clashes:
						problems = append(problems, fmt.Sprintf("Conflict: %s on %s: %s %s %q requires %q, which %s %s %q forbids", clashHead(a.rule.Name, b.rule.Name), ShownPaths(target), a.rule.Name, required.Op, required.Value, witness, b.rule.Name, forbidden.Op, forbidden.Value))
					case text.Undecided:
						warnings = append(warnings, fmt.Sprintf("warning: %s and %s were not decided within the search limit", a.rule.Name, b.rule.Name))
					}
				}
			}
		}
	}
	return problems, warnings
}

func clashHead(a, b string) string {
	if a == b {
		return a + " cannot hold"
	}
	return fmt.Sprintf("%s and %s cannot both hold", a, b)
}

func keyParticipants(rules []Rule, name string, key value.Key, includeGated bool) ([]Rule, []value.Entry, bool) {
	var participants []Rule
	var entries []value.Entry
	hasActiveGated := false
	for _, r := range rules {
		if r.Gated && (!includeGated || len(r.Governed) == 0) {
			continue
		}
		var own []value.Rule
		for _, v := range r.Values {
			if v.Key == name && len(value.Unlisted(v, key)) == 0 {
				own = append(own, v)
			}
		}
		if len(own) > 0 {
			hasActiveGated = hasActiveGated || r.Gated
			participants = append(participants, r)
			entries = append(entries, value.Entry{Name: r.Name, Values: own})
		}
	}
	return participants, entries, hasActiveGated
}

func valueClashes(rules []Rule, keys map[string]value.Key, paths []string) []string {
	var problems []string
	for _, name := range slices.Sorted(maps.Keys(keys)) {
		key := keys[name]
		participants, entries, _ := keyParticipants(rules, name, key, false)
		if len(entries) == 0 {
			continue
		}
		if msg := value.MixedType(name, entries); msg != "" {
			problems = append(problems, msg)
			continue
		}
		if key.Scope == "project" {
			if ids := value.Conflicting(entries, key.Values); ids != nil {
				problems = append(problems, fmt.Sprintf("Conflict: %s for %s across the project: %s", value.CannotHold(ids), name, value.Allows(entries, ids)))
			}
			continue
		}
		if staticRule, ok := innermostRule(participants); ok {
			if names := value.Conflicting(entries, key.Values); names != nil {
				targetRule := staticRule
				if subset := rulesByName(participants, names); len(subset) > 0 {
					if inner, ok := innermostRule(subset); ok {
						targetRule = inner
					}
				}
				target := targetRule.Governed
				if len(target) == 0 {
					target = targetRule.Paths
				}
				problems = append(problems, fmt.Sprintf("Conflict: %s for %s on %s: %s", value.CannotHold(names), name, ShownPaths(target), value.Allows(entries, names)))
			}
			continue
		}
		problems = append(problems, fileTreeClashes(name, key, participants, entries, paths, false)...)
	}
	return problems
}

func fileTreeClashes(name string, key value.Key, participants []Rule, entries []value.Entry, paths []string, requireGated bool) []string {
	var problems []string
	var order []string
	filesOf := map[string][]string{}
	cannotOf := map[string]string{}
	allowsOf := map[string]string{}
	for _, p := range paths {
		var here []value.Entry
		for i, entry := range entries {
			if slices.Contains(participants[i].Governed, p) {
				here = append(here, entry)
			}
		}
		ids := value.Conflicting(here, key.Values)
		if ids == nil {
			continue
		}
		if requireGated && !anyGated(participants, ids) {
			continue
		}
		cannot := value.CannotHold(ids)
		allows := value.Allows(here, ids)
		lineKey := cannot + "\x00" + allows
		if _, seen := filesOf[lineKey]; !seen {
			order = append(order, lineKey)
			cannotOf[lineKey] = cannot
			allowsOf[lineKey] = allows
		}
		filesOf[lineKey] = append(filesOf[lineKey], p)
	}
	for _, lineKey := range order {
		problems = append(problems, fmt.Sprintf("Conflict: %s for %s on %s: %s", cannotOf[lineKey], name, ShownPaths(filesOf[lineKey]), allowsOf[lineKey]))
	}
	return problems
}

func TreeValueClashes(rules []Rule, keys map[string]value.Key, paths []string) []string {
	var problems []string
	for _, name := range slices.Sorted(maps.Keys(keys)) {
		key := keys[name]
		participants, entries, hasActiveGated := keyParticipants(rules, name, key, true)
		if !hasActiveGated {
			continue
		}
		if msg := value.MixedType(name, entries); msg != "" {
			problems = append(problems, msg)
			continue
		}
		if key.Scope == "project" {
			if ids := value.Conflicting(entries, key.Values); ids != nil && anyGated(participants, ids) {
				problems = append(problems, fmt.Sprintf("Conflict: %s for %s across the project: %s", value.CannotHold(ids), name, value.Allows(entries, ids)))
			}
			continue
		}
		problems = append(problems, fileTreeClashes(name, key, participants, entries, paths, true)...)
	}
	return problems
}

func anyGated(participants []Rule, ids []string) bool {
	return slices.ContainsFunc(participants, func(r Rule) bool { return r.Gated && slices.Contains(ids, r.Name) })
}

func innermostRule(rules []Rule) (Rule, bool) {
	if len(rules) == 0 {
		return Rule{}, false
	}
	kind := rules[0].Kind
	for _, r := range rules {
		if r.Kind != kind || path.HasNegation(r.Paths) {
			return Rule{}, false
		}
	}
	for _, candidate := range rules {
		coversAll := true
		for _, other := range rules {
			if !path.Contains(candidate.Paths, other.Paths) {
				coversAll = false
				break
			}
		}
		if coversAll {
			return candidate, true
		}
	}
	return Rule{}, false
}

func rulesByName(rules []Rule, names []string) []Rule {
	var out []Rule
	for _, r := range rules {
		if slices.Contains(names, r.Name) {
			out = append(out, r)
		}
	}
	return out
}

// ShownPath writes a path holding invalid UTF-8 or any non-printable rune in Go's quoted form, so a file name cannot break a problem onto a second line.
func ShownPath(p string) string {
	if !utf8.ValidString(p) || strings.IndexFunc(p, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return strconv.Quote(p)
	}
	return p
}

func ShownPaths(paths []string) string {
	shown := make([]string, len(paths))
	for i, p := range paths {
		shown[i] = ShownPath(p)
	}
	return strings.Join(shown, ", ")
}
