package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/whaaaley/decide/src/check"
	"github.com/whaaaley/decide/src/decisions"
	"github.com/whaaaley/decide/src/files"
)

// Prints the seconds check.Run takes on the log in the folder os.Args[1], the process's peak resident memory in MiB, and the log's active decisions, their claims and the project's files, collecting garbage at the percent os.Args[2] names.
func main() {
	dir := os.Args[1]
	percent, err := strconv.Atoi(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, "measure: the second argument is a garbage collection percent")
		os.Exit(2)
	}
	debug.SetGCPercent(percent)

	start := time.Now()
	log, problems, _, err := decisions.Load(dir)
	if err != nil || len(problems) > 0 {
		fmt.Fprintf(os.Stderr, "measure: %s holds no log to time: %v %v\n", dir, err, problems)
		os.Exit(2)
	}
	paths, err := files.List(dir, log.Ignore)
	if err != nil {
		fmt.Fprintln(os.Stderr, "measure: "+err.Error())
		os.Exit(2)
	}
	// read reads each file as decide's readGoverned does, into one string sized from the file through one buffer, since that reader opens through openat and so builds on Linux alone.
	buffer := make([]byte, 32<<10)
	read := func(path string) (string, error) {
		file, err := os.Open(filepath.Join(dir, path))
		if err != nil {
			return "", err
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			return "", err
		}
		var text strings.Builder
		text.Grow(int(min(info.Size(), 8<<20) + 1))
		_, err = io.CopyBuffer(&text, io.LimitReader(file, 8<<20+1), buffer)
		return text.String(), err
	}
	check.Run(log, paths, read)
	seconds := time.Since(start).Seconds()

	var usage syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &usage)
	// Linux reports Maxrss in KiB and macOS in bytes.
	peak := float64(usage.Maxrss) / 1024
	if runtime.GOOS == "darwin" {
		peak /= 1024
	}
	decided, claimed := 0, 0
	for _, d := range log.Decisions {
		if d.Active() {
			decided++
			claimed += len(d.Claims)
		}
	}
	fmt.Printf("%.6f %.2f %d %d %d\n", seconds, peak, decided, claimed, len(paths))
}
