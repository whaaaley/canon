package files

import (
	"bytes"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

type gitRule struct {
	re      *regexp.Regexp
	negate  bool
	dirOnly bool
}

const nothing = `[^\x00-\x{10FFFF}]`

var named = map[string]string{
	"alnum": "[:alnum:]", "alpha": "[:alpha:]", "blank": "[:blank:]", "cntrl": "[:cntrl:]", "digit": "[:digit:]", "lower": "[:lower:]",
	"space": `\t\n\r `, "upper": "[:upper:]", "xdigit": "[:xdigit:]", "punct": "!-.:-@\\[-`{-~", "graph": "!-.0-~", "print": " -.0-~",
}

func hexByte(b *strings.Builder, c byte) {
	const digits = "0123456789abcdef"
	b.WriteString(`\x`)
	b.WriteByte(digits[c>>4])
	b.WriteByte(digits[c&15])
}

func bracket(glob string) (string, int) {
	var b strings.Builder
	i := 1
	closing := -1
	negate := i < len(glob) && (glob[i] == '!' || glob[i] == '^')
	if negate {
		i++
	}
	member := func() byte {
		if glob[i] == '\\' && i+1 < len(glob) {
			i++
		}
		i++
		return glob[i-1]
	}
	for first := true; i < len(glob); first = false {
		if glob[i] == ']' && !first {
			switch {
			case negate:
				return "[^/" + b.String() + "]", i + 1
			case b.Len() == 0:
				return nothing, i + 1
			}
			return "[" + b.String() + "]", i + 1
		}
		if strings.HasPrefix(glob[i:], "[:") {
			if closing < i+2 {
				closing = len(glob)
				if end := strings.IndexByte(glob[i+2:], ']'); end >= 0 {
					closing = i + 2 + end
				}
			}
			if closing < len(glob) && closing > i+2 && glob[closing-1] == ':' {
				set, ok := named[glob[i+2:closing-1]]
				if !ok {
					return nothing, len(glob)
				}
				b.WriteString(set)
				i = closing + 1
				continue
			}
		}
		lo := member()
		hi := lo
		if i+1 < len(glob) && glob[i] == '-' && glob[i+1] != ']' {
			i++
			hi = member()
		}
		if lo > hi {
			hi = lo
		}
		if !negate && lo <= '/' && '/' <= hi {
			if lo <= '.' {
				hexByte(&b, lo)
				b.WriteByte('-')
				hexByte(&b, '.')
			}
			lo = '0'
		}
		if lo <= hi {
			hexByte(&b, lo)
			b.WriteByte('-')
			hexByte(&b, hi)
		}
	}
	return "", 0
}

type GitIgnore struct {
	rules    []gitRule
	bytewise bool
}

func ParseGitIgnore(content []byte) *GitIgnore {
	return new(GitIgnore).Parse(content)
}

func (g *GitIgnore) Parse(content []byte) *GitIgnore {
	for raw := range bytes.SplitSeq(bytes.TrimPrefix(content, []byte("\ufeff")), []byte("\n")) {
		line := string(bytes.TrimSuffix(bytes.TrimSuffix(raw, []byte("\r")), []byte("\r")))
		line = trimTrailingSpaces(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var r gitRule
		switch {
		case strings.HasPrefix(line, "!"):
			r.negate, line = true, line[1:]
		case strings.HasPrefix(line, `\!`), strings.HasPrefix(line, `\#`):
			line = line[1:]
		}
		if strings.HasSuffix(line, "/") {
			r.dirOnly, line = true, strings.TrimRight(line, "/")
		}
		if line == "" || endsEscaping(line) {
			continue
		}
		anchored := strings.Contains(line, "/")
		line = strings.TrimPrefix(line, "/")
		prefix := "^(?:.*/)?"
		if anchored {
			prefix = "^"
		}
		re, err := regexp.Compile(prefix + globRegexp(line, anchored) + "$")
		if err != nil {
			continue
		}
		r.re = re
		g.rules = append(g.rules, r)
		g.bytewise = g.bytewise || strings.ContainsAny(line, "?[") || strings.ContainsFunc(line, nonASCII)
	}
	return g
}

var bytewise = sync.Pool{New: func() any { return new([]byte) }}

func nonASCII(r rune) bool { return r >= utf8.RuneSelf }

func (g *GitIgnore) Ignored(p string, isDir bool) bool {
	var path *[]byte
	if g.bytewise && strings.ContainsFunc(p, nonASCII) {
		path = bytewise.Get().(*[]byte)
		defer bytewise.Put(path)
		*path = (*path)[:0]
		for i := range len(p) {
			*path = utf8.AppendRune(*path, rune(p[i]))
		}
	}
	ignored := false
	for _, r := range g.rules {
		if r.dirOnly && !isDir {
			continue
		}
		if path == nil && r.re.MatchString(p) || path != nil && r.re.Match(*path) {
			ignored = !r.negate
		}
	}
	return ignored
}

func trimTrailingSpaces(line string) string {
	for strings.HasSuffix(line, " ") && !endsEscaping(line[:len(line)-1]) {
		line = line[:len(line)-1]
	}
	return line
}

func endsEscaping(line string) bool {
	return (len(line)-len(strings.TrimRight(line, `\`)))%2 == 1
}

func globRegexp(glob string, anchored bool) string {
	var b strings.Builder
	unclosed := false
	literal := -1
	if anchored {
		literal = strings.IndexAny(glob, `*?[\`)
	}
	for i := 0; i < len(glob); i++ {
		c := glob[i]
		switch {
		case c == '*':
			run := len(glob[i:]) - len(strings.TrimLeft(glob[i:], "*"))
			rest := glob[i+run:]
			spans := run > 1 && (i == 0 || glob[i-1] == '/' || i == literal)
			switch {
			case spans && strings.HasPrefix(rest, "/"):
				b.WriteString("(?:.*/)?")
				run++
			case spans && (rest == "" || strings.HasPrefix(rest, `\/`)):
				b.WriteString(".*")
			default:
				b.WriteString("[^/]*")
			}
			i += run - 1
		case c == '?':
			b.WriteString("[^/]")
		case c == '[' && !unclosed:
			class, n := bracket(glob[i:])
			if n == 0 {
				unclosed = true
				b.WriteString(`\[`)
				continue
			}
			b.WriteString(class)
			i += n - 1
		case c == '\\':
			i++
			fallthrough
		default:
			if glob[i] < utf8.RuneSelf {
				b.WriteString(regexp.QuoteMeta(glob[i : i+1]))
			} else {
				hexByte(&b, glob[i])
			}
		}
	}
	return b.String()
}
