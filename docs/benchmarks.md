# Benchmarks

[Back to the README](../README.md#performance)

## Go benchmarks

Run the Go benchmarks from the repository root:

```sh
go test ./src/cli -run '^$' -bench '^BenchmarkCheck$' -benchmem
```

The benchmarks time a check inside a running process:

- `Self` checks this checkout with its own rules.
- `Wide` checks a generated tree of 10,000 Go files with 21 rules.
- `Code` checks a generated tree of 2,000 Go files with 11 rules, one of which holds a code pattern, whose text sits only in a string, so canon parses every file and reports none.

Each builds its fixture and runs one untimed check before measuring.

To compare two revisions, run the same command with `-count=10` on each and save the output to separate files.
Compare the files with `benchstat before.txt after.txt`.
Use `-bench '^BenchmarkCheck/Wide$'` when the two revisions' own rules differ: Wide generates its tree and rules in the benchmark itself, so it compares like with like as long as the benchmark code that builds it is unchanged between them.

To profile one workload:

```sh
profile_dir=$(mktemp -d)
go test ./src/cli -run '^$' -bench '^BenchmarkCheck/Wide$' -benchtime=5s \
  -o "$profile_dir/cli.test" -cpuprofile "$profile_dir/cpu.out" -memprofile "$profile_dir/heap.out"
go tool pprof -top "$profile_dir/cli.test" "$profile_dir/cpu.out"
go tool pprof -top -alloc_space "$profile_dir/cli.test" "$profile_dir/heap.out"
```

## Compare command-line tools

The charts under [Performance](../README.md#performance) in the README time canon against [alint](https://github.com/asamarts/alint) and [ast-grep](https://ast-grep.github.io), two other tools that check a repository's files against its rules, and record each run's peak memory.
All three run the same nine text checks on Go and Markdown files:

- five forbidden-text checks;
- two forbidden-pattern checks, taken from canon's own rule that a closed set of values gets its own type;
- two required-text checks that every governed file must hold.

Since ast-grep reports only matches inside the files it reads, it cannot state that a file exists, and the charts leave out canon's and alint's file-existence checks.
ast-grep also skips a file of zero bytes, so it cannot report an empty file that lacks a required text; the trees in the charts hold no empty Go or Markdown file.
A test in `src/compare` runs all three tools on one small tree and checks that they report the same problems in the same files, apart from that empty file.

The text checks run on two trees: a copy of this repository, and 10,000 generated Go files in 20 folders, the same shape as `BenchmarkCheck/Wide`.

Canon and ast-grep also run three code patterns, which alint cannot match: calls to `panic(`, `$P.Fatal(` and `fmt.Print(`, where `$P` stands for any name.
They run on two more trees of 10,000 generated Go files, neither of which breaks a rule:

- files that lack the patterns' words, which canon skips without parsing;
- files that hold the words only in a string, so every one must be parsed.

Each tool gets those checks in its own format: `canon.toml` for canon, `.alint.yml` for alint, and `sgconfig.yml` with one rules file for ast-grep.
For a text check, the ast-grep rule matches a whole file by regular expression, or for a required text, a whole file that lacks it; for a code pattern, it matches each call in the syntax tree.
ast-grep runs with `--no-ignore vcs`, so it reads files `.gitignore` would hide, as canon and alint do; it still skips hidden folders, which hold no Go or Markdown files here.
`results.json` holds every median with the fastest and slowest run.
It also records the one-minute load average before and after the runs, as `load`, read from `/proc/loadavg` on Linux and from `sysctl -n vm.loadavg` on macOS, or 0 where neither answers.
The comparison refuses to start while that load is above 1.5 on Linux, or above half the cores on macOS, which counts waiting threads too and sits near 3 on an idle 8-core Mac, since other work on the machine slows each tool by a different amount; set `BENCH_ANY_LOAD=1` to run it anyway.
The load recorded after the runs includes the comparison's own work, since the tools run on every core, so only the load read before the runs says whether the machine was quiet enough.

The charts are measured on Linux, on an amd64 Intel Core i7-8700K with 12 threads, and each tool also ships for other platforms:

| Tool | Platforms |
| --- | --- |
| Canon | built from source with `go install` on any Unix Go supports or Windows; tested on Linux, macOS and Windows |
| alint (v0.24.0) | release binaries for Linux, macOS and Windows, each on x86_64 and arm64 |
| ast-grep (v0.51.4) | installed with Cargo, npm, pip or Homebrew, on Linux, macOS and Windows |

### Tools left out of the charts

These tools were tried or considered and left out:

- [Semgrep](https://semgrep.dev) ran all nine text checks with the same results as canon and alint, but one run over the 10,000-file tree took about 50 seconds, against about 50 ms for canon; it is built for deep code analysis, not fast checks.
- [Archgate](https://cli.archgate.dev) states rules as decision records with TypeScript checks run by its own runtime, and is far less used than the tools in the charts.
- [Konsistent](https://github.com/vercel-labs/konsistent) checks repository layout rather than file text and does not target low latency; see [Prior art](../README.md#prior-art) for how canon's Path checks relate to it.

The charts cover the nine text checks and three code patterns above.
They leave out canon's Value checks, `sync` comparisons and rule clash analysis, which the other tools do not have.

To run it, install alint and ast-grep, then from this repository's root:

```sh
scripts/bench-compare.sh "$(command -v alint)" "$(command -v ast-grep)"
```

`scripts/bench-compare.sh` builds canon from the newest tag the current commit holds, its own included, or from the tag, branch or commit `CANON_REF` names, and builds `src/compare`, which does the timing, from the working tree.
It then rewrites `results.json` and its two charts: `results-time.svg` and `results-memory.svg`, each showing the nine text checks all three tools run, then the code patterns only canon and ast-grep run.
`go run ./src/compare --draw` draws both charts again from `results.json` without measuring.
`scripts/loc.sh` rewrites `results-size.svg`, counting the lines of code of canon and of alint and ast-grep at the tags its settings line names; pass a folder to write the chart there instead.
`scripts/bench-compare.sh` needs `rsync`, [hyperfine](https://github.com/sharkdp/hyperfine) and GNU time: `/usr/bin/time` on Linux, or `gtime` from Homebrew's `gnu-time` on macOS.
`src/compare` copies tracked files, generates the large tree, writes each tool's rules into the copy, and has hyperfine time `BENCH_RUNS` runs of each tool (15 by default), after one that warms the file cache.
Each run is its own process, so memory is the whole peak, including each tool's runtime.
Memory is read through GNU time over as many runs, because a process Linux forks inherits its parent's peak memory, which would add `src/compare`'s own Go heap to every tool.
On Linux, `src/compare` turns off transparent huge pages for the tools it runs, since whether a process is given one 2 MiB page more or less would otherwise move its peak memory by 2 MiB from run to run.

When the charts change, commit `results.json` and the three `results-*.svg` files first.
Then run `git log -1 --abbrev=7 --format=%h -- results-time.svg`, and likewise for the memory and size charts, put each hash it prints in the `v` parameter of that chart's URL in README.md's Performance section, so browsers fetch the new image, and commit that change separately.
Run `scripts/check chart` to verify the URL before pushing both commits.

