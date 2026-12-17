package value

import (
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
)

type Key struct {
	Scope  Scope
	Values []any
}

type Rule struct {
	Key   string
	Op    Op
	Value any
}

type Entry struct {
	Name   string
	Values []Rule
}

func KindOf(value any) Type {
	switch value.(type) {
	case string:
		return TextType
	case int64, float64:
		return NumberType
	case bool:
		return BoolType
	}
	return NoType
}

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

func MixedType(keyName string, entries []Entry) string {
	kinds := map[Type]bool{}
	for _, entry := range entries {
		for _, r := range entry.Values {
			for _, val := range listed(r) {
				if kind := KindOf(val); kind != NoType {
					kinds[kind] = true
				}
			}
		}
	}
	if len(kinds) <= 1 {
		return ""
	}
	var named []string
	for _, kind := range []Type{TextType, NumberType, BoolType} {
		if kinds[kind] {
			named = append(named, string(kind))
		}
	}
	return keyName + ": rules mix " + strings.Join(named, " and ") + " values"
}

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
			exprs = append(exprs, string(r.Op)+" "+formatValue(r.Value))
		}
		parts = append(parts, name+" allows "+strings.Join(exprs, " and "))
	}
	return strings.Join(parts, ", ")
}

func CannotHold(names []string) string {
	if len(names) == 1 {
		return names[0] + " cannot hold"
	}
	if len(names) == 2 {
		return names[0] + " and " + names[1] + " cannot both hold"
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1] + " cannot all hold"
}

func formatValue(val any) string {
	switch v := val.(type) {
	case string:
		return strconv.Quote(v)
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
		if rule.Op != Equal && rule.Op != In {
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
	if !finite && len(held) > 0 && KindOf(listed(held[0])[0]) == BoolType {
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
	case Equal:
		return equal(val, rule.Value)
	case NotEqual:
		return !equal(val, rule.Value)
	case In:
		return slices.ContainsFunc(listed(rule), func(v any) bool { return equal(val, v) })
	case NotIn:
		return !slices.ContainsFunc(listed(rule), func(v any) bool { return equal(val, v) })
	case Less, LessEqual, Greater, GreaterEqual:
		// ordered below
	}
	order, ok := compare(val, rule.Value)
	if !ok {
		return false
	}
	switch rule.Op {
	case Less:
		return order < 0
	case LessEqual:
		return order <= 0
	case Greater:
		return order > 0
	case GreaterEqual:
		return order >= 0
	case Equal, NotEqual, In, NotIn:
		// returned by the switch above
	}
	return false
}

func openRangeHolds(rules []Rule) bool {
	var low, high *big.Float
	lowOpen, highOpen := false, false
	for _, rule := range rules {
		bound, ok := exact(rule.Value)
		if !ok {
			continue
		}
		switch rule.Op {
		case Greater, GreaterEqual:
			if low == nil || bound.Cmp(low) > 0 || (bound.Cmp(low) == 0 && rule.Op == Greater) {
				low, lowOpen = bound, rule.Op == Greater
			}
		case Less, LessEqual:
			if high == nil || bound.Cmp(high) < 0 || (bound.Cmp(high) == 0 && rule.Op == Less) {
				high, highOpen = bound, rule.Op == Less
			}
		case Equal, NotEqual, In, NotIn:
			// not a bound on an open range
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
	return KindOf(a) != NumberType && a == b
}

func compare(a, b any) (int, bool) {
	x, xOK := exact(a)
	y, yOK := exact(b)
	if !xOK || !yOK {
		return 0, false
	}
	return x.Cmp(y), true
}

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
