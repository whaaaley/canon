package path

// Kind limits a rule's paths to files or to folders; KindAny matches both.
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
