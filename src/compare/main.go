package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	run := compare
	if len(os.Args) == 2 && os.Args[1] == "--draw" {
		run = redraw
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "compare: "+err.Error())
		os.Exit(2)
	}
}

func redraw() error {
	text, err := os.ReadFile("results.json")
	if err != nil {
		return err
	}
	out, err := decode(text)
	if err != nil {
		return err
	}
	return writeCharts(out)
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
