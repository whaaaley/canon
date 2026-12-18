# Benchmarks

[Back to the README](README.md#performance)

## Go benchmarks

Run the Go benchmarks from the repository root:

```sh
go test ./src/cli -run '^$' -bench '^BenchmarkCheck$' -benchmem
```

The benchmarks time a check inside a running process:

- `Self` checks this checkout with its own rules.
- `Wide` checks a generated tree of 10,000 Go files with 21 rules.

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

The chart at the top of the [README](README.md) times canon against [alint](https://github.com/asamarts/alint) and [Archgate](https://cli.archgate.dev), two other tools that check a repository's files and layout against its rules, and records each run's peak memory.
All three run the same eleven text and path checks:

- five forbidden-text checks;
- two forbidden-pattern checks, taken from canon's own rule that a closed set of values gets its own type;
- two required-text checks that every governed file must hold;
- two file-existence checks.

They run on two trees: a copy of this repository, and 10,000 generated Go files in 20 folders, the same shape as `BenchmarkCheck/Wide`.
Each tool gets those checks in its own format: `canon.toml` for canon, `.alint.yml` for alint, and for Archgate one architecture decision record (ADR) whose rules file states each check as the plain test a user would write.
`results.json` holds every median with the fastest and slowest run.

The chart is measured on Linux, and each tool also ships for other platforms:

| Tool | Platforms |
| --- | --- |
| canon | built from source with `go install` on any Unix Go supports or Windows; tested on Linux, macOS and Windows |
| alint (v0.24.0) | release binaries for Linux, macOS and Windows, each on x86_64 and arm64 |
| Archgate (v0.63.0) | release binaries for Linux x64, macOS arm64 and Windows x64 |

[konsistent](https://github.com/vercel-labs/konsistent) is omitted from the chart because it checks repository layout rather than plain file text and does not target low latency; see [Prior art](README.md#prior-art) for how canon's Path checks relate to konsistent.
The chart covers the eleven shared checks above.
It leaves out canon's Value checks, `sync` comparisons and rule clash analysis, which the other tools do not have.

To run it, install alint and Archgate, run `archgate init` in any folder to get the `rules.d.ts` its rules files reference, set `folder` to that folder, then from this repository's root:

```sh
scripts/bench-compare "$(command -v alint)" "$(command -v archgate)" "$folder/.archgate/rules.d.ts"
```

`scripts/bench-compare` builds canon and `bench/compare` from the working tree, then rewrites `results.json` and `results.svg`.
It needs `rsync` and GNU time: `/usr/bin/time` on Linux, or `gtime` from Homebrew's `gnu-time` on macOS.
`bench/compare` copies tracked files, generates the large tree, writes each tool's rules into the copy, warms the file cache with one untimed run, and times `BENCH_RUNS` runs (15 by default).
Each run is its own process, so memory is the whole peak, including each tool's runtime.
Memory is read through GNU time, because a process Linux forks inherits its parent's peak memory, which would add `bench/compare`'s own Go heap to every tool.
On Linux, `bench/compare` turns off transparent huge pages for the tools it runs, since whether a process is given one 2 MiB page more or less would otherwise move its peak memory by 2 MiB from run to run.

When the chart changes, commit `results.json` and `results.svg` first.
Then run `git log -1 --abbrev=7 --format=%h -- results.svg`, put the hash it prints in the `v` parameter of the chart's URL at the top of README.md, so browsers fetch the new image, and commit that change separately.
Run `scripts/check chart` to verify the URL before pushing both commits.

