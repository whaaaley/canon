package path

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/whaaaley/decide/src/engine/text"
)

const (
	segment      = `[^/]`
	captureValue = `[a-zA-Z0-9_-]+`
)

// Template is a parsed path pattern that can match paths and bind captures.
type Template struct {
	Source      string
	re          *regexp.Regexp
	groups      []string
	constraints map[string]*regexp.Regexp
	language    string
	exact       bool
}

var identStart = func(b byte) bool {
	return ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z')
}

var identChar = func(b byte) bool {
	return identStart(b) || ('0' <= b && b <= '9') || b == '_'
}

// parses `{name}` or `{name:matches(re)}` starting at s[0] == '{'. Returns name, constraint, total consumed length, and error.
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

// globOperator returns the regular expression for the glob operator opening rest and its length, or ok false when rest opens with none.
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

// Parse parses a scope pattern holding *, ?, **, {name}, or {name:matches(re)}.
func Parse(source string) (*Template, error) {
	t := &Template{Source: source, constraints: map[string]*regexp.Regexp{}, exact: true}
	var match, lang strings.Builder
	seen := map[string]bool{}
	for i := 0; i < len(source); {
		rest := source[i:]
		if strings.HasPrefix(rest, "${") {
			return nil, fmt.Errorf("%s: a scope pattern cannot reference ${...}", source)
		}
		if re, n, ok := globOperator(rest); ok {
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
	re, err := regexp.Compile(`(?s)^` + match.String() + `$`)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", source, err)
	}
	t.re = re
	t.language = lang.String()
	return t, nil
}

// Match matches a path against the template and returns any bound captures.
func (t *Template) Match(p string) (map[string]string, bool) {
	m := t.re.FindStringSubmatch(p)
	if m == nil {
		return nil, false
	}
	captures := map[string]string{}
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

// Captures returns the unique capture names bound by the template.
func (t *Template) Captures() []string {
	var out []string
	for _, g := range t.groups {
		if !slices.Contains(out, g) {
			out = append(out, g)
		}
	}
	return out
}

// Exact reports whether the template's language matches its real paths exactly.
func (t *Template) Exact() bool {
	return t.exact
}

// Language returns the regular expression of every path the template can match.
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

// TargetCaptures validates target references and returns the unique capture names it references.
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

// Expand replaces ${name} and ${name:pascal} references in target with bound capture values.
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

// TargetLanguage returns the regular expression of every path target can name, and whether it is exact.
func TargetLanguage(target string) (string, bool, error) {
	return TargetLanguageWith(target, nil)
}

// TargetLanguageWith builds a target regular expression, replacing plain captures present in markers with their marker regex.
func TargetLanguageWith(target string, markers map[string]string) (string, bool, error) {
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
			if re, n, ok := globOperator(rest); ok {
				lang.WriteString(re)
				i += n
				continue
			}
			lang.WriteString(regexp.QuoteMeta(rest[:1]))
			i++
		}
	}
	return lang.String(), exact, nil
}

// ScopeLanguage returns the union regular expression for a rule's positive patterns, whether any ! negation exists, and whether it is exact.
func ScopeLanguage(patterns []string) (lang string, hasNegation bool, exact bool, err error) {
	var alts []string
	exact = true
	for _, p := range patterns {
		raw, negated := strings.CutPrefix(p, "!")
		tmpl, err := Parse(raw)
		if err != nil {
			return "", false, false, err
		}
		if negated {
			hasNegation = true
			exact = false
			continue
		}
		alts = append(alts, tmpl.Language())
		if !tmpl.Exact() {
			exact = false
		}
	}
	return strings.Join(alts, "|"), hasNegation, exact, nil
}

// Compile compiles a glob into a pattern a slash-separated path matches, where * stays within one segment and ** crosses any number.
func Compile(glob string) *regexp.Regexp {
	if tmpl, err := Parse(glob); err == nil {
		return tmpl.re
	}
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

// Governs reports whether any path is matched by a pattern without a leading ! and by none with one.
func Governs(patterns, paths []string) bool {
	var kept, removed []*Template
	for _, pattern := range patterns {
		raw, negated := strings.CutPrefix(pattern, "!")
		tmpl, err := Parse(raw)
		if err != nil {
			continue
		}
		if negated {
			removed = append(removed, tmpl)
			continue
		}
		kept = append(kept, tmpl)
	}
	matches := func(templates []*Template, p string) bool {
		for _, tmpl := range templates {
			if _, ok := tmpl.Match(p); ok {
				return true
			}
		}
		return false
	}
	for _, p := range paths {
		if matches(kept, p) && !matches(removed, p) {
			return true
		}
	}
	return false
}

// HasNegation reports whether any pattern starts with !.
func HasNegation(patterns []string) bool {
	for _, p := range patterns {
		if strings.HasPrefix(p, "!") {
			return true
		}
	}
	return false
}

// Contains reports whether every path matched by a is also matched by b, returning false when either holds a ! negation.
func Contains(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 || HasNegation(a) || HasNegation(b) {
		return false
	}
	if slices.Equal(a, b) {
		return true
	}
	langA, _, _, errA := ScopeLanguage(a)
	langB, _, exactB, errB := ScopeLanguage(b)
	if errA != nil || errB != nil || !exactB || langA == "" || langB == "" {
		return false
	}
	return text.Subset(langA, langB)
}
