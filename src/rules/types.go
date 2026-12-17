package rules

// opShape is what a value rule's op compares against: one value of any type, one number, or a list.
type opShape uint8

const (
	singleShape opShape = iota
	numberShape
	listShape
)
