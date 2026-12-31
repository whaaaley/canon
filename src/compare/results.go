package main

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
)

type spread struct {
	Min    float64 `json:"min"`
	Median float64 `json:"median"`
	Max    float64 `json:"max"`
}

type row struct {
	Tool    string `json:"tool"`
	Version string `json:"version"`
	Commit  string `json:"commit,omitempty"`
	Time    spread `json:"time"`
	Memory  spread `json:"memory"`
}

type workload struct {
	Name  string `json:"name"`
	Files int    `json:"files"`
	Rows  []row  `json:"rows"`
}

type results struct {
	Go        string     `json:"go"`
	Platform  string     `json:"platform"`
	Arch      string     `json:"arch"`
	Project   string     `json:"project"`
	Checks    int        `json:"checks"`
	Runs      int        `json:"runs"`
	Workloads []workload `json:"workloads"`
	Load      load       `json:"load"`
}

type load struct {
	Before float64 `json:"before"`
	After  float64 `json:"after"`
}

func encode(out results) ([]byte, error) {
	text, err := json.MarshalIndent(out, "", "  ")
	return append(text, '\n'), err
}

func decode(text []byte) (results, error) {
	var out results
	err := json.Unmarshal(text, &out)
	return out, err
}

func milliseconds(text []byte) ([][]float64, error) {
	var timed struct {
		Results []struct {
			Command string    `json:"command"`
			Times   []float64 `json:"times"`
			Codes   []int     `json:"exit_codes"`
		} `json:"results"`
	}
	if err := json.Unmarshal(text, &timed); err != nil {
		return nil, err
	}
	var all [][]float64
	for _, r := range timed.Results {
		if slices.ContainsFunc(r.Codes, func(code int) bool { return code != r.Codes[0] }) {
			return nil, fmt.Errorf("%s did not end the same way each time: %v", r.Command, r.Codes)
		}
		ms := make([]float64, len(r.Times))
		for i, seconds := range r.Times {
			ms[i] = math.Round(seconds*1e6) / 1e3
		}
		all = append(all, ms)
	}
	return all, nil
}

func spreadOf(values []float64) spread {
	sorted, n := slices.Clone(values), len(values)
	slices.Sort(sorted)
	return spread{sorted[0], (sorted[(n-1)/2] + sorted[n/2]) / 2, sorted[n-1]}
}
