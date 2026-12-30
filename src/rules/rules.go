package rules

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	gopath "path"
	"path/filepath"
	"regexp"
	"regexp/syntax"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	codepat "github.com/whaaaley/canon/src/engine/code"
	"github.com/whaaaley/canon/src/engine/path"
	"github.com/whaaaley/canon/src/engine/text"
	"github.com/whaaaley/canon/src/engine/value"
)

const FileName = "canon.toml"

const Version = 4

type File struct {
	Keys      map[string]Key
	Ignore    []string
	Uses      []string
	GitIgnore bool
	Patterns  map[string]Pattern
	Rules     []Rule
}

type Pattern struct {
	Regex    string
	Language string
	Code     string
	Hits     []string
	Misses   []string
	Shared   bool
	valid    bool
}

type Key = value.Key

type ValueRule = value.Rule

type Claim struct {
	Op       text.Op
	Value    string
	Pattern  string
	Language string
	Each     bool
}

type Rejected struct {
	Option string
	Why    string
}

type Rule struct {
	Name      string
	File      string
	Shared    bool
	Title     string
	Why       string
	Paths     []string
	Kind      path.Kind
	Forbidden bool
	Exists    []string
	Absent    []string
	If        []string
	Unless    []string
	Values    []ValueRule
	Claims    []Claim
	Sync      []Sync
	Tree      *Tree
	Rejected  []Rejected
	Skips     []Skip
}

type Skip struct {
	Paths []string
	Why   string
}

func (r Rule) Scope() []string {
	scope := slices.Clone(r.Paths)
	for _, skip := range r.Skips {
		for _, p := range skip.Paths {
			scope = append(scope, "!"+p)
		}
	}
	return scope
}

type Refusal struct {
	Message string
}

func (r Refusal) Error() string {
	return r.Message
}

var topLevel = map[string]bool{"version": true, "keys": true, "ignore": true, "uses": true, "gitignore": true, "patterns": true, "rule": true, "skip": true}

var fields = map[string]bool{
	"title": true, "paths": true, "kind": true,
	"forbidden": true, "exists": true, "absent": true, "if": true, "unless": true,
	"rules": true, "claims": true, "sync": true, "tree": true, "why": true, "rejected": true,
}

var ruleOps = map[value.Op]opShape{
	value.Equal: singleShape, value.NotEqual: singleShape, value.Less: numberShape, value.LessEqual: numberShape, value.Greater: numberShape, value.GreaterEqual: numberShape, value.In: listShape, value.NotIn: listShape,
}

var claimOps = map[text.Op]bool{text.Contains: true, text.NotContains: true, text.Matches: true, text.NotMatches: true}

var required = []string{"title", "paths", "why"}

var patternName = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

const FolderName = ".canon"

func readSource(raw any, report func(string)) value.Source {
	table, _ := raw.(map[string]any)
	name, _ := table["path"].(string)
	at, _ := stringList(table["at"])
	switch {
	case len(table) != 2 || name == "" || len(at) == 0:
		report("source must be { path, at }")
	case !inProject(name, ".json") && !inProject(name, ".toml"):
		report(fmt.Sprintf("source path %q must be a .json or .toml file inside the project", name))
	}
	return value.Source{Path: name, At: at}
}

func inProject(name, suffix string) bool {
	return fs.ValidPath(name) && !strings.Contains(name, `\`) && strings.HasSuffix(name, suffix)
}

type source struct {
	name   string
	raw    map[string]any
	shared bool
}

func Load(dir string) (File, []string, error) {
	sources, problems, err := readAll(dir)
	if err != nil || len(problems) > 0 {
		return File{}, problems, err
	}
	if err := checkVersions(sources); err != nil {
		return File{}, nil, err
	}
	uses, _ := stringList(sources[0].raw["uses"])
	sources, problems, err = readUses(dir, uses, sources)
	if err != nil || len(problems) > 0 {
		return File{}, problems, err
	}
	if err := checkVersions(sources); err != nil {
		return File{}, nil, err
	}
	folder := len(sources) > 1 || sources[0].name != FileName
	file := File{Uses: uses, Keys: map[string]Key{}, Patterns: map[string]Pattern{}}
	keyFile, patternFile := map[string]string{}, map[string]string{}
	var ruleTables []map[string]any
	var ruleSources []source
	for n, src := range sources {
		var own []string
		for _, key := range slices.Sorted(maps.Keys(src.raw)) {
			switch {
			case !topLevel[key]:
				own = append(own, "unknown top-level key "+key)
			case n > 0 && (key == "ignore" || key == "uses" || key == "gitignore"):
				own = append(own, key+" belongs only in "+sources[0].name)
			case src.shared && key == "skip":
				own = append(own, "skip belongs only in the project's own files")
			}
		}
		if n == 0 || src.raw["keys"] != nil {
			keys := readKeys(src.raw, &own)
			for _, name := range slices.Sorted(maps.Keys(keys)) {
				k := keys[name]
				if first, dup := keyFile[name]; dup {
					own = append(own, fmt.Sprintf("key %s is also defined in %s", name, first))
				}
				file.Keys[name], keyFile[name] = k, src.name
			}
		}
		if n == 0 {
			file.Ignore = topList(src.raw, "ignore", &own)
			if value, present := src.raw["gitignore"]; present {
				on, ok := value.(bool)
				if !ok {
					own = append(own, "top-level gitignore must be true or false")
				}
				file.GitIgnore = on
			}
		}
		patterns := readPatterns(src.raw, &own)
		for _, name := range slices.Sorted(maps.Keys(patterns)) {
			pat := patterns[name]
			if first, dup := patternFile[name]; dup {
				own = append(own, fmt.Sprintf("pattern %s is also defined in %s", name, first))
			}
			pat.Shared = src.shared
			file.Patterns[name], patternFile[name] = pat, src.name
		}
		if n == 0 {
			topList(src.raw, "uses", &own)
		}
		if _, present := src.raw["rule"]; present {
			tabs := tables(src.raw, "rule", func(string) {
				own = append(own, "rule must be an array of [[rule]] tables")
			})
			ruleTables = append(ruleTables, tabs...)
			for range tabs {
				ruleSources = append(ruleSources, src)
			}
		}
		if folder && src.raw["rule"] == nil && src.raw["keys"] == nil && src.raw["patterns"] == nil && (src.raw["skip"] == nil || src.shared) {
			own = append(own, "holds no rules, keys or patterns")
		}
		problems = append(problems, prefixed(folder, src.name, own)...)
	}
	for index, table := range ruleTables {
		var own []string
		rule, src := readRule(index, table, file.Patterns, &own), ruleSources[index]
		rule.Shared = src.shared
		if folder {
			rule.File = src.name
		}
		file.Rules = append(file.Rules, rule)
		problems = append(problems, prefixed(folder, src.name, own)...)
	}
	for _, src := range sources {
		if !src.shared {
			var own []string
			readSkips(src.raw, file.Rules, &own)
			problems = append(problems, prefixed(folder, src.name, own)...)
		}
	}
	count := map[string]int{}
	for _, r := range file.Rules {
		if r.Title != "" {
			count[r.Name]++
		}
	}
	var files map[string][]string
	for _, r := range file.Rules {
		if r.Title != "" && count[r.Name] > 1 {
			if files == nil && folder {
				files = filesOf(file.Rules, count)
			}
			problem := fmt.Sprintf("%s: used by %d rules", r.Name, count[r.Name])
			if names := slices.Compact(files[r.Name]); len(names) > 1 {
				problem += ", in " + strings.Join(names, " and ")
			}
			problems = append(problems, problem)
			count[r.Name] = 0
		}
	}
	return file, problems, nil
}

func filesOf(all []Rule, count map[string]int) map[string][]string {
	files := map[string][]string{}
	for _, r := range all {
		if count[r.Name] > 1 {
			files[r.Name] = append(files[r.Name], r.File)
		}
	}
	return files
}

func readSkips(raw map[string]any, all []Rule, problems *[]string) {
	entries := tables(raw, "skip", func(string) {
		*problems = append(*problems, "skip must be an array of [[skip]] tables")
	})
	for index, entry := range entries {
		report := func(message string) {
			*problems = append(*problems, fmt.Sprintf("skip %d: %s", index+1, message))
		}
		for _, key := range slices.Sorted(maps.Keys(entry)) {
			if key != "rule" && key != "paths" && key != "why" {
				report("unknown key " + key)
			}
		}
		title, _ := entry["rule"].(string)
		why, _ := entry["why"].(string)
		paths, _ := stringList(entry["paths"])
		if title == "" || strings.TrimSpace(why) == "" || len(paths) == 0 {
			report("needs rule, paths and why")
			continue
		}
		for _, p := range paths {
			if strings.HasPrefix(p, "!") {
				report(fmt.Sprintf("path %q must not start with !", p))
			} else if _, err := path.Parse(p); err != nil {
				report(err.Error())
			}
		}
		at := slices.IndexFunc(all, func(r Rule) bool { return r.Title == title })
		if at < 0 {
			report("no rule is titled " + strconv.Quote(title))
			continue
		}
		all[at].Skips = append(all[at].Skips, Skip{Paths: paths, Why: why})
	}
}

func (f File) Without(title string) (File, bool) {
	at := slices.IndexFunc(f.Rules, func(r Rule) bool { return r.Title == title })
	if at < 0 {
		return f, false
	}
	used := func(all []Rule, pattern string) bool {
		return slices.ContainsFunc(all, func(r Rule) bool {
			return slices.ContainsFunc(r.Claims, func(c Claim) bool { return c.Pattern == pattern })
		})
	}
	left := f.Rules[at : at+1]
	kept := slices.Concat(f.Rules[:at], f.Rules[at+1:])
	f.Patterns = maps.Clone(f.Patterns)
	maps.DeleteFunc(f.Patterns, func(name string, _ Pattern) bool { return used(left, name) && !used(kept, name) })
	f.Rules = kept
	return f, true
}

func prefixed(folder bool, name string, problems []string) []string {
	if !folder {
		return problems
	}
	for i, p := range problems {
		problems[i] = name + ": " + p
	}
	return problems
}

func readAll(dir string) ([]source, []string, error) {
	_, fileErr := os.Stat(filepath.Join(dir, FileName))
	info, folderErr := os.Stat(filepath.Join(dir, FolderName))
	switch {
	case fileErr == nil && folderErr == nil:
		return nil, nil, Refusal{Message: "canon: " + FileName + " and " + FolderName + "/ both exist; keep one"}
	case folderErr != nil:
		text, err := os.ReadFile(filepath.Join(dir, FileName))
		raw, problems, err := decode(FileName, text, err)
		return []source{{name: FileName, raw: raw}}, problems, err
	case !info.IsDir():
		return nil, nil, Refusal{Message: "canon: " + FolderName + " must be a folder"}
	}
	entries, err := os.ReadDir(filepath.Join(dir, FolderName))
	if err != nil {
		return nil, nil, err
	}
	var sources []source
	var problems []string
	for _, e := range entries {
		name := FolderName + "/" + e.Name()
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".toml") {
			problems = append(problems, name+": "+FolderName+"/ holds only .toml files")
			continue
		}
		text, err := os.ReadFile(filepath.Join(dir, FolderName, e.Name()))
		raw, own, err := decode(name, text, err)
		if err != nil {
			return nil, nil, err
		}
		problems = append(problems, own...)
		src := source{name: name, raw: raw}
		if e.Name() == FileName {
			sources = append([]source{src}, sources...)
		} else {
			sources = append(sources, src)
		}
	}
	if len(sources) == 0 || sources[0].name != FolderName+"/"+FileName {
		return nil, nil, Refusal{Message: "canon: " + FolderName + "/ has no " + FileName}
	}
	return sources, problems, nil
}

func readUses(dir string, uses []string, sources []source) ([]source, []string, error) {
	if len(uses) == 0 {
		return sources, nil, nil
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	var problems []string
	listing := sources[0].name + ": uses "
	for _, name := range uses {
		switch {
		case !inProject(name, ".toml"):
			problems = append(problems, listing+strconv.Quote(name)+" must be the path of a .toml file inside the project")
			continue
		case slices.ContainsFunc(sources, func(src source) bool { return src.name == name }):
			problems = append(problems, listing+strconv.Quote(name)+", which is read already")
			continue
		case throughLink(root, name):
			problems = append(problems, listing+strconv.Quote(name)+" must not pass through a symlink")
			continue
		}
		text, err := root.ReadFile(name)
		raw, own, err := decode(name, text, err)
		if err != nil {
			return nil, nil, err
		}
		problems = append(problems, own...)
		sources = append(sources, source{name: name, raw: raw, shared: true})
	}
	return sources, problems, nil
}

func throughLink(root *os.Root, name string) bool {
	for ; name != "."; name = gopath.Dir(name) {
		if info, err := root.Lstat(name); err == nil && info.Mode()&fs.ModeSymlink != 0 {
			return true
		}
	}
	return false
}

func decode(name string, text []byte, err error) (map[string]any, []string, error) {
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, Refusal{Message: "canon: " + name + " not found"}
	}
	if err != nil {
		return nil, nil, err
	}
	raw := map[string]any{}
	if err := toml.Unmarshal(text, &raw); err != nil {
		var decodeError *toml.DecodeError
		if errors.As(err, &decodeError) {
			row, _ := decodeError.Position()
			return nil, []string{fmt.Sprintf("%s: line %d: %s", name, row, decodeError.Error())}, nil
		}
		return nil, []string{name + ": " + err.Error()}, nil
	}
	return raw, nil, nil
}

func checkVersions(sources []source) error {
	for _, src := range sources {
		version, isInt := src.raw["version"].(int64)
		if !isInt || version != Version {
			return Refusal{Message: fmt.Sprintf("canon: %s has version %s, and this canon reads version %d", src.name, shownVersion(src.raw), Version)}
		}
	}
	return nil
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

func readRule(index int, table map[string]any, patterns map[string]Pattern, problems *[]string) Rule {
	title, _ := table["title"].(string)
	name := strconv.Quote(title)
	if title == "" {
		name = fmt.Sprintf("rule %d", index+1)
	}
	report := func(message string) {
		*problems = append(*problems, name+": "+message)
	}
	for _, key := range slices.Sorted(maps.Keys(table)) {
		if !fields[key] {
			report("unknown key " + key)
		}
	}
	for _, key := range required {
		if _, present := table[key]; !present {
			report("missing " + key)
		}
	}
	field := func(key string) string {
		value, present := table[key]
		s, ok := value.(string)
		if present && !ok {
			report(key + " must be a string")
		}
		return s
	}
	rule := Rule{Name: name, Title: field("title"), Why: field("why"), Kind: path.Kind(field("kind"))}
	if s, ok := table["title"].(string); ok && s == "" {
		report("title must not be empty")
	}
	if s, ok := table["why"].(string); ok && strings.TrimSpace(s) == "" {
		report("why must not be empty")
	}
	readStrings := func(key string) ([]string, bool) {
		value, present := table[key]
		if !present {
			return nil, false
		}
		list, ok := stringList(value)
		if !ok {
			report(key + " must be an array of strings")
			return nil, false
		}
		return list, true
	}
	if paths, ok := readStrings("paths"); ok {
		if len(paths) == 0 {
			report("paths must list at least one pattern")
		}
		rule.Paths = paths
	}
	if kind, isText := table["kind"].(string); isText && path.Kind(kind) != path.KindFile && path.Kind(kind) != path.KindDir {
		report("kind must be file or dir")
	}
	forbidden, isBool := table["forbidden"].(bool)
	if _, present := table["forbidden"]; present && !isBool {
		report("forbidden must be a bool")
	}
	rule.Forbidden = forbidden
	rule.Exists, _ = readStrings("exists")
	rule.Absent, _ = readStrings("absent")
	rule.If, _ = readStrings("if")
	rule.Unless, _ = readStrings("unless")
	validatePathsAndTargets(rule, report)
	rule.Values = readValues(tables(table, "rules", report), report)
	rule.Claims = readClaims(tables(table, "claims", report), patterns, report)
	if _, present := table["sync"]; present {
		rule.Sync = readSync(tables(table, "sync", report), report)
		if rule.Kind == path.KindDir {
			report("sync requires regular files")
		}
		if rule.Forbidden {
			report("sync cannot be used with forbidden")
		}
	}
	if value, present := table["tree"]; present {
		rule.Tree = readTree(value, report)
		if rule.Kind == path.KindDir {
			report("tree requires regular files")
		}
		if rule.Forbidden {
			report("tree cannot be used with forbidden")
		}
	}
	rule.Rejected = readRejected(tables(table, "rejected", report), report)
	stated := func(key string) bool {
		value, present := table[key]
		if list, isList := value.([]any); isList && key != "forbidden" {
			return len(list) > 0
		}
		return present && (value != false || key != "forbidden")
	}
	if !slices.ContainsFunc([]string{"forbidden", "exists", "absent", "rules", "claims", "sync", "tree"}, stated) {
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
				if len(positive) == 0 || slices.ContainsFunc(positive, func(tmpl *path.Template) bool {
					return !slices.Contains(tmpl.Captures(), ref)
				}) {
					report(fmt.Sprintf("%s target %q names capture %q not bound by paths", group.name, target, ref))
				}
			}
		}
	}
}

func readKeys(raw map[string]any, problems *[]string) map[string]Key {
	rawKeys, present := raw["keys"]
	if !present {
		*problems = append(*problems, "missing top-level keys")
		return nil
	}
	table, ok := rawKeys.(map[string]any)
	if !ok {
		*problems = append(*problems, "top-level keys must be a [keys] table")
		return nil
	}
	keys := map[string]Key{}
	for _, name := range slices.Sorted(maps.Keys(table)) {
		report := func(message string) {
			*problems = append(*problems, "keys "+name+": "+message)
		}
		entry, ok := table[name].(map[string]any)
		if !ok {
			report("must be a table of scope and values")
			continue
		}
		for _, field := range slices.Sorted(maps.Keys(entry)) {
			if field != "scope" && field != "values" && field != "source" {
				report("unknown field " + field)
			}
		}
		key := Key{}
		scope, _ := entry["scope"].(string)
		key.Scope = value.Scope(scope)
		if key.Scope != value.ScopeFile && key.Scope != value.ScopeProject {
			report("scope must be file or project")
		}
		if values, present := entry["values"]; present {
			list, ok := values.([]any)
			if !ok || len(list) == 0 {
				report("values must be a non-empty list")
				list = nil
			}
			for _, item := range list {
				if value.KindOf(item) == value.NoType || value.KindOf(item) != value.KindOf(list[0]) || !finite(item) {
					report("values must be finite text, numbers or bools of one type")
					list = nil
					break
				}
			}
			key.Values = list
		}
		if raw, present := entry["source"]; present {
			key.Source = readSource(raw, report)
			if key.Scope == value.ScopeFile {
				report("source needs scope project")
			}
		}
		keys[name] = key
	}
	return keys
}

func tables(table map[string]any, key string, report func(string)) []map[string]any {
	value, present := table[key]
	if !present {
		return nil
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
		opText, opOK := entry["op"].(string)
		op := value.Op(opText)
		val, valuePresent := entry["value"]
		if !keyOK || !opOK || !valuePresent || len(entry) != 3 {
			report(name + " needs key, op and value")
			continue
		}
		shape, known := ruleOps[op]
		if !known {
			report(name + " op " + opText + " is not an operator")
			continue
		}
		if problem := valueProblem(op, shape, val); problem != "" {
			report(name + " " + problem)
			continue
		}
		values = append(values, ValueRule{Key: key, Op: op, Value: val})
	}
	return values
}

func valueProblem(op value.Op, shape opShape, val any) string {
	switch shape {
	case numberShape:
		if value.KindOf(val) != value.NumberType {
			return "op " + string(op) + " needs a number"
		}
	case singleShape:
		if value.KindOf(val) == value.NoType {
			return "op " + string(op) + " needs text, a number or a bool"
		}
	case listShape:
		items, ok := val.([]any)
		if !ok || len(items) == 0 {
			return "op " + string(op) + " needs a non-empty list of one type"
		}
		first := value.KindOf(items[0])
		for _, item := range items {
			if kind := value.KindOf(item); kind == value.NoType || kind != first {
				return "op " + string(op) + " needs a non-empty list of one type"
			}
			if !finite(item) {
				return "value must be finite"
			}
		}
		return ""
	}
	if !finite(val) {
		return "value must be finite"
	}
	return ""
}

func finite(val any) bool {
	number, isFloat := val.(float64)
	return !isFloat || (!math.IsInf(number, 0) && !math.IsNaN(number))
}

func readClaims(entries []map[string]any, patterns map[string]Pattern, report func(string)) []Claim {
	var claims []Claim
	for index, entry := range entries {
		name := fmt.Sprintf("claim %d", index+1)
		opText, opOK := entry["op"].(string)
		op := text.Op(opText)
		value, valuePresent := entry["value"]
		reference, patternPresent := entry["pattern"]
		eachValue, eachPresent := entry["each"]
		each, eachOK := eachValue.(bool)
		known := 1
		for _, present := range []bool{valuePresent, patternPresent, eachPresent} {
			if present {
				known++
			}
		}
		if !opOK || (!valuePresent && !patternPresent) || len(entry) != known {
			report(name + " needs op and value or pattern, and takes only each besides")
			continue
		}
		if !claimOps[op] {
			report(name + " op " + opText + " is not a claim operator")
			continue
		}
		regex := op == text.Matches || op == text.NotMatches
		if regex && valuePresent {
			report(name + " op " + opText + " takes pattern, not value")
			continue
		}
		if !regex && patternPresent {
			report(name + " op " + opText + " takes value, not pattern")
			continue
		}
		if eachPresent && !eachOK {
			report(name + " each must be true or false")
			continue
		}
		if each && op != text.Contains && op != text.Matches {
			report(name + " each applies only to contains and matches, since " + opText + " already holds in every governed file")
			continue
		}
		if regex {
			patternName, ok := reference.(string)
			if !ok {
				report(name + " pattern must be a string")
				continue
			}
			pattern, found := patterns[patternName]
			if !found {
				report(name + " names unknown pattern " + patternName)
				continue
			}
			if pattern.valid {
				claim := Claim{Op: op, Value: pattern.Regex, Pattern: patternName, Each: each}
				if pattern.Language != "" {
					claim.Value, claim.Language = pattern.Code, pattern.Language
				}
				claims = append(claims, claim)
			}
			continue
		}
		literal, ok := value.(string)
		if !ok {
			report(name + " value must be text")
			continue
		}
		claims = append(claims, Claim{Op: op, Value: literal, Each: each})
	}
	return claims
}

func readPatterns(raw map[string]any, problems *[]string) map[string]Pattern {
	section, present := raw["patterns"]
	if !present {
		return nil
	}
	entries, ok := section.(map[string]any)
	if !ok {
		*problems = append(*problems, "patterns must be a table")
		return nil
	}
	patterns := map[string]Pattern{}
	for _, name := range slices.Sorted(maps.Keys(entries)) {
		prefix := "patterns." + name
		entry, ok := entries[name].(map[string]any)
		if !ok {
			*problems = append(*problems, prefix+" must be a table")
			continue
		}
		report := func(message string) { *problems = append(*problems, prefix+": "+message) }
		pattern := Pattern{valid: true}
		if !patternName.MatchString(name) {
			report("name must be lowercase words joined by -")
		}
		for _, key := range slices.Sorted(maps.Keys(entry)) {
			switch key {
			case "regex", "code", "language", "hits", "misses":
			default:
				report("unknown key " + key)
			}
		}
		_, hasRegex := entry["regex"]
		_, hasCode := entry["code"]
		switch {
		case hasRegex && hasCode:
			report("holds regex and code; a pattern holds one")
			pattern.valid = false
		case hasCode:
			readCode(entry, &pattern, report)
		default:
			readRegex(entry, &pattern, report)
		}
		samples := func(key string) []string {
			value, present := entry[key]
			list, ok := stringList(value)
			switch {
			case present && !ok:
				report(key + " must be a list of strings")
			case len(list) == 0:
				report(key + " must list at least one text")
			}
			return list
		}
		pattern.Hits = samples("hits")
		pattern.Misses = samples("misses")
		patterns[name] = pattern
	}
	return patterns
}

func readRegex(entry map[string]any, pattern *Pattern, report func(string)) {
	if _, present := entry["language"]; present {
		report("language applies only to code")
	}
	regex, ok := entry["regex"].(string)
	if !ok {
		report("regex must be a string")
		pattern.valid = false
		return
	}
	if _, err := syntax.Parse("(?m)"+regex, syntax.Perl); err != nil {
		report(fmt.Sprintf("regex does not compile: %v", err))
		pattern.valid = false
	}
	pattern.Regex = regex
}

func readCode(entry map[string]any, pattern *Pattern, report func(string)) {
	code, codeOK := entry["code"].(string)
	language, languageOK := entry["language"].(string)
	switch {
	case !codeOK:
		report("code must be a string")
	case !languageOK:
		report("code needs language, a string")
	case !codepat.Known(language):
		report("language " + language + " is not one canon ships; it ships go")
	default:
		if _, err := codepat.Compile(language, code); err != nil {
			report(err.Error())
			break
		}
		pattern.Code, pattern.Language = code, language
		return
	}
	pattern.valid = false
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
