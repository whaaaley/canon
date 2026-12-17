package glob

type matchKind uint8

const (
	matchRegex matchKind = iota
	matchLiteral
	matchDirTree
	matchPrefixSuffix
	matchSingleStar
	matchSegments
)

type part struct {
	prefix string
	suffix string
	star   bool
}
