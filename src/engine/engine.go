package engine

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/whaaaley/canon/lib/shown"
	"github.com/whaaaley/canon/src/engine/path"
	"github.com/whaaaley/canon/src/engine/text"
	"github.com/whaaaley/canon/src/engine/value"
)

type Rule struct {
	Name      string
	Paths     []string
	Kind      path.Kind
	Gated     bool
	Optional  bool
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
	warnings = append(warnings, codePathWarnings(rules)...)
	problems = append(problems, pathProblems...)
	problems = append(problems, placeClashes(rules)...)
	warnings = append(warnings, pathWarnings...)
	return problems, warnings
}

func pathClashes(rules []Rule) ([]string, []string) {
	var problems, warnings []string
	type forbiddenScope struct {
		rule  Rule
		scope *path.Scope
	}
	var forbidden []forbiddenScope
	for _, b := range rules {
		if b.Gated || !b.Forbidden || b.Kind != path.KindAny {
			continue
		}
		if scope, err := path.ParseScope(b.Paths); err == nil {
			forbidden = append(forbidden, forbiddenScope{b, scope})
		}
	}
	for _, a := range rules {
		if a.Gated || len(a.Exists) == 0 {
			continue
		}
		if from, err := path.ParseScope(a.Paths); err != nil || !from.Inhabited() {
			continue
		}
		for _, f := range forbidden {
			b := f.rule
			forbLang, forbExact := f.scope.Language, f.scope.Exact
			if !forbExact || forbLang == "" {
				continue
			}
			for _, target := range a.Exists {
				reqLang, _, err := path.TargetLanguage(target, nil)
				if err != nil {
					continue
				}
				verdict, witness := text.SubsetWitness(reqLang, forbLang)
				switch verdict {
				case text.Escapes:
				case text.Clashes:
					if f.scope.Spares(reqLang) {
						warnings = append(warnings, fmt.Sprintf("warning: %s and %s were not compared, since %s has ! patterns", a.Name, b.Name, b.Name))
						continue
					}
					problems = append(problems, fmt.Sprintf("Conflict: %s: %s needs %s, which %s forbids", clashHead(a.Name, b.Name), a.Name, shown.Path(witness), b.Name))
				case text.Undecided, text.Uncompared:
					warnings = append(warnings, fmt.Sprintf("warning: %s and %s were not decided within the search limit", a.Name, b.Name))
				}
			}
		}
		if len(a.Absent) == 0 || a.Kind != path.KindAny {
			continue
		}
		if path.HasNegation(a.Paths) {
			warnings = append(warnings, fmt.Sprintf("warning: %s was not compared, since %s has ! patterns", a.Name, a.Name))
			continue
		}
		problems, warnings = absentClashes(a, a, problems, warnings)
	}
	p, w := crossAbsentClashes(rules)
	return append(problems, p...), append(warnings, w...)
}

func placeClashes(rules []Rule) []string {
	var problems []string
	bans := map[int]*path.Scope{}
	for i, b := range rules {
		if b.Forbidden && !b.Gated {
			bans[i], _ = path.ParseScope(b.Paths)
		}
	}
	if len(bans) == 0 {
		return nil
	}
	for _, a := range rules {
		if a.Gated || a.Optional || a.Forbidden || len(a.Absent) > 0 {
			continue
		}
		for _, i := range slices.Sorted(maps.Keys(bans)) {
			b := rules[i]
			if b.Kind != path.KindAny && b.Kind != a.Kind {
				continue
			}
			at := slices.IndexFunc(a.Paths, func(p string) bool {
				needed, err := path.ParseScope([]string{p})
				return err == nil && needed.Contains(bans[i])
			})
			if at >= 0 {
				problems = append(problems, fmt.Sprintf("Conflict: %s: %s needs a path matching %s, which %s forbids", clashHead(a.Name, b.Name), a.Name, a.Paths[at], b.Name))
			}
		}
	}
	return problems
}

func captureMarkers(r Rule) map[string]string {
	markers := map[string]string{}
	positive, negative, _ := path.Split(r.Paths)
	idx := 0
	for _, tmpl := range slices.Concat(positive, negative) {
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
				problems = append(problems, fmt.Sprintf("%s: %s %s can hold on no file", r.Name, c.Op, c.ShownValue()))
			}
		}
	}
	return problems
}

func textClashes(rules []Rule) ([]string, []string) {
	var problems, warnings []string
	var reqRules, forbRules []scoped
	for _, r := range rules {
		if r.Gated || r.Kind == path.KindDir {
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
		target := scopeOf(a.rule)
		each := slices.ContainsFunc(a.claims, func(c *text.Claim) bool { return c.Each })
		for _, b := range forbRules {
			inside := a.scope.Contains(b.scope)
			shared := ""
			if !inside {
				overlaps, decided := false, true
				if each {
					shared, overlaps, decided = a.scope.Decide(b.scope)
				}
				if !overlaps {
					if !decided && (codeIn(a.claims) || codeIn(b.claims)) {
						warnings = append(warnings, fmt.Sprintf("warning: %s and %s were not compared, since %s", a.rule.Name, b.rule.Name, overlapReason(codeIn(a.claims) && codeIn(b.claims))))
					}
					continue
				}
			}
			for _, required := range a.claims {
				if !inside && !required.Each {
					continue
				}
				for _, forbidden := range b.claims {
					verdict, witness := text.Clash(required, forbidden)
					switch verdict {
					case text.Escapes:
					case text.Clashes:
						problems = append(problems, fmt.Sprintf("Conflict: %s on %s: %s %s %s requires %q, which %s %s %s forbids", clashHead(a.rule.Name, b.rule.Name), clashPlace(inside, target, shared), a.rule.Name, claimOp(required), required.ShownValue(), witness, b.rule.Name, forbidden.Op, forbidden.ShownValue()))
					case text.Undecided:
						warnings = append(warnings, fmt.Sprintf("warning: %s and %s were not decided within the search limit", a.rule.Name, b.rule.Name))
					case text.Uncompared:
						warnings = append(warnings, fmt.Sprintf("warning: %s and %s were not compared, since %s", a.rule.Name, b.rule.Name, witness))
					}
				}
			}
		}
	}
	p, w := requiredPairs(reqRules)
	return append(problems, p...), append(warnings, w...)
}

type placed struct {
	rule   Rule
	scope  *path.Scope
	claim  *text.Claim
	single bool
}

type scoped struct {
	rule   Rule
	scope  *path.Scope
	claims []*text.Claim
}

func overlapReason(bothCode bool) string {
	if bothCode {
		return "canon could not tell whether their paths overlap"
	}
	return text.Mixed
}

func codeIn(claims []*text.Claim) bool {
	return slices.ContainsFunc(claims, (*text.Claim).Tree)
}

func requiredPairs(rules []scoped) ([]string, []string) {
	var all []placed
	for _, r := range rules {
		_, single := r.scope.Single()
		for _, c := range r.claims {
			all = append(all, placed{r.rule, r.scope, c, single})
		}
	}
	var problems, warnings []string
	for i, a := range all {
		for _, b := range all[i+1:] {
			if a.claim.Literal() && b.claim.Literal() || !a.claim.Each && !b.claim.Each && !a.single && !b.single {
				continue
			}
			where, shared := sharedFile(a, b)
			if !shared {
				if (a.claim.Tree() || b.claim.Tree()) && a.claim.Each && b.claim.Each {
					if _, _, decided := a.scope.Decide(b.scope); !decided {
						warnings = append(warnings, fmt.Sprintf("warning: %s and %s were not compared, since %s", a.rule.Name, b.rule.Name, overlapReason(a.claim.Tree() && b.claim.Tree())))
					}
				}
				continue
			}
			if slices.Equal(a.rule.Paths, b.rule.Paths) {
				where = shown.Paths(a.rule.Paths)
			} else {
				where = shown.Path(where)
			}
			switch text.Coexist(a.claim, b.claim) {
			case text.Clashes:
				problems = append(problems, fmt.Sprintf("Conflict: %s on %s: no file can hold both %s %s %s and %s %s %s", clashHead(a.rule.Name, b.rule.Name), where, a.rule.Name, claimOp(a.claim), a.claim.ShownValue(), b.rule.Name, claimOp(b.claim), b.claim.ShownValue()))
			case text.Undecided:
				warnings = append(warnings, fmt.Sprintf("warning: %s and %s were not decided within the search limit", a.rule.Name, b.rule.Name))
			case text.Uncompared:
				warnings = append(warnings, fmt.Sprintf("warning: %s and %s were not compared, since %s", a.rule.Name, b.rule.Name, text.Reason(a.claim, b.claim)))
			case text.Escapes:
			}
		}
	}
	return problems, warnings
}

func sharedFile(a, b placed) (string, bool) {
	switch {
	case a.claim.Each && b.claim.Each:
		return a.scope.Overlap(b.scope)
	case a.claim.Each && b.scope.Contains(a.scope):
		return b.scope.Overlap(a.scope)
	case b.claim.Each && a.scope.Contains(b.scope):
		return a.scope.Overlap(b.scope)
	case !a.claim.Each && !b.claim.Each:
		pa, oka := a.scope.Single()
		pb, okb := b.scope.Single()
		return pa, oka && okb && pa == pb
	}
	return "", false
}

func clashPlace(inside bool, target []string, shared string) string {
	if inside {
		return shown.Paths(target)
	}
	return shown.Path(shared)
}

func claimOp(c *text.Claim) string {
	if c.Each {
		return "each " + string(c.Op)
	}
	return string(c.Op)
}

func clashHead(a, b string) string {
	return value.CannotHold(slices.Compact([]string{a, b}))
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
	return keyClashes(rules, keys, paths, false)
}

func TreeValueClashes(rules []Rule, keys map[string]value.Key, paths []string) []string {
	return keyClashes(rules, keys, paths, true)
}

func keyClashes(rules []Rule, keys map[string]value.Key, paths []string, gated bool) []string {
	var problems []string
	for _, name := range slices.Sorted(maps.Keys(keys)) {
		key := keys[name]
		participants, entries, hasActiveGated := keyParticipants(rules, name, key, gated)
		noActiveGate := gated && !hasActiveGated
		if len(entries) == 0 || noActiveGate {
			continue
		}
		if msg := value.MixedType(name, entries); msg != "" {
			problems = append(problems, msg)
			continue
		}
		if key.Scope == value.ScopeProject {
			if ids := value.Conflicting(entries, key.Values); ids != nil && (!gated || anyGated(participants, ids)) {
				problems = append(problems, fmt.Sprintf("Conflict: %s for %s across the project: %s", value.CannotHold(ids), name, value.Allows(entries, ids)))
			}
			continue
		}
		if staticRule, ok := innermostRule(participants); !gated && ok {
			if names := value.Conflicting(entries, key.Values); names != nil {
				targetRule := staticRule
				if inner, ok := innermostRule(rulesByName(participants, names)); ok {
					targetRule = inner
				}
				problems = append(problems, fmt.Sprintf("Conflict: %s for %s on %s: %s", value.CannotHold(names), name, shown.Paths(scopeOf(targetRule)), value.Allows(entries, names)))
			}
			continue
		}
		problems = append(problems, fileTreeClashes(name, key, participants, entries, paths, gated)...)
	}
	return problems
}

func scopeOf(r Rule) []string {
	if len(r.Governed) == 0 {
		return r.Paths
	}
	return r.Governed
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
		problems = append(problems, fmt.Sprintf("Conflict: %s for %s on %s: %s", cannotOf[lineKey], name, shown.Paths(filesOf[lineKey]), allowsOf[lineKey]))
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

func codePathWarnings(rules []Rule) []string {
	var warnings []string
	for _, a := range rules {
		if a.Gated || !slices.ContainsFunc(a.Claims, func(c *text.Claim) bool { return c.Tree() && c.Required() }) {
			continue
		}
		required, err := path.ParseScope(a.Paths)
		if err != nil {
			continue
		}
		for _, b := range rules {
			if b.Gated || b.Name == a.Name {
				continue
			}
			for _, banned := range [][]string{forbiddenPaths(b), b.Absent} {
				scope, err := path.ParseScope(banned)
				if len(banned) == 0 || err != nil {
					continue
				}
				if _, overlaps, decided := required.Decide(scope); overlaps || !decided {
					warnings = append(warnings, fmt.Sprintf("warning: %s and %s were not compared, since one states code and the other bans paths", a.Name, b.Name))
					break
				}
			}
		}
	}
	return warnings
}

func forbiddenPaths(r Rule) []string {
	if r.Forbidden {
		return r.Paths
	}
	return nil
}

func absentClashes(a, b Rule, problems, warnings []string) ([]string, []string) {
	markers := captureMarkers(a)
	for _, target := range a.Exists {
		reqLang, _, err := path.TargetLanguage(target, markers)
		if err != nil {
			continue
		}
		for _, absent := range b.Absent {
			forbLang, exact, err := path.TargetLanguage(absent, markers)
			if err != nil || !exact {
				continue
			}
			verdict, witness := text.SubsetWitness(reqLang, forbLang)
			switch verdict {
			case text.Escapes:
			case text.Clashes:
				if needs := shown.Path(readableWitness(witness)); a.Name == b.Name {
					problems = append(problems, fmt.Sprintf("Conflict: %s cannot hold: %s needs %s, which %s forbids", a.Name, a.Name, needs, a.Name))
				} else {
					problems = append(problems, fmt.Sprintf("Conflict: %s: %s needs %s, which %s forbids", clashHead(a.Name, b.Name), a.Name, needs, b.Name))
				}
			case text.Undecided, text.Uncompared:
				if a.Name == b.Name {
					warnings = append(warnings, fmt.Sprintf("warning: %s was not decided within the search limit", a.Name))
				} else {
					warnings = append(warnings, fmt.Sprintf("warning: %s and %s were not decided within the search limit", a.Name, b.Name))
				}
			}
		}
	}
	return problems, warnings
}

func crossAbsentClashes(rules []Rule) ([]string, []string) {
	var problems, warnings []string
	for _, a := range rules {
		if a.Gated || len(a.Exists) == 0 || path.HasNegation(a.Paths) {
			continue
		}
		for _, b := range rules {
			if b.Gated || b.Name == a.Name || len(b.Absent) == 0 || b.Kind != path.KindAny || path.HasNegation(b.Paths) {
				continue
			}
			if len(a.Paths) > len(b.Paths) || !slices.Equal(a.Paths, b.Paths[:len(a.Paths)]) {
				continue
			}
			problems, warnings = absentClashes(a, b, problems, warnings)
		}
	}
	return problems, warnings
}
