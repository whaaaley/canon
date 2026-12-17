package text

type Verdict int

const (
	Escapes Verdict = iota
	Clashes
	Undecided
)

// Op is a claim's operator: a required claim (Contains, Matches) or its forbidden form.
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
