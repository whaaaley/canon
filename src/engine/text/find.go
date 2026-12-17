package text

import (
	"bytes"
	"regexp"
	"regexp/syntax"
	"slices"
	"unicode/utf8"
)

type Finder struct {
	re        *regexp.Regexp
	captures  int
	prefix    []byte
	need      []byte
	pattern   string
	multiline bool
}

func CompileFinder(pattern string) (*Finder, error) {
	parsed, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return nil, err
	}
	f := &Finder{captures: parsed.MaxCap()}
	parsed = parsed.Simplify()
	if !usesText(parsed) {
		if prefix, ok := linePrefix(parsed); ok {
			f.prefix = []byte(prefix)
			f.pattern, f.multiline = pattern, holdsNewline(parsed)
			f.re, err = regexp.Compile(`\A(?:` + pattern + `)`)
			return f, err
		}
		if need, fold := needed(parsed); need != "" && !fold && !holdsNewline(parsed) {
			f.need = []byte(need)
		}
	}
	f.re, err = regexp.Compile(pattern)
	return f, err
}

func MustCompileFinder(pattern string) *Finder {
	f, err := CompileFinder(pattern)
	if err != nil {
		panic(err)
	}
	return f
}

func (f *Finder) Captures() int { return f.captures }

func (f *Finder) FindAllSubmatchIndex(b []byte, n int) [][]int {
	switch {
	case f.prefix != nil:
		return f.atLineStarts(b, n)
	case f.need != nil:
		return f.onLines(b, n)
	}
	return f.re.FindAllSubmatchIndex(b, n)
}

func (f *Finder) atLineStarts(b []byte, n int) [][]int {
	var out [][]int
	for pos := 0; n < 0 || len(out) < n; {
		k := bytes.Index(b[pos:], f.prefix)
		if k < 0 {
			break
		}
		at := pos + k
		pos = at + 1
		if at > 0 && b[at-1] != '\n' {
			continue
		}
		m := f.re.FindSubmatchIndex(b[at:])
		if m == nil && f.multiline {
			return append(out, f.rest(b, at, n-len(out))...)
		}
		if m == nil {
			continue
		}
		pos = at + m[1]
		out = append(out, shift(m, at))
	}
	return out
}

func (f *Finder) rest(b []byte, at, n int) [][]int {
	ms := regexp.MustCompile(f.pattern).FindAllSubmatchIndex(b[at:], n)
	for _, m := range ms {
		shift(m, at)
	}
	return ms
}

func (f *Finder) onLines(b []byte, n int) [][]int {
	var out [][]int
	for pos := 0; pos <= len(b) && (n < 0 || len(out) < n); {
		k := bytes.Index(b[pos:], f.need)
		if k < 0 {
			break
		}
		start := pos + bytes.LastIndexByte(b[pos:pos+k], '\n') + 1
		end := len(b)
		if e := bytes.IndexByte(b[pos+k:], '\n'); e >= 0 {
			end = pos + k + e
		}
		limit := -1
		if n >= 0 {
			limit = n - len(out)
		}
		for _, m := range f.re.FindAllSubmatchIndex(b[start:end], limit) {
			out = append(out, shift(m, start))
		}
		pos = end + 1
	}
	return out
}

func shift(m []int, by int) []int {
	for i, v := range m {
		if v >= 0 {
			m[i] = v + by
		}
	}
	return m
}

func linePrefix(re *syntax.Regexp) (string, bool) {
	if re.Op != syntax.OpConcat || len(re.Sub) < 2 || re.Sub[0].Op != syntax.OpBeginLine {
		return "", false
	}
	next := re.Sub[1]
	for next.Op == syntax.OpCapture {
		next = next.Sub[0]
	}
	if next.Op != syntax.OpLiteral || next.Flags&syntax.FoldCase != 0 || slices.Contains(next.Rune, utf8.RuneError) {
		return "", false
	}
	return string(next.Rune), true
}

func usesText(re *syntax.Regexp) bool {
	if re.Op == syntax.OpBeginText || re.Op == syntax.OpEndText {
		return true
	}
	return slices.ContainsFunc(re.Sub, usesText)
}

func holdsNewline(re *syntax.Regexp) bool {
	switch re.Op {
	case syntax.OpAnyChar:
		return true
	case syntax.OpLiteral:
		return slices.Contains(re.Rune, '\n')
	case syntax.OpCharClass:
		for i := 0; i+1 < len(re.Rune); i += 2 {
			if re.Rune[i] <= '\n' && '\n' <= re.Rune[i+1] {
				return true
			}
		}
		return false
	}
	return slices.ContainsFunc(re.Sub, holdsNewline)
}
