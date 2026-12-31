package main

import "golang.org/x/sys/unix"

func steadyPages() error {
	return unix.Prctl(unix.PR_SET_THP_DISABLE, 1, 0, 0, 0)
}
