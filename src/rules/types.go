package rules

type opShape uint8

const (
	singleShape opShape = iota
	numberShape
	listShape
)

type Relation string

const (
	RelationEqual  Relation = "equal"
	RelationSubset Relation = "subset"
)
