package path

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/whaaaley/canon/src/engine/text"
)

const (
	segment      = `[^/]`
	captureValue = `[a-zA-Z0-9_-]+`
)

type Template struct {
	Source      string
	matchSource string
	re          *regexp.Regexp
	kind        matchKind
	prefix      string
	suffix      string
	groups      []string
	constraints map[string]*regexp.Regexp
	language    string
	exact       bool
}

func identStart(b byte) bool {
	return ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z')
}

func identChar(b byte) bool {
	return identStart(b) || ('0' <= b && b <= '9') || b == '_'
}

func parseCapture(s string) (name, constraint string, consumed int, ok bool, err error) {
	if len(s) < 3 || s[0] != '{' || !identStart(s[1]) {
		return "", "", 0, false, nil
	}
	i := 2
	for i < len(s) && identChar(s[i]) {
		i++
	}
	name = s[1:i]
	if i >= len(s) {
		return "", "", 0, false, nil
	}
	if s[i] == '}' {
		return name, "", i + 1, true, nil
	}
	if !strings.HasPrefix(s[i:], ":matches(") {
		return "", "", 0, false, nil
	}
	i += len(":matches(")
	start := i
	depth := 1
	for i < len(s) && depth > 0 {
		if s[i] == '\\' && i+1 < len(s) {
			i += 2
			continue
		}
		if s[i] == '(' {
			depth++
		} else if s[i] == ')' {
			depth--
			if depth == 0 {
				break
			}
		}
		i++
	}
	if depth != 0 || i+1 >= len(s) || s[i+1] != '}' {
		return "", "", 0, false, fmt.Errorf("%s: capture %s constraint does not compile: unclosed matches(...)", s, name)
	}
	return name, s[start:i], i + 2, true, nil
}

func globOperator(rest string) (re string, n int, ok bool) {
	switch {
	case strings.HasPrefix(rest, "**/"):
		return `(?:.*/)?`, 3, true
	case rest == "/**":
		return `(?:/.*)?`, 3, true
	case strings.HasPrefix(rest, "**"):
		return `.*`, 2, true
	case rest[0] == '*':
		return segment + `*`, 1, true
	case rest[0] == '?':
		return segment, 1, true
	}
	return "", 0, false
}

func Parse(source string) (*Template, error) {
	t := &Template{Source: source, exact: true}
	var match, lang strings.Builder
	seen := map[string]bool{}
	opCount := 0
	var firstOp string
	firstPos := 0
	var secondOp string
	secondPos := 0
	for i := 0; i < len(source); {
		rest := source[i:]
		if strings.HasPrefix(rest, "${") {
			return nil, fmt.Errorf("%s: a scope pattern cannot reference ${...}", source)
		}
		if re, n, ok := globOperator(rest); ok {
			opCount++
			if opCount == 1 {
				firstOp = rest[:n]
				firstPos = i
			} else if opCount == 2 {
				secondOp = rest[:n]
				secondPos = i
			}
			match.WriteString(re)
			lang.WriteString(re)
			i += n
			continue
		}
		switch {
		case rest[0] == '{':
			name, constraint, consumed, ok, err := parseCapture(rest)
			if err != nil {
				return nil, err
			}
			if !ok {
				match.WriteString(regexp.QuoteMeta(rest[:1]))
				lang.WriteString(regexp.QuoteMeta(rest[:1]))
				i++
				continue
			}
			if constraint != "" {
				re, err := regexp.Compile(constraint)
				if err != nil {
					return nil, fmt.Errorf("%s: constraint on %s does not compile: %v", source, name, err)
				}
				if t.constraints == nil {
					t.constraints = map[string]*regexp.Regexp{}
				}
				t.constraints[name] = re
				t.exact = false
			}
			if seen[name] {
				t.exact = false
			}
			seen[name] = true
			match.WriteString(`(` + captureValue + `)`)
			lang.WriteString(captureValue)
			t.groups = append(t.groups, name)
			i += consumed
		default:
			match.WriteString(regexp.QuoteMeta(rest[:1]))
			lang.WriteString(regexp.QuoteMeta(rest[:1]))
			i++
		}
	}
	t.matchSource = `(?s)^` + match.String() + `$`
	t.language = lang.String()
	if len(t.groups) == 0 {
		switch {
		case opCount == 0:
			t.kind = matchLiteral
		case opCount == 1 && firstOp == "/**" && firstPos+3 == len(source):
			t.kind = matchDirTree
			t.prefix = source[:firstPos]
		case opCount == 1 && firstOp == "**":
			t.kind = matchPrefixSuffix
			t.prefix = source[:firstPos]
			t.suffix = source[firstPos+2:]
		case opCount == 1 && firstOp == "*":
			t.kind = matchSingleStar
			t.prefix = source[:firstPos]
			t.suffix = source[firstPos+1:]
		case opCount == 2 && firstOp == "**/" && secondOp == "*" && secondPos == firstPos+3:
			t.kind = matchPrefixSuffix
			t.prefix = source[:firstPos]
			t.suffix = source[secondPos+1:]
		}
	}
	return t, nil
}

func (t *Template) matcher() *regexp.Regexp {
	if t.re == nil {
		t.re = regexp.MustCompile(t.matchSource)
	}
	return t.re
}

func (t *Template) Matches(p string) bool {
	switch t.kind {
	case matchLiteral:
		return p == t.Source
	case matchDirTree:
		return p == t.prefix || (len(p) > len(t.prefix) && p[len(t.prefix)] == '/' && strings.HasPrefix(p, t.prefix))
	case matchPrefixSuffix:
		return len(p) >= len(t.prefix)+len(t.suffix) && strings.HasPrefix(p, t.prefix) && strings.HasSuffix(p, t.suffix)
	case matchSingleStar:
		return len(p) >= len(t.prefix)+len(t.suffix) && strings.HasPrefix(p, t.prefix) && strings.HasSuffix(p, t.suffix) && strings.IndexByte(p[len(t.prefix):len(p)-len(t.suffix)], '/') < 0
	case matchRegex:
	}
	if len(t.groups) == 0 {
		return t.matcher().MatchString(p)
	}
	_, ok := t.Match(p)
	return ok
}

func (t *Template) Match(p string) (map[string]string, bool) {
	if len(t.groups) == 0 {
		if !t.Matches(p) {
			return nil, false
		}
		return nil, true
	}
	m := t.matcher().FindStringSubmatch(p)
	if m == nil {
		return nil, false
	}
	captures := make(map[string]string, len(t.groups))
	for i, name := range t.groups {
		v := m[i+1]
		if prior, ok := captures[name]; ok && prior != v {
			return nil, false
		}
		if re, ok := t.constraints[name]; ok && !re.MatchString(v) {
			return nil, false
		}
		captures[name] = v
	}
	return captures, true
}

func (t *Template) Captures() []string {
	var out []string
	for _, g := range t.groups {
		if !slices.Contains(out, g) {
			out = append(out, g)
		}
	}
	return out
}

func (t *Template) Exact() bool {
	return t.exact
}

func (t *Template) Language() string {
	return t.language
}

var refPattern = regexp.MustCompile(`\$\{([a-zA-Z][a-zA-Z0-9_]*)(?::([a-zA-Z]+))?\}`)

func toPascalCase(s string) string {
	var out strings.Builder
	upper := true
	for _, r := range s {
		if r == '-' || r == '_' {
			upper = true
			continue
		}
		if upper {
			out.WriteRune(unicode.ToUpper(r))
			upper = false
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

func TargetCaptures(target string) ([]string, error) {
	var out []string
	last := 0
	for _, loc := range refPattern.FindAllStringSubmatchIndex(target, -1) {
		if idx := strings.Index(target[last:loc[0]], "${"); idx >= 0 {
			return nil, fmt.Errorf("%s: malformed capture reference", target)
		}
		name := target[loc[2]:loc[3]]
		if loc[4] >= 0 {
			mod := target[loc[4]:loc[5]]
			if mod != "pascal" {
				return nil, fmt.Errorf("%s: unknown modifier %q on ${%s}", target, mod, name)
			}
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
		last = loc[1]
	}
	if strings.Contains(target[last:], "${") {
		return nil, fmt.Errorf("%s: malformed capture reference", target)
	}
	return out, nil
}

func Expand(target string, captures map[string]string) (string, error) {
	if _, err := TargetCaptures(target); err != nil {
		return "", err
	}
	var missing string
	out := refPattern.ReplaceAllStringFunc(target, func(ref string) string {
		m := refPattern.FindStringSubmatch(ref)
		name, mod := m[1], m[2]
		v, ok := captures[name]
		if !ok {
			missing = name
			return ""
		}
		if mod == "pascal" {
			return toPascalCase(v)
		}
		return v
	})
	if missing != "" {
		return "", fmt.Errorf("%s: ${%s} is bound by no capture", target, missing)
	}
	return out, nil
}

func TargetLanguage(target string, markers map[string]string) (string, bool, error) {
	if _, err := TargetCaptures(target); err != nil {
		return "", false, err
	}
	var lang strings.Builder
	exact := true
	seen := map[string]bool{}
	for i := 0; i < len(target); {
		rest := target[i:]
		switch {
		case strings.HasPrefix(rest, "${"):
			loc := refPattern.FindStringSubmatchIndex(rest)
			name := rest[loc[2]:loc[3]]
			pascal := loc[4] >= 0 && rest[loc[4]:loc[5]] == "pascal"
			if pascal {
				exact = false
			}
			if seen[name] {
				exact = false
			}
			seen[name] = true
			if marker, ok := markers[name]; ok && !pascal {
				lang.WriteString(marker)
			} else {
				lang.WriteString(captureValue)
			}
			i += loc[1]
		default:
			lang.WriteString(regexp.QuoteMeta(rest[:1]))
			i++
		}
	}
	return lang.String(), exact, nil
}

func Compile(glob string) *regexp.Regexp {
	var out strings.Builder
	out.WriteString("(?s)^")
	for i := 0; i < len(glob); {
		if re, n, ok := globOperator(glob[i:]); ok {
			out.WriteString(re)
			i += n
			continue
		}
		out.WriteString(regexp.QuoteMeta(glob[i : i+1]))
		i++
	}
	out.WriteString("$")
	return regexp.MustCompile(out.String())
}

func Split(patterns []string) (positive, negative []*Template, err error) {
	for _, p := range patterns {
		raw, negated := strings.CutPrefix(p, "!")
		tmpl, perr := Parse(raw)
		switch {
		case perr != nil:
			err = cmp.Or(err, perr)
		case negated:
			negative = append(negative, tmpl)
		default:
			positive = append(positive, tmpl)
		}
	}
	return positive, negative, err
}

func AnyMatches(patterns []*Template, p string) bool {
	return slices.ContainsFunc(patterns, func(t *Template) bool { return t.Matches(p) })
}

func Governs(patterns, paths []string) bool {
	kept, removed, _ := Split(patterns)
	return slices.ContainsFunc(paths, func(p string) bool {
		return AnyMatches(kept, p) && !AnyMatches(removed, p)
	})
}

func HasNegation(patterns []string) bool {
	return slices.ContainsFunc(patterns, func(p string) bool { return strings.HasPrefix(p, "!") })
}

type Scope struct {
	Language   string
	Negated    bool
	Exact      bool
	patterns   []string
	positive   []*Template
	allLiteral bool
	compiled   bool
	machine    *text.Exact
}

func ParseScope(patterns []string) (*Scope, error) {
	positive, negative, err := Split(patterns)
	if err != nil {
		return nil, err
	}
	s := &Scope{patterns: patterns, positive: positive, Negated: len(negative) > 0, Exact: len(negative) == 0, allLiteral: true}
	var alts []string
	for _, t := range positive {
		alts = append(alts, t.language)
		s.Exact = s.Exact && t.exact
		s.allLiteral = s.allLiteral && t.kind == matchLiteral
	}
	s.Language = strings.Join(alts, "|")
	return s, nil
}

func (s *Scope) exactMachine() *text.Exact {
	if !s.compiled {
		s.compiled = true
		s.machine, _ = text.CompileExact(s.Language)
	}
	return s.machine
}

func (t *Template) sample() (string, bool) {
	switch t.kind {
	case matchLiteral:
		return t.Source, true
	case matchDirTree:
		return t.prefix, true
	case matchPrefixSuffix, matchSingleStar:
		return t.prefix + t.suffix, true
	case matchRegex:
	}
	return "", false
}

func (s *Scope) Contains(other *Scope) bool {
	if s == nil || other == nil || len(s.patterns) == 0 || len(other.patterns) == 0 || s.Negated || other.Negated {
		return false
	}
	if s == other || slices.Equal(s.patterns, other.patterns) {
		return true
	}
	if !other.Exact || s.Language == "" || other.Language == "" {
		return false
	}
	if s.allLiteral {
		for _, t := range s.positive {
			if !AnyMatches(other.positive, t.Source) {
				return false
			}
		}
		return true
	}
	for _, t := range s.positive {
		if sample, ok := t.sample(); ok && !AnyMatches(other.positive, sample) {
			return false
		}
	}
	return s.exactMachine().Subset(other.exactMachine())
}

func (s *Scope) Overlaps(other *Scope) bool {
	_, ok := s.Overlap(other)
	return ok
}

func (s *Scope) Overlap(other *Scope) (string, bool) {
	if s == nil || other == nil || len(s.patterns) == 0 || len(other.patterns) == 0 || s.Negated || other.Negated {
		return "", false
	}
	for _, t := range s.positive {
		if sample, ok := t.sample(); ok && t.Matches(sample) && AnyMatches(other.positive, sample) {
			return sample, true
		}
	}
	for _, t := range other.positive {
		if sample, ok := t.sample(); ok && t.Matches(sample) && AnyMatches(s.positive, sample) {
			return sample, true
		}
	}
	if !s.Exact || !other.Exact || s.Language == "" || other.Language == "" {
		return "", false
	}
	witness, meets, decided := s.exactMachine().Meets(other.exactMachine())
	return witness, meets && decided
}

func (s *Scope) Single() (string, bool) {
	if s == nil || s.Negated || !s.allLiteral || len(s.positive) != 1 {
		return "", false
	}
	return s.positive[0].Source, true
}

func Contains(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 || HasNegation(a) || HasNegation(b) {
		return false
	}
	if slices.Equal(a, b) {
		return true
	}
	sa, errA := ParseScope(a)
	sb, errB := ParseScope(b)
	if errA != nil || errB != nil {
		return false
	}
	return sa.Contains(sb)
}
