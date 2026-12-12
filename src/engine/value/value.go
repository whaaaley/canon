package value

import (
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
)

// Key names a setting's scope and optional allowed values.
type Key struct {
	Scope  string
	Values []any
}

// Rule states what value a setting may take.
type Rule struct {
	Key   string
	Op    string
	Value any
}

// Entry groups one rule's value rules by quoted rule title.
type Entry struct {
	Name   string
	Values []Rule
}

// KindOf names a value's kind, text, number or bool, or returns empty for anything else.
func KindOf(value any) string {
	switch value.(type) {
	case string:
		return "text"
	case int64, float64:
		return "number"
	case bool:
		return "bool"
	}
	return ""
}

// Unlisted returns the values a rule names that the key's values leave out.
func Unlisted(rule Rule, key Key) []any {
	if len(key.Values) == 0 {
		return nil
	}
	var out []any
	for _, val := range listed(rule) {
		if !slices.ContainsFunc(key.Values, func(v any) bool { return equal(v, val) }) {
			out = append(out, val)
		}
	}
	return out
}

// MixedType reports a problem message when entries mix value kinds on one key, or empty.
func MixedType(keyName string, entries []Entry) string {
	kinds := map[string]bool{}
	for _, entry := range entries {
		for _, r := range entry.Values {
			for _, val := range listed(r) {
				if kind := KindOf(val); kind != "" {
					kinds[kind] = true
				}
			}
		}
	}
	if len(kinds) <= 1 {
		return ""
	}
	var named []string
	for _, kind := range []string{"text", "number", "bool"} {
		if kinds[kind] {
			named = append(named, kind)
		}
	}
	return keyName + ": rules mix " + strings.Join(named, " and ") + " values"
}

// Conflicting returns a smallest set of rule names whose rules allow no value, or nil.
func Conflicting(entries []Entry, allowed []any) []string {
	if satisfiable(entries, allowed) {
		return nil
	}
	kept := slices.Clone(entries)
	for i := 0; i < len(kept); {
		without := slices.Delete(slices.Clone(kept), i, i+1)
		if !satisfiable(without, allowed) {
			kept = without
			continue
		}
		i++
	}
	names := make([]string, len(kept))
	for i, entry := range kept {
		names[i] = entry.Name
	}
	return names
}

// Allows formats the conflicting rules as "<name> allows <expr>, ...".
func Allows(entries []Entry, names []string) string {
	byName := map[string][]Rule{}
	for _, entry := range entries {
		byName[entry.Name] = append(byName[entry.Name], entry.Values...)
	}
	parts := make([]string, 0, len(names))
	for _, name := range names {
		rules := byName[name]
		exprs := make([]string, 0, len(rules))
		for _, r := range rules {
			exprs = append(exprs, r.Op+" "+formatValue(r.Value))
		}
		parts = append(parts, name+" allows "+strings.Join(exprs, " and "))
	}
	return strings.Join(parts, ", ")
}

// CannotHold formats the conflicting rule names into the clash prefix.
func CannotHold(names []string) string {
	if len(names) == 1 {
		return names[0] + " cannot hold"
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1] + " cannot both hold"
}

func formatValue(val any) string {
	switch v := val.(type) {
	case string:
		return fmt.Sprintf("%q", v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'g', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	case []any:
		items := make([]string, len(v))
		for i, item := range v {
			items[i] = formatValue(item)
		}
		return "[" + strings.Join(items, ", ") + "]"
	}
	return fmt.Sprintf("%v", val)
}

func satisfiable(entries []Entry, allowed []any) bool {
	var held []Rule
	for _, entry := range entries {
		held = append(held, entry.Values...)
	}
	candidates, finite := allowed, len(allowed) > 0
	for _, rule := range held {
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
	if !finite && len(held) > 0 && KindOf(listed(held[0])[0]) == "bool" {
		candidates, finite = []any{true, false}, true
	}
	if finite {
		return slices.ContainsFunc(candidates, func(c any) bool { return holdsAll(c, held) })
	}
	return openRangeHolds(held)
}

func holdsAll(val any, rules []Rule) bool {
	for _, rule := range rules {
		if !holds(val, rule) {
			return false
		}
	}
	return true
}

func holds(val any, rule Rule) bool {
	switch rule.Op {
	case "=":
		return equal(val, rule.Value)
	case "!=":
		return !equal(val, rule.Value)
	case "in":
		return slices.ContainsFunc(listed(rule), func(v any) bool { return equal(val, v) })
	case "not in":
		return !slices.ContainsFunc(listed(rule), func(v any) bool { return equal(val, v) })
	}
	order, ok := compare(val, rule.Value)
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
func openRangeHolds(rules []Rule) bool {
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

func orZero(val *big.Float) *big.Float {
	if val == nil {
		return new(big.Float)
	}
	return val
}

func listed(rule Rule) []any {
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
	return KindOf(a) != "number" && a == b
}

func compare(a, b any) (int, bool) {
	x, xOK := exact(a)
	y, yOK := exact(b)
	if !xOK || !yOK {
		return 0, false
	}
	return x.Cmp(y), true
}

// Holds an integer, a float, or a bound already exact, with no rounding.
func exact(val any) (*big.Float, bool) {
	switch number := val.(type) {
	case int64:
		return new(big.Float).SetInt64(number), true
	case float64:
		return new(big.Float).SetFloat64(number), true
	case *big.Float:
		return number, true
	}
	return nil, false
}
