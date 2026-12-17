package main

import "golang.org/x/sys/unix"

func steadyPages() {
	must(unix.Prctl(unix.PR_SET_THP_DISABLE, 1, 0, 0, 0))
}
