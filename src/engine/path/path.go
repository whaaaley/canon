package path

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/whaaaley/canon/lib/glob"
	"github.com/whaaaley/canon/src/engine/text"
)

const captureValue = `[a-zA-Z0-9_-]+`

type Template = glob.Pattern

func Parse(source string) (*Template, error) {
	if strings.Contains(source, "${") {
		return nil, fmt.Errorf("%s: a scope pattern cannot reference ${...}", source)
	}
	return glob.Parse(source)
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

func MustSplit(patterns []string) (positive, negative []*Template) {
	positive, negative, err := Split(patterns)
	if err != nil {
		panic("path: a rule was loaded with a broken path: " + err.Error())
	}
	return positive, negative
}

func AnyMatches(patterns []*Template, p string) bool {
	return slices.ContainsFunc(patterns, func(t *Template) bool { return t.Matches(p) })
}

func Governs(patterns, paths []string) bool {
	kept, removed := MustSplit(patterns)
	return slices.ContainsFunc(paths, func(p string) bool {
		return AnyMatches(kept, p) && !AnyMatches(removed, p)
	})
}

func HasNegation(patterns []string) bool {
	return slices.ContainsFunc(patterns, func(p string) bool { return strings.HasPrefix(p, "!") })
}

type Scope struct {
	Language   string
	Exact      bool
	patterns   []string
	positive   []*Template
	negative   *Scope
	allLiteral bool
	compiled   bool
	machine    *text.Exact
}

func ParseScope(patterns []string) (*Scope, error) {
	positive, negative, err := Split(patterns)
	if err != nil {
		return nil, err
	}
	s := scopeOf(positive)
	if len(negative) > 0 {
		s.negative = scopeOf(negative)
	}
	return s, nil
}

func scopeOf(positive []*Template) *Scope {
	s := &Scope{positive: positive, Exact: true, allLiteral: true}
	var alts []string
	for _, t := range positive {
		alts = append(alts, t.Language())
		s.patterns = append(s.patterns, t.Source)
		s.Exact = s.Exact && t.Exact()
		s.allLiteral = s.allLiteral && t.Literal()
	}
	s.Language = strings.Join(alts, "|")
	return s
}

func (s *Scope) keeps(p string) bool {
	return s.negative == nil || !AnyMatches(s.negative.positive, p)
}

func (s *Scope) Inhabited() bool {
	if s.negative == nil || slices.ContainsFunc(s.positive, func(t *Template) bool {
		sample, ok := t.Sample()
		return ok && t.Matches(sample) && s.keeps(sample)
	}) {
		return true
	}
	if !s.Exact || s.Language == "" {
		return false
	}
	verdict, _ := text.SubsetWitness(s.Language, s.negative.Language)
	return verdict == text.Escapes
}

func (s *Scope) exactMachine() *text.Exact {
	if !s.compiled {
		s.compiled = true
		if machine, err := text.CompileExact(s.Language); err == nil {
			s.machine = machine
		}
	}
	return s.machine
}

func (s *Scope) Contains(other *Scope) bool {
	if !s.within(other) {
		return false
	}
	if !s.Inhabited() {
		return false
	}
	return other.negative == nil || !slices.ContainsFunc(other.negative.positive, func(t *Template) bool {
		excluded := scopeOf([]*Template{t})
		if excluded.within(s.negative) {
			return false
		}
		_, meets, decided := scopeOf(s.positive).Decide(excluded)
		return meets || !decided
	})
}

func (s *Scope) Spares(language string) bool {
	if s.negative == nil {
		return false
	}
	target, err := text.CompileExact(language)
	if err != nil {
		return true
	}
	_, meets, decided := target.Meets(s.negative.exactMachine())
	return meets || !decided
}

func (s *Scope) within(other *Scope) bool {
	if s == nil || other == nil || len(s.patterns) == 0 || len(other.patterns) == 0 {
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
		if sample, ok := t.Sample(); ok && !AnyMatches(other.positive, sample) {
			return false
		}
	}
	if slices.ContainsFunc(s.positive, func(t *Template) bool { return apart(t, other.positive) }) {
		return false
	}
	return s.exactMachine().Subset(other.exactMachine())
}

func apart(t *Template, others []*Template) bool {
	head, tail := literalEnds(t.Source)
	return !slices.ContainsFunc(others, func(other *Template) bool {
		otherHead, otherTail := literalEnds(other.Source)
		return (strings.HasPrefix(head, otherHead) || strings.HasPrefix(otherHead, head)) &&
			(strings.HasSuffix(tail, otherTail) || strings.HasSuffix(otherTail, tail))
	})
}

func literalEnds(source string) (head, tail string) {
	first := strings.IndexAny(source, "*?{")
	if first < 0 {
		return source, source
	}
	last := strings.LastIndexAny(source, "*?}") + 1
	tail = source[last:]
	if strings.HasSuffix(source[:last], "**") {
		tail = strings.TrimPrefix(tail, "/")
	}
	return source[:first], tail
}

func (s *Scope) Overlap(other *Scope) (string, bool) {
	shared, overlaps, _ := s.Decide(other)
	return shared, overlaps
}

func (s *Scope) Decide(other *Scope) (string, bool, bool) {
	if s == nil || other == nil || len(s.patterns) == 0 || len(other.patterns) == 0 {
		return "", false, true
	}
	shared := func(p string) bool { return s.keeps(p) && other.keeps(p) }
	for _, t := range s.positive {
		if sample, ok := t.Sample(); ok && t.Matches(sample) && AnyMatches(other.positive, sample) && shared(sample) {
			return sample, true, true
		}
	}
	for _, t := range other.positive {
		if sample, ok := t.Sample(); ok && t.Matches(sample) && AnyMatches(s.positive, sample) && shared(sample) {
			return sample, true, true
		}
	}
	if !s.Exact || !other.Exact || s.Language == "" || other.Language == "" {
		return "", false, false
	}
	if !slices.ContainsFunc(s.positive, func(t *Template) bool { return !apart(t, other.positive) }) {
		return "", false, true
	}
	witness, meets, decided := s.exactMachine().Meets(other.exactMachine())
	if meets && decided && !shared(witness) {
		return "", false, false
	}
	return witness, meets && decided, decided
}

func (s *Scope) Single() (string, bool) {
	if s == nil || !s.allLiteral || len(s.positive) != 1 || !s.keeps(s.positive[0].Source) {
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
