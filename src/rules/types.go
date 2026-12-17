package rules

type opShape uint8

const (
	singleShape opShape = iota
	numberShape
	listShape
)
