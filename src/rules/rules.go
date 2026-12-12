package rules

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/whaaaley/decide/src/engine/path"
)

const FileName = "decisions.toml"

// The rules file format version this decide reads.
const Version = 3

type File struct {
	Keys   map[string]Key
	Ignore []string
	Rules  []Rule
}

// A setting value rules may use: its scope, file or project, and the values it allows, if it lists any.
type Key struct {
	Scope  string
	Values []any
}

// A value rule states what value a setting may take.
type ValueRule struct {
	Key   string
	Op    string
	Value any
}

// A claim states what the governed files hold.
type Claim struct {
	Op    string
	Value string
}

// An option a rule turned down, and why.
type Rejected struct {
	Option string
	Why    string
}

type Rule struct {
	Name      string
	Title     string
	Paths     []string
	Kind      string
	Forbidden bool
	Exists    []string
	Absent    []string
	If        []string
	Unless    []string
	Values    []ValueRule
	Claims    []Claim
	Rejected  []Rejected
}

// A refusal stops decide before it reads the rules, so the run exits 2.
type Refusal struct {
	Message string
	// The step the refusal's next: line names, or empty for the default.
	Next string
}

func (r Refusal) Error() string {
	return r.Message
}

var topLevel = map[string]bool{"version": true, "keys": true, "ignore": true, "uses": true, "rule": true}

var fields = map[string]bool{
	"title": true, "paths": true, "kind": true,
	"forbidden": true, "exists": true, "absent": true, "if": true, "unless": true,
	"rules": true, "claims": true, "rejected": true, "body": true,
}

// The operators a value rule may use, each with the value it takes.
var ruleOps = map[string]string{
	"=": "single", "!=": "single", "<": "number", "<=": "number", ">": "number", ">=": "number", "in": "list", "not in": "list",
}

var claimOps = map[string]bool{"contains": true, "not contains": true, "matches": true, "not matches": true}

var keyScopes = map[string]bool{"file": true, "project": true}

var kinds = map[string]bool{"file": true, "dir": true}

var required = []string{"title", "paths"}

// Reads the rules file in dir once, returning it with every schema problem found and the bytes it read, or a Refusal.
func Load(dir string) (File, []string, []byte, error) {
	text, raw, problems, err := read(dir)
	if err != nil || len(problems) > 0 {
		return File{}, problems, text, err
	}
	version, isInt := raw["version"].(int64)
	if !isInt || version != Version {
		return File{}, nil, text, Refusal{Message: fmt.Sprintf("decide: %s has version %s, and this decide reads version %d", FileName, shownVersion(raw), Version)}
	}
	if uses, ok := raw["uses"].([]any); ok && len(uses) > 0 {
		return File{}, nil, text, Refusal{Message: "decide: uses is reserved and must be empty"}
	}
	for _, key := range sortedKeys(raw) {
		if !topLevel[key] {
			problems = append(problems, "unknown top-level key "+key)
		}
	}
	file := File{Keys: readKeys(raw, &problems)}
	file.Ignore = topList(raw, "ignore", &problems)
	topList(raw, "uses", &problems)
	tables, isTables := raw["rule"].([]map[string]any)
	if _, present := raw["rule"]; present && !isTables {
		problems = append(problems, "rule must be an array of [[rule]] tables")
	}
	for index, table := range tables {
		file.Rules = append(file.Rules, readRule(index, table, &problems))
	}
	count := map[string]int{}
	for _, r := range file.Rules {
		if r.Title != "" {
			count[r.Name]++
		}
	}
	reported := map[string]bool{}
	for _, r := range file.Rules {
		if r.Title != "" && count[r.Name] > 1 && !reported[r.Name] {
			reported[r.Name] = true
			problems = append(problems, fmt.Sprintf("%s: used by %d rules", r.Name, count[r.Name]))
		}
	}
	return file, problems, text, nil
}

// Reads and parses the rules file, returning a parse error as the one problem.
func read(dir string) ([]byte, map[string]any, []string, error) {
	text, err := os.ReadFile(filepath.Join(dir, FileName))
	if errors.Is(err, os.ErrNotExist) {
		return text, nil, nil, Refusal{Message: "decide: " + FileName + " not found"}
	}
	if err != nil {
		return text, nil, nil, err
	}
	raw := map[string]any{}
	if _, err := toml.Decode(string(text), &raw); err != nil {
		var parseError toml.ParseError
		if errors.As(err, &parseError) {
			return text, nil, []string{fmt.Sprintf("%s: line %d: %s", FileName, parseError.Position.Line, parseError.Message)}, nil
		}
		return text, nil, []string{FileName + ": " + err.Error()}, nil
	}
	return text, raw, nil, nil
}

func shownVersion(raw map[string]any) string {
	value, present := raw["version"]
	if !present {
		return "none"
	}
	return fmt.Sprintf("%#v", value)
}

func topList(raw map[string]any, key string, problems *[]string) []string {
	value, present := raw[key]
	if !present {
		*problems = append(*problems, "missing top-level "+key)
		return nil
	}
	list, ok := stringList(value)
	if !ok {
		*problems = append(*problems, "top-level "+key+" must be an array of strings")
	}
	return list
}

func readRule(index int, table map[string]any, problems *[]string) Rule {
	title, _ := table["title"].(string)
	name := strconv.Quote(title)
	if title == "" {
		name = fmt.Sprintf("rule %d", index+1)
	}
	report := func(message string) {
		*problems = append(*problems, name+": "+message)
	}
	for _, key := range sortedKeys(table) {
		if !fields[key] {
			report("unknown key " + key)
		}
	}
	for _, key := range required {
		if _, present := table[key]; !present {
			report("missing " + key)
		}
	}
	text := func(key string) string {
		value, present := table[key]
		if !present {
			return ""
		}
		s, ok := value.(string)
		if !ok {
			report(key + " must be a string")
		}
		return s
	}
	rule := Rule{Name: name, Title: text("title"), Kind: text("kind")}
	if s, ok := table["title"].(string); ok && s == "" {
		report("title must not be empty")
	}
	text("body")
	if value, present := table["paths"]; present {
		paths, ok := stringList(value)
		if !ok {
			report("paths must be an array of strings")
		}
		if ok && len(paths) == 0 {
			report("paths must list at least one pattern")
		}
		rule.Paths = paths
	}
	if kind, isText := table["kind"].(string); isText && !kinds[kind] {
		report("kind must be file or dir")
	}
	if value, present := table["forbidden"]; present {
		b, ok := value.(bool)
		if !ok {
			report("forbidden must be a bool")
		}
		rule.Forbidden = b
	}
	readStrings := func(key string) []string {
		value, present := table[key]
		if !present {
			return nil
		}
		list, ok := stringList(value)
		if !ok {
			report(key + " must be an array of strings")
		}
		return list
	}
	rule.Exists = readStrings("exists")
	rule.Absent = readStrings("absent")
	rule.If = readStrings("if")
	rule.Unless = readStrings("unless")
	validatePathsAndTargets(rule, report)
	rule.Values = readValues(tables(table, "rules", report), report)
	rule.Claims = readClaims(tables(table, "claims", report), report)
	rule.Rejected = readRejected(tables(table, "rejected", report), report)
	if !rule.Forbidden && len(rule.Exists) == 0 && len(rule.Absent) == 0 && len(rule.Values) == 0 && len(rule.Claims) == 0 {
		report("states no check")
	}
	return rule
}

func validatePathsAndTargets(rule Rule, report func(string)) {
	var positive []*path.Template
	pathsOK := true
	for _, p := range rule.Paths {
		raw, negated := strings.CutPrefix(p, "!")
		tmpl, err := path.Parse(raw)
		if err != nil {
			report(err.Error())
			pathsOK = false
			continue
		}
		if !negated {
			positive = append(positive, tmpl)
		}
	}
	for _, group := range []struct {
		name    string
		targets []string
	}{
		{"exists", rule.Exists},
		{"absent", rule.Absent},
		{"if", rule.If},
		{"unless", rule.Unless},
	} {
		for _, target := range group.targets {
			refs, err := path.TargetCaptures(target)
			if err != nil {
				report(err.Error())
				continue
			}
			if !pathsOK {
				continue
			}
			for _, ref := range refs {
				boundAll := len(positive) > 0
				for _, tmpl := range positive {
					if !slices.Contains(tmpl.Captures(), ref) {
						boundAll = false
						break
					}
				}
				if !boundAll {
					report(fmt.Sprintf("%s target %q names capture %q not bound by paths", group.name, target, ref))
				}
			}
		}
	}
}

// Reads the [keys] table, reporting a missing table, an unknown scope, or values that are not a non-empty list.
func readKeys(raw map[string]any, problems *[]string) map[string]Key {
	value, present := raw["keys"]
	if !present {
		*problems = append(*problems, "missing top-level keys")
		return nil
	}
	table, ok := value.(map[string]any)
	if !ok {
		*problems = append(*problems, "top-level keys must be a [keys] table")
		return nil
	}
	keys := map[string]Key{}
	for _, name := range sortedKeys(table) {
		report := func(message string) {
			*problems = append(*problems, "keys "+name+": "+message)
		}
		entry, ok := table[name].(map[string]any)
		if !ok {
			report("must be a table of scope and values")
			continue
		}
		for _, field := range sortedKeys(entry) {
			if field != "scope" && field != "values" {
				report("unknown field " + field)
			}
		}
		key := Key{}
		key.Scope, _ = entry["scope"].(string)
		if !keyScopes[key.Scope] {
			report("scope must be file or project")
		}
		if values, present := entry["values"]; present {
			list, ok := values.([]any)
			if !ok || len(list) == 0 {
				report("values must be a non-empty list")
				list = nil
			}
			for _, item := range list {
				if KindOf(item) == "" || KindOf(item) != KindOf(list[0]) || !finite(item) {
					report("values must be finite text, numbers or bools of one type")
					list = nil
					break
				}
			}
			key.Values = list
		}
		keys[name] = key
	}
	return keys
}

// Returns the array of tables under key, reporting any other value.
func tables(table map[string]any, key string, report func(string)) []map[string]any {
	value, present := table[key]
	if !present {
		return nil
	}
	if list, ok := value.([]map[string]any); ok {
		return list
	}
	items, ok := value.([]any)
	if !ok {
		report(key + " must be an array of tables")
		return nil
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			report(key + " must be an array of tables")
			return nil
		}
		out = append(out, entry)
	}
	return out
}

func readValues(entries []map[string]any, report func(string)) []ValueRule {
	var values []ValueRule
	for index, entry := range entries {
		name := fmt.Sprintf("rule %d", index+1)
		key, keyOK := entry["key"].(string)
		op, opOK := entry["op"].(string)
		value, valuePresent := entry["value"]
		if !keyOK || !opOK || !valuePresent || len(entry) != 3 {
			report(name + " needs key, op and value")
			continue
		}
		kind, known := ruleOps[op]
		if !known {
			report(name + " op " + op + " is not an operator")
			continue
		}
		if problem := valueProblem(op, kind, value); problem != "" {
			report(name + " " + problem)
			continue
		}
		values = append(values, ValueRule{Key: key, Op: op, Value: value})
	}
	return values
}

// Names what is wrong with a value rule's value for its operator, or returns empty.
func valueProblem(op, kind string, value any) string {
	switch kind {
	case "number":
		if KindOf(value) != "number" {
			return "op " + op + " needs a number"
		}
	case "single":
		if KindOf(value) == "" {
			return "op " + op + " needs text, a number or a bool"
		}
	case "list":
		items, ok := value.([]any)
		if !ok || len(items) == 0 {
			return "op " + op + " needs a non-empty list of one type"
		}
		first := KindOf(items[0])
		for _, item := range items {
			if kind := KindOf(item); kind == "" || kind != first {
				return "op " + op + " needs a non-empty list of one type"
			}
			if !finite(item) {
				return "value must be finite"
			}
		}
		return ""
	}
	if !finite(value) {
		return "value must be finite"
	}
	return ""
}

// Names a value's kind, text, number or bool, or returns empty for anything else.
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

func finite(value any) bool {
	number, isFloat := value.(float64)
	return !isFloat || (!math.IsInf(number, 0) && !math.IsNaN(number))
}

func readClaims(entries []map[string]any, report func(string)) []Claim {
	var claims []Claim
	for index, entry := range entries {
		name := fmt.Sprintf("claim %d", index+1)
		op, opOK := entry["op"].(string)
		value, valuePresent := entry["value"]
		if !opOK || !valuePresent || len(entry) != 2 {
			report(name + " needs op and value")
			continue
		}
		if !claimOps[op] {
			report(name + " op " + op + " is not a claim operator")
			continue
		}
		text, ok := value.(string)
		if !ok {
			report(name + " value must be text")
			continue
		}
		if op == "matches" || op == "not matches" {
			if _, err := regexp.Compile("(?m)" + text); err != nil {
				report(fmt.Sprintf("%s pattern %q does not compile: %v", name, text, err))
				continue
			}
		}
		claims = append(claims, Claim{Op: op, Value: text})
	}
	return claims
}

func readRejected(entries []map[string]any, report func(string)) []Rejected {
	var rejected []Rejected
	for index, entry := range entries {
		option, optionOK := entry["option"].(string)
		why, whyOK := entry["why"].(string)
		if !optionOK || !whyOK || len(entry) != 2 {
			report(fmt.Sprintf("rejected %d needs option and why", index+1))
			continue
		}
		rejected = append(rejected, Rejected{Option: option, Why: why})
	}
	return rejected
}

func stringList(value any) ([]string, bool) {
	items, ok := value.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, ok := item.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
