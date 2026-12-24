<h1 align="center"><img src="assets/canon-header-even.svg" alt="canon (n.): the body of rules a house writes for itself and is held to."></h1>

<p align="center">
  <a href="https://github.com/whaaaley/canon/actions/workflows/release.yaml"><img src="https://github.com/whaaaley/canon/actions/workflows/release.yaml/badge.svg" alt="Release"></a>
  <a href="https://pkg.go.dev/github.com/whaaaley/canon"><img src="https://pkg.go.dev/badge/github.com/whaaaley/canon.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License: MIT"></a>
</p>

Canon is a rule checker for coding agents.
Canon checks a project's rules against each other from the rules alone, and against the files.
An agent that breaks a rule the project wrote down is told which rule and why, and most pairs of rules that cannot both hold are caught before any file is read.

Rules live in one file, `canon.toml`, or split across a `.canon/` folder of `.toml` files.
Each rule targets a set of paths (such as `src/**`) and states checks across three domains: Text, Value, and Path.
Because each check defines a set of allowed texts, values, or paths, canon proves most clashes from `canon.toml` alone, without reading any file (some rules also need the files, such as rules gated by `if` or `unless`, as [Clashes](docs/reference.md#clashes) explains):

- Text: what the files say, such as `{ op = "not contains", value = "panic(" }`;
- Value: a declared setting checked against other rules and, when its key names a `source`, against a JSON or TOML config file, such as `{ key = "test.coverage", op = ">=", value = 80 }`;
- Path: which files exist, such as `exists = ["src/${name}.test.ts"]` beside each `src/{name}.ts`.

For example, these two rules set conflicting coverage bounds on overlapping paths:

```toml
version = 4
ignore = []
uses = []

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

Save them as `canon.toml` in a project with a file under `src/` and none under `src/reports/`, and `canon check` still catches the clash, reports that the second rule matches no file, and exits 1:

```
"Low coverage": src/reports/*.go matches no file
  why: Report templates change daily and are checked by snapshot tests instead.
Conflict: "High coverage" and "Low coverage" cannot both hold for test.coverage on src/reports/*.go: "High coverage" allows >= 80, "Low coverage" allows <= 50
  "High coverage": Core packages hold business logic that regressions hit hardest.
  "Low coverage": Report templates change daily and are checked by snapshot tests instead.
hint: 2 problems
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

## Quick start

### Install

Canon is a single Go program that builds and runs on Linux, macOS and Windows.
It opens each governed file relative to its folder with symlinks refused: through `openat` on Linux, macOS and the BSDs, and through `NtCreateFile` on Windows, where a symlink or junction is refused too.

1. Install canon with the Go version `go.mod` names, or later, and a C compiler, which cgo uses to build tree-sitter for code patterns:

   ```sh
   go install github.com/whaaaley/canon@latest
   ```

   This build parses code patterns in bash, c, css, go, html, json, python, rust, tsx, typescript and yaml.
   Built with `CGO_ENABLED=0`, canon runs every check but code patterns, which it refuses.

2. `go install` puts `canon` in Go's bin folder, usually `~/go/bin` or `%USERPROFILE%\go\bin` on Windows, which needs to be on your `PATH`.
   To check, run `canon check` in a folder with no `canon.toml`.
   Canon prints `canon: canon.toml not found`, which means canon is installed.

### First run

1. In an empty folder, save this as `canon.toml`:

   ```toml
   version = 4
   ignore = []
   uses = []

   [keys]

   [[rule]]
   title = "No TODO in the source"
   paths = ["src/**"]
   claims = [{ op = "not contains", value = "TODO" }]
   why = """
   Open work belongs in the issue tracker, where someone will see it.
   """
   ```

2. Add a file that breaks the rule, and check it:

   ```sh
   mkdir src
   echo '# TODO: say hello' > src/greet.sh
   canon check
   ```

   It names the rule and the file, and exits 1:

   ```
   "No TODO in the source": not contains "TODO" is held by src/greet.sh
     why: Open work belongs in the issue tracker, where someone will see it.
   hint: 1 problem
   next: fix each problem printed above, then run canon check again
   ```

3. Fix the file, and `canon check` exits 0:

   ```sh
   echo 'echo hello' > src/greet.sh
   canon check
   ```

[The rules file](docs/reference.md#the-rules-file) shows everything else a rule can say.

## Background

Projects usually write coding rules as prose in markdown files or agent instructions.
As those files grow, two things break silently.
A new rule contradicts an older one without anyone noticing, and old rules keep pointing at files that were moved or deleted.

## Usage

`canon help` prints this page, and `canon --help` prints the same.

```
NAME
    canon - check a project's rules

SYNOPSIS
    canon check [--skip <title>]...
    canon show <path>...
    canon uncovered
    canon --version
    canon help

DESCRIPTION
    Canon reads canon.toml, or the .canon folder, in the current
    folder and reports problems with the rules and the files.

COMMANDS
    check [--skip <title>]...
        Read the rules and print each problem. --skip leaves the rule
        with that title out for this run, and the output names it.

    show <path>...
        Print each rule whose paths match any of the given paths, as
        its quoted title, why, skips and rejected options.

    uncovered
        Print each file no rule's paths govern, ignored files and the
        rules themselves aside, then how many there are.

    --version, -v
        Print the version canon was built at, such as v0.7.24, or
        (devel) for a build outside a release.

    help, --help
        Print this page.

EXIT STATUS
    0   check: no problems; show and uncovered: the output was
        printed; --version: the version was printed; help: the page
        was printed.
    1   check: problems, each printed on its own line.
    2   canon refused to run, printing why.

FILES
    canon.toml
        The rules, in the current folder, which hold all of canon's
        configuration as well as the rules.

    .canon/
        The rules split across .toml files, read in name order, in
        place of canon.toml; .canon/canon.toml holds version, ignore
        and uses. canon refuses when both exist.

    <path>.toml
        A shared rules file that uses names by its path inside the
        project, checked with the project's own rules.

```

## What it does

Canon needs no version control.
It checks the tree under the folder containing `canon.toml` or `.canon/`, skips ignored paths and symlinks, and reports invalid rules, conflicts, stale patterns, and file violations.

- [Rules file](docs/reference.md#the-rules-file) covers required fields, project keys, and rejected alternatives.
- [Text](docs/reference.md#text) checks file contents.
  Required claims need a match in at least one governed file.
  A `matches` or `not matches` claim names a [pattern](docs/reference.md#named-patterns) defined once with texts it must and must not match, and `canon check` tests those samples.
  Add `each = true` to a `contains` or `matches` claim to require it in every governed file.
  [Cross-file checks](docs/reference.md#cross-file-text) compare captured values.
- [Value](docs/reference.md#value) checks whether declared constraints agree at project or file scope, and whether a tool's JSON or TOML config meets them too.
- [Path](docs/reference.md#path) checks file and folder presence, gates, and targets derived from captures.
- [Path matching](docs/reference.md#which-paths-a-pattern-matches) covers globs, exclusions, and stale rules.
- [Clashes](docs/reference.md#clashes) explains when Canon can prove that rules conflict and when it warns instead.
- Each part under `lib/` has a rule in `.canon/structure.toml` stating its goal and, as rejected options, what it leaves out on purpose; `canon show lib/<part>/<part>.go` prints it.
- [Exit behavior](docs/reference.md#exit-codes-and-refusals), [example output](docs/reference.md#guidance-for-agents), and the [validation checklist](docs/reference.md#what-it-checks) explain how to read a check result.

## Performance

The charts time canon against alint and ast-grep at the versions they name.
[docs/benchmarks.md](docs/benchmarks.md) explains how to run canon's own Go benchmarks, profile a workload, and rerun the comparison.
[docs/performance.md](docs/performance.md) explains each technique that keeps a check fast.
[Compared with other tools](#compared-with-other-tools) sets out what each of the three tools checks beyond the nine shared checks.

### Time

<img src="results-time.svg?v=c94edfe" width="100%" alt="Time of canon, alint and ast-grep on each workload">

All three tools run the same nine shared text checks, such as forbidden and required text, on the first two workloads.
Only canon and ast-grep match patterns over syntax trees, so alint has no row on the last two, which run three code patterns over 10,000 generated Go files.
Time is the wall time of one whole run, from start to exit, and memory is that run's peak, each the median of the runs the chart names.
They were measured on Linux with 12 processors while other work kept the machine busy, at a load of 30 to 37, so compare the tools with each other rather than reading a time as what an idle machine takes.

- Text checks: on 10,000 generated Go files, canon takes 68.0 ms, against alint's 179.8 ms and ast-grep's 633.8 ms.
  On the small copy of this repository, canon takes 21.8 ms and alint 39.8 ms.
- Code patterns: when the files lack a pattern's words, canon skips them without parsing, in 100.6 ms against ast-grep's 1,160.4 ms.
  When every file must be parsed, canon takes 720.6 ms against 716.1 ms, too close to call.

### Memory

<img src="results-memory.svg?v=c94edfe" width="100%" alt="Peak memory of canon, alint and ast-grep on each workload">

canon peaks at 11.3 MiB running the text checks on the generated files, against alint's 19.4 MiB and ast-grep's 17.3 MiB.
Parsing every file for the code patterns, it peaks at 10.7 MiB against ast-grep's 14.1 MiB.

### Size

<img src="results-size.svg?v=fe1a0d7" width="100%" alt="Lines of code of canon, alint and ast-grep">

`scripts/loc.sh` counts each project's lines of code, tests included, without blanks, comments or generated code, at the versions the other charts time.
canon covers most of what the other two check, and adds clash detection, as [Compared with other tools](#compared-with-other-tools) sets out, yet it is under a twentieth of alint's size and under a third of ast-grep's.
canon stays small enough for one person to read through and review in full.

### Limits the code works around

Canon's code holds no comments but upstream URLs, so the Go facts that shape it live here.

- Go's `regexp` skips ahead only to a literal a pattern starts with, so canon searches for a text a pattern needs anywhere in it before running the pattern.
- Go's `regexp` reads each invalid UTF-8 byte as U+FFFD, so a claim whose value holds U+FFFD is never tested as a plain literal, and no literal holding U+FFFD is used to skip a file.
- Under `(?i)`, `k` and `s` also match the Kelvin sign and the long s, which are not ASCII, so a case-folded skip-ahead literal uses only an ASCII span without `k` or `s`.
- `unix.Openat` copies each file name into a C string, and Windows' `NtCreateFile` into a UTF-16 string, the one allocation per file canon cannot avoid.

## Compared with other tools

alint and ast-grep differ from canon in what they check and offer, and `scripts/compared` tries each row of the table on all three:

| Feature | canon | [alint](https://github.com/asamarts/alint) | [ast-grep](https://ast-grep.github.io) |
| --- | --- | --- | --- |
| Rules written in | TOML | YAML | YAML |
| Forbidden text | yes | yes | yes |
| Required text in every file | yes | yes | as a rule matching a file that lacks it |
| File and folder presence | yes | yes | no |
| Patterns over syntax trees | 11 languages | no | yes |
| Clashes between rules, found from the rules alone | yes, in text and in values | no | no |
| Rules tested by samples | every regular expression and code pattern, on each check | optional, with `alint test` | optional, with `ast-grep test` |
| Settings in config files | single values in JSON and TOML | JSON, TOML and YAML | JSON and YAML |
| Fixes files | no | yes | yes |
| Bundled rulesets | no | yes | no |
| Output formats | text | eight, including JSON and SARIF | text, JSON, GitHub and SARIF |

## Prior art

- [konsistent](https://github.com/vercel-labs/konsistent) states a repository's layout as conventions over path patterns with captures, such as "every component has a test beside it".
  Canon's Path checks cover its layout features, including captures, file and folder constraints, and gates based on path presence, while adding text checks, value checks, and static clash detection.
- [minimatch](https://github.com/isaacs/minimatch) and [picomatch](https://github.com/micromatch/picomatch) set what a glob means.
  Canon's [glob test vectors](lib/glob/testdata/vectors.tsv) are cases both agree on, including `src/**` matching `src` itself.

## Project structure

```
main.go                       entry point, passes arguments to cli.Run
.canon/                       canon's own rules, split by topic, its folder layout included
.hooks/                       the maintainer's Git hooks
.parity/                      which files canon keeps in step with its sibling projects
.gitattributes                checks every text file out with LF line endings, on every platform
docs/
  reference.md                full rule syntax, semantics, and diagnostics
  benchmarks.md               running the benchmarks and the tool comparison
  performance.md              what keeps a check fast
SKILL.md                      agent skill for writing rules and running canon check
AGENTS.md, CLAUDE.md          symlinks to README.md
src/
  engine/                     rule comparison across code/, text/, value/, and path/ (imports nothing outside itself and lib/)
  rules/                      reads canon.toml or .canon/ and checks its schema
  files/                      lists non-ignored files in the tree
  check/                      evaluates rules against the tree
  cli/                        check, show, uncovered and help commands
  testtree/                   temporary-folder helpers for tests
  compare/                    benchmark comparing canon against alint and ast-grep
fixtures/
  path/                       passing and breaking trees for Path checks
lib/                          parts that know nothing of canon, each tested on its own, with its scope in .canon/structure.toml
  pool/                       worker pool: each worker owns its state, results keep input order
  safe/                       Do: a panic comes back as an error
  guide/                      hint, skill and next lines for agents, and exit codes 0, 1 and 2
  glob/                       glob patterns with named captures, matched without regexp in common shapes
  prefilter/                  Go regexp run only where a text every match needs appears
  shown/                      a path as a person should see it, quoted when it holds a character that does not print
results.json                  benchmark measurements
results-time.svg              the time chart, drawn from results.json
results-memory.svg            the peak memory chart, drawn from results.json
results-size.svg              the lines-of-code chart, written by scripts/loc.sh
assets/                       README header graphic
scripts/                      check, bench-compare.sh, compared and loc.sh
.github/
  actions/go/                 sets up Go in a workflow, and keeps its build and test results between runs
  workflows/                  check.yaml and release.yaml
```

## Testing instructions

Run each check from the repository's root:

- `scripts/check lint` checks formatting with `gofmt`, runs `go vet`, and runs [exhaustive](https://github.com/nishanths/exhaustive), which fails a `switch` on one of canon's enum types that leaves out a value.
  It also fails when `results-size.svg` shows a different line count from the tracked files; run `scripts/loc.sh` to draw it again.
- `scripts/check test` runs `go test` on every package, so every language's tests run. Go reuses the result of a package nothing changed in, except `src/compare`, which builds canon and always runs again.
  Tests that need files build them in their own temporary folders, and the Path checks also run every case in `fixtures/path`, and `lib/glob` runs every vector in `lib/glob/testdata`.
- `scripts/check coverage` runs the `lib/` tests with coverage and fails when any part is under 100% of statements.
- `scripts/check decisions` runs `canon check` on canon's own rules.
- `scripts/check github` checks the GitHub page with `gh`: a description of 115 to 140 characters, a website, at least five topics including `go`, and the README's badge block.
- `scripts/check bce` builds with the bounds-check report and fails when any hot file has more bounds checks than the count it pins.
- `scripts/check chart` fails unless `results.json` measures the newest release tag at the commit it points at, and each README chart URL names the latest commit that changed its SVG. It needs full Git history.

## Releases

`.github/workflows/release.yaml` runs [cadence](https://github.com/whaaaley/cadence), at the version it pins, once the checks pass:

- cadence numbers the release from the Conventional Commits since the newest one: before 1.0.0 a `feat` or a breaking change raises the minor version, and anything else the patch.
- It tags the commit the checks ran on, and never moves or reuses a tag, because the Go module proxy caches each version for good.
- The checks include `scripts/check chart`, which stops the release when `results.json` names no release, or another commit than its tag's, or when a README chart link is out of date.
  It cannot ask for the newest release there, since CI never reruns the benchmark: the charts are remeasured on a machine after a release, where the check does ask for the newest.
- Each binary job skips a file the release already holds, so running the workflow again finishes a release without duplicating it.

## Code style

Canon is written in Go with these dependencies:

- `github.com/pelletier/go-toml/v2` reads the rules file.
- `golang.org/x/sys` holds the Go project's own system calls for opening files on each platform.
- `github.com/whaaaley/treescan` parses source with tree-sitter's C runtime, compiled in one file with its walk over each tree, and the tree-sitter grammar of each language code patterns parse comes through its own Go module.
  Nothing is copied into the repository: a language joins when its grammar publishes a usable Go module.

How the code is kept:

- All system calls sit in files named for their platform, such as `src/cli/read_hot_unix.go` and `src/cli/read_hot_windows.go`.
- `scripts/check lint` checks formatting with `gofmt` and runs `go vet` and exhaustive.
- Each package's enum types live in its `types.go`, and `rules.Load` turns each string from `canon.toml` into one of them once.

## Unsupported

These features were proposed and decided against:

- **Import checks, and languages canon does not parse.** Canon matches code patterns on syntax trees in its eleven languages, and checks plain text, paths and values in any file type.
  Import graphs and other languages' syntax belong in tools that parse them, such as [ast-grep](https://ast-grep.github.io/) or [Semgrep](https://semgrep.dev/).

## Common issues

**`go install github.com/whaaaley/canon@latest` installs an older version.** The Go module proxy can take a while to learn about a new release.
Install the version by name, such as `go install github.com/whaaaley/canon@v0.7.8`, or try again later.

**`canon check` says `does not parse as go` of a file that compiles.** The file uses syntax newer than its language's tree-sitter grammar.
The newest Go grammar, v0.25.0, knows neither `new(1)`, a `new` given a value, nor a method with type parameters, as `func (t T) M[P any]()`.
Until the grammar knows it, leave the file out with a `!` pattern in the rule's `paths`, or hold it with a `regex` pattern.

## License

Canon is released under the [MIT license](LICENSE), copyright 2026 Dustin Dowell.
