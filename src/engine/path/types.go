package path

type Kind string

const (
	KindAny  Kind = ""
	KindFile Kind = "file"
	KindDir  Kind = "dir"
)

type matchKind uint8

const (
	matchRegex matchKind = iota
	matchLiteral
	matchDirTree
	matchPrefixSuffix
	matchSingleStar
)
