package files

import (
	"bufio"
	"bytes"
	"fmt"
	"regexp"
	"strings"
)

type gitRule struct {
	re      *regexp.Regexp
	negate  bool
	dirOnly bool
}

var slashFree = map[string]string{"punct": `!-.:-@\[-` + "`" + `{-~`, "graph": `!-.0-~`, "print": ` -.0-~`}

func bracket(glob string) (string, int) {
	var b strings.Builder
	i := 1
	negate := i < len(glob) && (glob[i] == '!' || glob[i] == '^')
	if negate {
		i++
	}
	for first := true; i < len(glob); first = false {
		c := glob[i]
		switch {
		case c == ']' && !first:
			if negate {
				return "[^/" + b.String() + "]", i + 1
			}
			return "[" + b.String() + "]", i + 1
		case c == '[' && strings.HasPrefix(glob[i:], "[:"):
			end := strings.Index(glob[i+2:], ":]")
			if end < 0 {
				return "", 0
			}
			name := glob[i+2 : i+2+end]
			if set, ok := slashFree[name]; ok && !negate {
				b.WriteString(set)
			} else {
				b.WriteString("[:" + name + ":]")
			}
			i += end + 4
			continue
		case c == '\\' && i+1 < len(glob):
			i++
			c = glob[i]
		}
		lo, hi := c, c
		if i+2 < len(glob) && glob[i+1] == '-' && glob[i+2] != ']' {
			hi = glob[i+2]
			i += 2
		}
		for _, r := range [][2]byte{{lo, min(hi, '.')}, {max(lo, '0'), hi}} {
			if negate {
				r = [2]byte{lo, hi}
			}
			if r[0] <= r[1] {
				b.WriteString(`\x` + fmt.Sprintf("%02x", r[0]) + `-\x` + fmt.Sprintf("%02x", r[1]))
			}
			if negate {
				break
			}
		}
		i++
	}
	return "", 0
}

type GitIgnore struct {
	rules []gitRule
}

func ParseGitIgnore(content []byte) *GitIgnore {
	g := &GitIgnore{}
	scanner := bufio.NewScanner(bytes.NewReader(content))
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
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
		if line == "" {
			continue
		}
		anchored := strings.Contains(line, "/")
		line = strings.TrimPrefix(line, "/")
		prefix := "^(?:.*/)?"
		if anchored {
			prefix = "^"
		}
		re, err := regexp.Compile(prefix + globRegexp(line) + "$")
		if err != nil {
			continue
		}
		r.re = re
		g.rules = append(g.rules, r)
	}
	return g
}

func (g *GitIgnore) Ignored(p string, isDir bool) bool {
	ignored := false
	for _, r := range g.rules {
		if r.dirOnly && !isDir {
			continue
		}
		if r.re.MatchString(p) {
			ignored = !r.negate
		}
	}
	return ignored
}

func trimTrailingSpaces(line string) string {
	for strings.HasSuffix(line, " ") && !strings.HasSuffix(line, `\ `) {
		line = line[:len(line)-1]
	}
	return strings.ReplaceAll(line, `\ `, " ")
}

func globRegexp(glob string) string {
	var b strings.Builder
	for i := 0; i < len(glob); i++ {
		c := glob[i]
		switch {
		case strings.HasPrefix(glob[i:], "**/"):
			b.WriteString("(?:.*/)?")
			i += 2
		case strings.HasPrefix(glob[i:], "/**") && i+3 == len(glob):
			b.WriteString("/.*")
			i += 2
		case c == '*':
			b.WriteString("[^/]*")
		case c == '?':
			b.WriteString("[^/]")
		case c == '[':
			class, n := bracket(glob[i:])
			if n == 0 {
				b.WriteString(`\[`)
				continue
			}
			b.WriteString(class)
			i += n - 1
		case c == '\\' && i+1 < len(glob):
			i++
			b.WriteString(regexp.QuoteMeta(glob[i : i+1]))
		default:
			b.WriteString(regexp.QuoteMeta(glob[i : i+1]))
		}
	}
	return b.String()
}
