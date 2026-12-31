package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	run := compare
	if len(os.Args) == 3 && os.Args[1] == "--fill" {
		run = func() error { return fillCharts(os.Args[2]) }
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "compare: "+err.Error())
		os.Exit(2)
	}
}

func compare() error {
	if err := busy(readLoad(), os.Getenv("BENCH_ANY_LOAD") != ""); err != nil {
		return err
	}
	asked, err := parseArgs(os.Args[1:])
	if err != nil {
		return err
	}
	if err := checkKeep(asked.keep); err != nil {
		return err
	}
	if err := steadyPages(); err != nil {
		return err
	}
	gnuTime, err := findGNUTime()
	if err != nil {
		return err
	}
	scratch, err := os.MkdirTemp("", "compare")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	project, err := filepath.Abs(asked.project)
	if err != nil {
		return err
	}
	return measureAll(asked, project, bench{scratch, gnuTime, asked.runs, os.Stderr})
}
