# Run the benchmarks

[Start here](start.md)

## Time a check

This times canon's check inside a running process:

```sh
go test ./src/cli -run '^$' -bench '^BenchmarkCheck$' -benchmem
```

| Benchmark | Checks |
| --- | --- |
| `Self` | this repository, with its own rules |
| `Wide` | 10,000 generated Go files with 21 rules |
| `Code` | 2,000 generated Go files that must all be parsed |

## Compare two versions

Run the benchmark ten times on each version, then compare them with [benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat):

```sh
go test ./src/cli -run '^$' -bench '^BenchmarkCheck/Wide$' -benchmem -count=10 > before.txt
# check out the other version
go test ./src/cli -run '^$' -bench '^BenchmarkCheck/Wide$' -benchmem -count=10 > after.txt
benchstat before.txt after.txt
```

`Wide` brings its own rules, so it stays the same when canon's own rules change.

## Find what takes the time

This writes a profile and prints the functions that take the most:

```sh
dir=$(mktemp -d)
go test ./src/cli -run '^$' -bench '^BenchmarkCheck/Wide$' -benchtime=5s \
  -o "$dir/cli.test" -cpuprofile "$dir/cpu.out" -memprofile "$dir/heap.out"
go tool pprof -top "$dir/cli.test" "$dir/cpu.out"
go tool pprof -top -alloc_space "$dir/cli.test" "$dir/heap.out"
```

## Draw the README's charts again

Install [alint](https://github.com/asamarts/alint) and [ast-grep](https://ast-grep.github.io), and then run:

```sh
scripts/bench-compare.sh "$(command -v alint)" "$(command -v ast-grep)"
```

It needs `rsync`, [hyperfine](https://github.com/sharkdp/hyperfine) and GNU time, which macOS names `gtime`. It builds canon from its newest tag, and writes `results.json`. It puts the numbers into `charts.json` too, from which [stave](https://github.com/whaaaley/stave) draws the time and memory charts.

| To | Run |
| --- | --- |
| measure another version | the same, with `CANON_REF` set to a tag, branch or commit |
| change the number of runs | the same, with `BENCH_RUNS` set; it is 15 without |
| measure on a busy machine | the same, with `BENCH_ANY_LOAD=1` |
| draw the charts without measuring | `stave draw` |
| count the lines of code again | `stave count` |

Without `BENCH_ANY_LOAD=1` it refuses to start on a busy machine, since other work slows each tool by a different amount.

## Commit new charts

Commit `results.json`, `charts.json` and the changed `assets/results-*.svg` first. This prints the commit of the time chart:

```sh
git log -1 --abbrev=7 --format=%h -- assets/results-time.svg
```

Put it behind `?v=` in that chart's address in the README, so that browsers fetch the new picture. Do the same for each chart that changed, commit the README, and check it:

```sh
scripts/check chart
```

## What the comparison measures

All three tools do the same work on the same files, in their own rule formats:

| Work | Tools | Files |
| --- | --- | --- |
| nine text checks | canon, alint, ast-grep | a copy of this repository |
| nine text checks | canon, alint, ast-grep | 10,000 generated Go files |
| three code patterns | canon, ast-grep | 10,000 files without the patterns' words |
| three code patterns | canon, ast-grep | 10,000 files that must all be parsed |

A test in `src/compare` checks that the tools find the same problems.

On Linux, 2 MiB huge pages are turned off for every tool, since one page more or less would move the memory by 2 MiB from run to run.

## What the comparison leaves out

- Canon's checks of settings, `sync` and clashes, which the other two don't have.
- Checks that a file exists, which ast-grep doesn't have.
- [Semgrep](https://semgrep.dev), which took about 50 seconds for the text checks on 10,000 files. It is built for deep analysis.
- [Archgate](https://cli.archgate.dev), whose rules are written in TypeScript.
- [Konsistent](https://github.com/vercel-labs/konsistent), which checks where files are and not what they say.
