package glob

import "strings"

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
