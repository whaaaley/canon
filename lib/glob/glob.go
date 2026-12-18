package glob

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
)

const (
	segment      = `[^/]`
	captureValue = `[a-zA-Z0-9_-]+`
)

type Pattern struct {
	Source      string
	matchSource string
	re          atomic.Pointer[regexp.Regexp]
	kind        matchKind
	prefix      string
	suffix      string
	segments    []part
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
		return "", "", 0, false, fmt.Errorf("capture %s constraint does not compile: unclosed matches(...)", name)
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

func Parse(source string) (*Pattern, error) {
	t := &Pattern{Source: source, exact: true}
	var match, lang strings.Builder
	seen := map[string]bool{}
	opCount := 0
	var firstOp string
	firstPos := 0
	var secondOp string
	secondPos := 0
	for i := 0; i < len(source); {
		rest := source[i:]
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
				return nil, fmt.Errorf("%s: %w", source, err)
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
		default:
			t.segments = splitStars(source)
			if t.segments != nil {
				t.kind = matchSegments
			}
		}
	}
	return t, nil
}

func (t *Pattern) matcher() *regexp.Regexp {
	if re := t.re.Load(); re != nil {
		return re
	}
	t.re.CompareAndSwap(nil, regexp.MustCompile(t.matchSource))
	return t.re.Load()
}

func (t *Pattern) Matches(p string) bool {
	switch t.kind {
	case matchLiteral:
		return p == t.Source
	case matchDirTree:
		return p == t.prefix || (len(p) > len(t.prefix) && p[len(t.prefix)] == '/' && strings.HasPrefix(p, t.prefix))
	case matchPrefixSuffix:
		return len(p) >= len(t.prefix)+len(t.suffix) && strings.HasPrefix(p, t.prefix) && strings.HasSuffix(p, t.suffix)
	case matchSingleStar:
		return len(p) >= len(t.prefix)+len(t.suffix) && strings.HasPrefix(p, t.prefix) && strings.HasSuffix(p, t.suffix) && strings.IndexByte(p[len(t.prefix):len(p)-len(t.suffix)], '/') < 0
	case matchSegments:
		return matchEach(t.segments, p)
	case matchRegex:
	}
	if len(t.groups) == 0 {
		return t.matcher().MatchString(p)
	}
	_, ok := t.Match(p)
	return ok
}

func (t *Pattern) Match(p string) (map[string]string, bool) {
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

func (t *Pattern) Captures() []string {
	var out []string
	for _, g := range t.groups {
		if !slices.Contains(out, g) {
			out = append(out, g)
		}
	}
	return out
}

func (t *Pattern) Exact() bool {
	return t.exact
}

func (t *Pattern) Literal() bool {
	return t.kind == matchLiteral
}

func (t *Pattern) Language() string {
	return t.language
}

func (t *Pattern) Sample() (string, bool) {
	switch t.kind {
	case matchLiteral:
		return t.Source, true
	case matchDirTree:
		return t.prefix, true
	case matchPrefixSuffix, matchSingleStar:
		return t.prefix + t.suffix, true
	case matchSegments:
		parts := make([]string, len(t.segments))
		for i, s := range t.segments {
			parts[i] = s.prefix + s.suffix
		}
		return strings.Join(parts, "/"), true
	case matchRegex:
	}
	return "", false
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

func splitStars(source string) []part {
	if strings.Contains(source, "?") || strings.Contains(source, "**") {
		return nil
	}
	var out []part
	for name := range strings.SplitSeq(source, "/") {
		prefix, suffix, star := strings.Cut(name, "*")
		if strings.Contains(suffix, "*") {
			return nil
		}
		out = append(out, part{prefix, suffix, star})
	}
	return out
}

func matchEach(segments []part, p string) bool {
	for i, seg := range segments {
		name := p
		if i < len(segments)-1 {
			slash := strings.IndexByte(p, '/')
			if slash < 0 {
				return false
			}
			name, p = p[:slash], p[slash+1:]
		} else if strings.IndexByte(p, '/') >= 0 {
			return false
		}
		if !seg.matches(name) {
			return false
		}
	}
	return true
}

func (s part) matches(name string) bool {
	if !s.star {
		return name == s.prefix
	}
	return len(name) >= len(s.prefix)+len(s.suffix) && strings.HasPrefix(name, s.prefix) && strings.HasSuffix(name, s.suffix)
}
