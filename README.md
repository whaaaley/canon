<h1 align="center"><img src="assets/canon-header-even.svg" alt="canon (n.): the body of rules a house writes for itself and is held to."></h1>

<p align="center">
  <a href="https://github.com/whaaaley/canon/actions/workflows/release.yaml"><img src="https://github.com/whaaaley/canon/actions/workflows/release.yaml/badge.svg" alt="Release"></a>
  <a href="https://pkg.go.dev/github.com/whaaaley/canon"><img src="https://pkg.go.dev/badge/github.com/whaaaley/canon.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License: MIT"></a>
</p>

Canon is a rule checker for coding agents.
Canon checks a project's rules against each other from the rules alone, and against the files.

<img src="results.svg?v=6258aa8" width="100%" alt="Time and peak memory of canon, alint and Archgate on shared checks">

Rules live in one file, `canon.toml`.
Each rule targets a set of paths (such as `src/**`) and states checks across three domains: Text, Value, and Path.
Because each check defines a set of allowed texts, values, or paths, canon proves most clashes from `canon.toml` alone, without reading any file (some rules also need the files, such as rules gated by `if` or `unless`, as [Clashes](REFERENCE.md#clashes) explains):

- Text: what the files say, such as `{ op = "not contains", value = "panic(" }`;
- Value: a declared setting checked only against other rules (never read from files), such as `{ key = "test.coverage", op = ">=", value = 80 }`;
- Path: which files exist, such as `exists = ["src/${name}.test.ts"]` beside each `src/{name}.ts`.

For example, these two rules set conflicting coverage bounds on overlapping paths:

```toml
[keys]
"test.coverage" = { scope = "file" }

[[rule]]
title = "High coverage"
paths = ["src/**"]
rules = [{ key = "test.coverage", op = ">=", value = 80 }]
why = """
Core packages hold business logic that regressions hit hardest.
"""

[[rule]]
title = "Low coverage"
paths = ["src/reports/*.go"]
rules = [{ key = "test.coverage", op = "<=", value = 50 }]
why = """
Report templates change daily and are checked by snapshot tests instead.
"""
```

`canon check` catches the clash from `canon.toml` alone, with no files under `src/reports/`, and exits 1:

```
Conflict: "High coverage" and "Low coverage" cannot both hold for test.coverage on src/reports/*.go: "High coverage" allows >= 80, "Low coverage" allows <= 50
  "High coverage": Core packages hold business logic that regressions hit hardest.
  "Low coverage": Report templates change daily and are checked by snapshot tests instead.
hint: 1 problem
next: fix each problem printed above, then run canon check again
```

`canon check` reports three kinds of problem:

- two rules that clash, such as one requiring at least 80 coverage and another allowing at most 50;
- a rule the files break, such as a rule saying no file holds `panic(` while `src/run.go` does;
- a stale rule, whose paths match nothing because the files were moved or deleted.

Canon runs with no LLM.
`canon check` evaluates rules deterministically, so the same rules and files always produce the same output.

Canon is meant to be run by an AI agent in a loop.
Canon checks `canon.toml` as written, so review edits to `canon.toml` to make sure an agent did not loosen a rule to pass.

## Background

Projects usually write coding rules as prose in markdown files or agent instructions.
As those files grow, two things break silently.
A new rule contradicts an older one without anyone noticing, and old rules keep pointing at files that were moved or deleted.

## Install

Canon is a single Go program that builds and runs on Linux, macOS and Windows.
It opens each governed file relative to its folder with symlinks refused: through `openat` on Linux, macOS and the BSDs, and through `NtCreateFile` on Windows, where a symlink or junction is refused too.

1. Install canon with the Go version `go.mod` names, or later:

   ```sh
   go install github.com/whaaaley/canon@latest
   ```

2. `go install` puts `canon` in Go's bin folder, usually `~/go/bin` or `%USERPROFILE%\go\bin` on Windows, which needs to be on your `PATH`.
   To check, run `canon check` in a folder with no `canon.toml`.
   Canon prints `canon: canon.toml not found`, which means canon is installed.

## A first run

1. Write `canon.toml` with `version = 4`, the `ignore` and `uses` lists, a `[keys]` table and your first rules, as [The rules file](REFERENCE.md#the-rules-file) shows.
2. Run `canon check`. It prints each problem on its own line.
3. Fix each problem by changing the governed files or the rules, and run `canon check` again until it exits 0.

## Usage

`canon help` prints this page, and `canon --help` prints the same.

```
NAME
    canon - check a project's rules

SYNOPSIS
    canon check
    canon show <path>...
    canon help

DESCRIPTION
    Canon reads canon.toml in the current folder and reports problems
    with the rules and the files.

COMMANDS
    check
        Read the rules and print each problem.

    show <path>...
        Print each rule whose paths match any of the given paths, as
        its quoted title, why, and rejected options.

    help, --help
        Print this page.

EXIT STATUS
    0   check: no problems; show: the output was printed; help:
        the page was printed.
    1   check: problems, each printed on its own line.
    2   canon refused to run, printing why.

FILES
    canon.toml
        The rules, in the current folder, which hold all of canon's
        configuration as well as the rules.

```

## What it does

Canon needs no version control. It checks the tree under the folder containing `canon.toml`, skips ignored paths and symlinks, and reports invalid rules, conflicts, stale patterns, and file violations.

- [Rules file](REFERENCE.md#the-rules-file) covers required fields, project keys, and rejected alternatives.
- [Text](REFERENCE.md#text) checks file contents. Required claims need a match in at least one governed file. A `matches` or `not matches` claim names a [pattern](REFERENCE.md#named-patterns) defined once with texts it must and must not match, and `canon check` tests those samples. Add `each = true` to a `contains` or `matches` claim to require it in every governed file. [Cross-file checks](REFERENCE.md#cross-file-text) compare captured values.
- [Value](REFERENCE.md#value) checks whether declared constraints agree at project or file scope.
- [Path](REFERENCE.md#path) checks file and folder presence, gates, and targets derived from captures.
- [Path matching](REFERENCE.md#which-paths-a-pattern-matches) covers globs, exclusions, and stale rules.
- [Clashes](REFERENCE.md#clashes) explains when Canon can prove that rules conflict and when it warns instead.
- Each part under `lib/` has a rule in `canon.toml` stating its goal and, as rejected options, what it leaves out on purpose; `canon show lib/<part>/<part>.go` prints it.
- [Exit behavior](REFERENCE.md#refusals), [example output](REFERENCE.md#guidance-for-agents), and the [validation checklist](REFERENCE.md#what-it-checks) explain how to read a check result.

## Performance

### Benchmark Canon

Run the Go benchmarks from the repository root:

```sh
go test ./src/cli -run '^$' -bench '^BenchmarkCheck$' -benchmem
```

`Self` checks this checkout with its own rules. `Wide` checks a generated tree of 10,000 Go files with 21 rules. Fixture creation and an untimed check happen before measurement. These benchmarks measure a check in a running process.

For a before-and-after comparison, run the same command with `-count=10` on both revisions and save the results to separate files. Compare them with `benchstat before.txt after.txt`. Use `-bench '^BenchmarkCheck/Wide$'` for a fixed workload across revisions.

To profile one workload:

```sh
profile_dir=$(mktemp -d)
go test ./src/cli -run '^$' -bench '^BenchmarkCheck/Wide$' -benchtime=5s \
  -o "$profile_dir/cli.test" -cpuprofile "$profile_dir/cpu.out" -memprofile "$profile_dir/heap.out"
go tool pprof -top "$profile_dir/cli.test" "$profile_dir/cpu.out"
go tool pprof -top -alloc_space "$profile_dir/cli.test" "$profile_dir/heap.out"
```

### Compare command-line tools

The chart at the top times canon against [alint](https://github.com/asamarts/alint) and [Archgate](https://cli.archgate.dev), two other tools that check a repository's files and layout against its rules, and records each run's peak memory.
All three run the same eleven shared text and path checks (five forbidden-text checks, two forbidden-pattern checks taken from canon's own rule that a closed set of values gets its own type, two required-text checks that every governed file must hold, and two file-existence checks) on two trees: a copy of this repository, and 10,000 generated Go files in 20 folders, the same shape as `BenchmarkCheck/Wide`.
Each tool gets those checks in its own format: `canon.toml` for canon, `.alint.yml` for alint, and for Archgate one ADR whose rules file states each check as the plain test a user would write.
`results.json` holds every median with the fastest and slowest run.

The chart is measured on Linux, and each tool also ships for other platforms:

| Tool | Platforms |
| --- | --- |
| canon | built from source with `go install` on any Unix Go supports or Windows; tested on Linux, macOS and Windows |
| alint (v0.24.0) | release binaries for Linux, macOS and Windows, each on x86_64 and arm64 |
| Archgate (v0.63.0) | release binaries for Linux x64, macOS arm64 and Windows x64 |

[konsistent](https://github.com/vercel-labs/konsistent) is omitted from the chart because it checks repository layout rather than plain file text and does not target low latency; see [Prior art](#prior-art) for how canon's Path checks relate to konsistent.
The chart covers the eleven shared checks above. It omits Canon's Value checks, `sync` comparisons, and rule clash analysis.

To run it, install alint and Archgate, run `archgate init` in any folder to get the `rules.d.ts` its rules files reference, then from this repository's root:

```sh
scripts/bench-compare "$(command -v alint)" "$(command -v archgate)" <folder>/.archgate/rules.d.ts
```

`scripts/bench-compare` builds canon and `bench/compare` from the working tree. The comparison uses `rsync` and GNU time, found as `/usr/bin/time` on Linux or as `gtime` from Homebrew's `gnu-time` on macOS, and rewrites `results.json` and `results.svg`.
`bench/compare` copies tracked files, generates the large tree, writes each tool's rules into the copy, warms the file cache with one untimed run, and times `BENCH_RUNS` runs (15 by default).
Each run is its own process, so memory is the whole peak, including each tool's runtime.
Memory is read through GNU time, because a process Linux forks inherits its parent's peak memory, which would add `bench/compare`'s own Go heap to every tool.
On Linux, `bench/compare` turns off transparent huge pages for the tools it runs, since whether a process is given one 2 MiB page more or less would otherwise move its peak memory by 2 MiB from run to run.

When the chart changes, commit `results.json` and `results.svg` first. Then run `git log -1 --abbrev=7 --format=%h -- results.svg`, use the returned commit hash as the README image's `v` parameter, and commit the README change separately. Run `scripts/check chart` to verify the URL before pushing both commits.

### What keeps it fast

- **Each step worked out once.**
  - The pattern search numbers every set of pattern states it reaches.
  - It keeps each step between those sets, since a search reaches the same set again and again.
- **Small tables.**
  - Steps sit in rows that are made only when a step reads them.
  - A set is stored once, found by a hash of its contents.
- **No search where none is needed.**
  - Two `contains` claims are compared directly.
  - A `contains` claim is never searched for whether some text can hold it.
  - A pair whose required claim's shortest text escapes the forbidden claim is settled by that text alone.
- **A pattern skipped when it cannot match.**
  - A file lacking the literal every match of a pattern needs is never run through the pattern.
  - A `sync` pattern that starts a line with a literal is tried only at lines starting with it.
  - A `sync` pattern that never spans lines runs only on the lines holding its literal.
- **A claim run only on lines that could match.**
  - A `matches` claim that never spans lines runs only on the lines holding a text every match needs.
  - When a pattern has no single such text, as with `(Kind|Op) == "`, canon finds a small set, here `== "` and `!= "` and their variants, and runs the pattern only on lines holding one of them.
  - Go's `regexp` still does all matching, and a randomized test checks that the result never differs from running it on the whole file.
- **Each pattern compiled on first use.**
  - A claim's regular expression and search machine are built only once a file or a search needs them.
- **Fast path matching and containment.**
  - Common capture-free globs, `lib/*/*_test.go` included, match directly without compiling regular expressions.
  - Ignored `/**` folders are skipped without descending.
  - Clash detection compares only rules with opposing claims, using literal and witness checks before building automata.
- **Each file read once.**
  - Canon keeps the last folder it opened, so files in one folder open it once.
  - It reads each governed file into one reused buffer, tests it against every claim, and then reads the next file over it.
- **At most one allocation per clean file.**
  - The loop over governed files lives in `_hot.go` files, chosen from a profile of `BenchmarkCheck/Wide`.
  - Opening a file costs the one allocation the system call makes for its name; testing a file that holds no claim costs none.
  - Canon's rules ban the allocations visible in a hot file's text, and an `AllocsPerRun` test beside each one fails when its per-file work allocates more.
- **A small runtime.**
  - Canon runs once and exits, so `main.go` triggers garbage collection sooner than Go's default.
  - It starts on two processors.
  - A project over 512 governed files is read and tested by a pool of up to eight workers, one per processor, each with its own reader and buffer.

### Limits the code works around

These facts about Go shape the code.
They live here because canon's code holds no comments except upstream URLs.

- Go's `regexp` skips ahead only to a literal a pattern starts with, so canon searches for a text a pattern needs anywhere in it before running the pattern.
- Go's `regexp` reads each invalid UTF-8 byte as U+FFFD, so a claim whose value holds U+FFFD is never tested as a plain literal, and no literal holding U+FFFD is used to skip a file.
- Under `(?i)`, `k` and `s` also match the Kelvin sign and the long s, which are not ASCII, so a case-folded skip-ahead literal uses only an ASCII span without `k` or `s`.
- `unix.Openat` copies each file name into a C string, and Windows' `NtCreateFile` into a UTF-16 string, the one allocation per file canon cannot avoid.

## Prior art

- [konsistent](https://github.com/vercel-labs/konsistent) states a repository's layout as conventions over path patterns with captures, such as "every component has a test beside it".
  Canon's Path checks cover its layout features, including captures, file and folder constraints, and gates based on path presence, while adding text checks, value checks, and static clash detection.
- [minimatch](https://github.com/isaacs/minimatch) and [picomatch](https://github.com/micromatch/picomatch) set what a glob means.
  Canon's [glob test vectors](lib/glob/testdata/vectors.tsv) are cases both agree on, including `src/**` matching `src` itself.

## Project structure

```text
canon/
  main.go                       entry point, passes arguments to cli.Run
  canon.toml                    canon's own rules, its folder layout included
  REFERENCE.md                  full rule syntax, semantics, and diagnostics
  SKILL.md                      agent skill for writing rules and running canon check
  AGENTS.md, CLAUDE.md          symlinks to README.md
  src/
    engine/                     rule comparison across text/, value/, and path/ (imports nothing outside itself and lib/)
    rules/                      reads canon.toml and checks its schema
    files/                      lists non-ignored files in the tree
    check/                      evaluates rules against the tree
    cli/                        check, show, and help commands
    testtree/                   temporary-folder helpers for tests
  fixtures/
    path/                       passing and breaking trees for Path checks
  lib/                          parts that know nothing of canon, each tested on its own, with its scope in canon.toml
    pool/                       worker pool: each worker owns its state, results keep input order
    safe/                       Call, Do and Async: a panic comes back as an error
    guide/                      hint, skill and next lines for agents, and exit codes 0, 1 and 2
    glob/                       glob patterns with named captures, matched without regexp in common shapes
    prefilter/                  Go regexp run only where a text every match needs appears
  bench/compare/                benchmark comparing canon against alint and Archgate
  results.json, results.svg     benchmark measurements and chart
  assets/                       README header graphic
  scripts/                      check, bench-compare, ci/create-release.sh, and hooks/post-commit
  .github/workflows/            check.yaml and release.yaml
```

## Testing instructions

Run each check from the repository's root:

- `scripts/check lint` checks formatting with `gofmt`, runs `go vet`, and runs [exhaustive](https://github.com/nishanths/exhaustive), which fails a `switch` on one of canon's enum types that leaves out a value.
- `scripts/check test` runs `go test ./...`.
  Tests that need files build them in their own temporary folders, and the Path checks also run every case in `fixtures/path`, and `lib/glob` runs every vector in `lib/glob/testdata`.
- `scripts/check coverage` runs the `lib/` tests with coverage and fails when any part is under 100% of statements.
- `scripts/check decisions` runs `canon check` on canon's own rules.
- `scripts/check chart` checks the README image URL against the latest commit that changed `results.svg`. It needs full Git history.

A maintainer can turn on an optional post-commit hook: `scripts/hooks/post-commit` runs `parity check --skip-missing` in the two sibling checkouts named in the script that compare themselves with canon, skips any that are absent, and always exits 0.
Run `git config core.hooksPath scripts/hooks` once per clone to turn it on; without such checkouts it does nothing.

## Releases

`.github/workflows/release.yaml` runs `scripts/ci/create-release.sh` once the checks pass.
It tags the next patch within the release series, on the commit the checks ran on, since without `--target` the `gh` CLI tags the default branch's newest commit.
A tag is never moved or reused, because the Go module proxy caches each version for good.
When the previous tag is already at HEAD, the release notes carry the head commit rather than an empty range.

## Code style

Canon is written in Go with two dependencies: `github.com/pelletier/go-toml/v2`, which reads the rules file, and `golang.org/x/sys`, the Go project's own system calls for opening files on each platform.
All system calls sit in files named for their platform, such as `src/cli/read_hot_unix.go` and `src/cli/read_hot_windows.go`.
The code is formatted by `gofmt` and checked by `go vet` and exhaustive, which `scripts/check lint` runs.
Each package's enum types live in its `types.go`, and `rules.Load` turns each string from `canon.toml` into one of them once.

## Unsupported

These features were proposed and decided against:

- **Language-specific AST or import checks.** Canon checks paths, plain text, and value rules across any file type.
  Syntax-aware and import checks belong in tools that parse source, such as [konsistent](https://github.com/vercel-labs/konsistent), [ast-grep](https://ast-grep.github.io/), or [Semgrep](https://semgrep.dev/).

## Common issues

**`go install github.com/whaaaley/canon@latest` installs a version behind the latest.** The Go module proxy can take a while to learn about a new release.
Install the version by name, such as `go install github.com/whaaaley/canon@v0.2.0`, or try again later.

## License

Canon is released under the [MIT license](LICENSE), copyright 2026 Dustin Dowell.
