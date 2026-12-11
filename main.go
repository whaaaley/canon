package main

import (
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"

	"github.com/whaaaley/decide/src/cli"
)

// gcPercent collects garbage once the heap grows a quarter past what is live, since decide runs once and exits, so a smaller heap costs it next to no time.
const gcPercent = 25

// procs runs decide on two processors, since its check runs on one goroutine and each further processor only adds a garbage collection thread's memory.
const procs = 2

func main() {
	debug.SetGCPercent(gcPercent)
	runtime.GOMAXPROCS(procs)
	// The state folder is named for the project's absolute path, so decide is handed the working directory, never ".".
	dir, err := os.Getwd()
	if err != nil {
		os.Stdout.WriteString("decide: " + err.Error() + "\n")
		os.Exit(2)
	}
	os.Exit(cli.Run(os.Args[1:], dir, stateHome(), os.Stdin, os.Stdout))
}

// The folder decide keeps its state under: XDG_STATE_HOME, else HOME's .local/state, else none.
func stateHome() string {
	if home := os.Getenv("XDG_STATE_HOME"); home != "" {
		return home
	}
	if home := os.Getenv("HOME"); home != "" {
		return filepath.Join(home, ".local", "state")
	}
	return ""
}
