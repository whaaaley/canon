package main

import (
	"os"
	"runtime"
	"runtime/debug"

	"github.com/whaaaley/canon/src/cli"
)

const gcPercent = 25

const procs = 2

func main() {
	debug.SetGCPercent(gcPercent)
	runtime.GOMAXPROCS(procs)
	dir, err := os.Getwd()
	if err != nil {
		os.Stdout.WriteString("canon: " + err.Error() + "\n")
		os.Exit(2)
	}
	os.Exit(cli.Run(os.Args[1:], dir, os.Stdout))
}
