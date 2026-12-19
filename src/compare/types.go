package main

type checkKind string

const (
	forbid        checkKind = "forbid"
	forbidPattern checkKind = "forbidPattern"
	forbidCode    checkKind = "forbidCode"
	require       checkKind = "require"
)
