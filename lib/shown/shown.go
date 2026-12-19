package shown

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

func Path(p string) string {
	if !utf8.ValidString(p) || strings.IndexFunc(p, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return strconv.Quote(p)
	}
	return p
}

func Paths(paths []string) string {
	shown := make([]string, len(paths))
	for i, p := range paths {
		shown[i] = Path(p)
	}
	return strings.Join(shown, ", ")
}
