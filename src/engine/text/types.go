package text

type Verdict int

const (
	Escapes Verdict = iota
	Clashes
	Undecided
	Uncompared
)

type goal int

const (
	escape goal = iota
	meet
)

type Op string

const (
	Contains    Op = "contains"
	NotContains Op = "not contains"
	Matches     Op = "matches"
	NotMatches  Op = "not matches"
)

func (op Op) literal() bool {
	return op == Contains || op == NotContains
}
