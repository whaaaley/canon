package code

type Verdict int

const (
	Escapes Verdict = iota
	Clashes
	Undecided
)

type hole int

const (
	none hole = iota
	one
	many
)

type outcome int

const (
	foundTree outcome = iota
	noTree
	limited
	refused
)

const (
	Limit    = "the search limit was reached"
	Repeated = "uses the same placeholder twice"
	NoParse  = "the example file the search built does not parse back"
)
