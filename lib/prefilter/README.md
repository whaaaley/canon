# prefilter

Wraps a Go regexp with the literal texts any match must hold, so text lacking them is rejected without running the regexp.

It leaves out regexp syntax of its own: it compiles Go's, and matches exactly what Go's would.
