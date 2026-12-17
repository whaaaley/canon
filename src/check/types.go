package check

// syncSide names which end of a sync comparison a pattern reads, as problems print it.
type syncSide string

const (
	sideSource syncSide = "source"
	sideTarget syncSide = "target"
)
