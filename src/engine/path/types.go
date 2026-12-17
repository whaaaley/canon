package path

type Kind string

const (
	KindAny  Kind = ""
	KindFile Kind = "file"
	KindDir  Kind = "dir"
)
