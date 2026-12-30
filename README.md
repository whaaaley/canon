<h1 align="center"><img src="assets/canon-header-even.svg" alt="canon (n.): the body of rules a house writes for itself and is held to."></h1>

<p align="center">
  <a href="https://github.com/whaaaley/canon/actions/workflows/release.yaml"><img src="https://github.com/whaaaley/canon/actions/workflows/release.yaml/badge.svg" alt="Release"></a>
  <a href="https://pkg.go.dev/github.com/whaaaley/canon"><img src="https://pkg.go.dev/badge/github.com/whaaaley/canon.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License: MIT"></a>
</p>

**Write down how your project works, and your coding agent is told when it breaks a rule.**

Canon is a rule checker for coding agents.
Canon checks a project's rules against each other from the rules alone, and against the files.
An agent that breaks a rule the project wrote down is told which rule and why, and most pairs of rules that cannot both hold are caught before any file is read.

Rules live in one file, `canon.toml`, or split across a `.canon/` folder of `.toml` files.
Each rule targets a set of paths (such as `src/**`) and states checks across three domains: Text, Value, and Path.
Because each check defines a set of allowed texts, values, or paths, canon proves most clashes from `canon.toml` alone, without reading any file ([some rules](docs/fix-a-clash.md) also need the files, such as those gated by `if` or `unless`):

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
`canon check` is deterministic: the same rules and files give the same output.

Canon is meant to be run by an AI agent in a loop.
Canon checks `canon.toml` as written, so review edits to `canon.toml` to make sure an agent did not loosen a rule to pass.

## Quick start

### Install

With [Go](https://go.dev/dl/) 1.21 or later and a C compiler, run:

```sh
go install github.com/whaaaley/canon@latest
canon --version
```

If the second line says `command not found`, add Go's bin folder, usually `~/go/bin`, to your `PATH`.

Without Go, download canon for Linux, macOS or Windows from the [latest release](https://github.com/whaaaley/canon/releases/latest).
These programs are unsigned: macOS opens one after **Open Anyway** in System Settings, under Privacy & Security, and Windows after **Run anyway**, again for each new version.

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

[Start here](docs/start.md) goes on from there, and leads to everything else a rule can say.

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
        and uses. Canon refuses when both exist.

    <path>.toml
        A shared rules file that uses names by its path inside the
        project, checked with the project's own rules.

```

## What it does

Canon needs no version control.
It checks the tree under the folder containing `canon.toml` or `.canon/`, skips ignored paths and symlinks, and reports invalid rules, conflicts, stale patterns, and file violations.

- [Text](docs/check-text.md): what files say, as plain text, a regular expression or code, and values that two files share.
- [Files](docs/check-files.md): which files and folders must or must not exist, one beside another included, and that a README's project structure shows what is there.
- [Settings](docs/check-settings.md): that rules on one setting agree, and that a JSON or TOML config file meets them.
- [Clashes](docs/fix-a-clash.md): two rules that no text file could ever meet together, found from the rules alone.
- [Organizing rules](docs/organize-rules.md): several rules files, rules shared between projects, skipped folders and exceptions.
- [Reference](docs/reference.md): every command, key and operator, and what to do about the common problems.

Each part under `lib/` has a rule in `.canon/structure.toml` stating its goal and, as rejected options, what it leaves out on purpose; `canon show lib/<part>/<part>.go` prints it.

## Performance

The charts time canon against alint and ast-grep at the versions they name.
[Run the benchmarks](docs/run-the-benchmarks.md) explains how to time canon, find what takes the time, and draw the charts again.
[What keeps canon fast](docs/about-speed.md) explains each technique behind it.
[Compared with others](#compared-with-others) sets out what each of them checks beyond that.

### Time

<img src="results-time.svg?v=83f013e" width="100%" alt="Time of canon, alint and ast-grep on each workload">

All three tools run the same nine shared text checks on the first two workloads.
Only canon and ast-grep match patterns over syntax trees, so alint has no row on the last two, which run three code patterns over 10,000 generated Go files.
Time is the wall time of one whole run, from start to exit, and memory is that run's peak, each the median of the runs the chart names.
They were measured on Linux, with 12 processors and few other programs open.

- Text checks: on 10,000 generated Go files, canon takes 47.5 ms, against alint's 152.9 ms and ast-grep's 377.4 ms.
  On the small copy of this repository, canon takes 10.6 ms and alint 14.0 ms.
- Code patterns: canon skips files that lack a pattern's words without parsing them, in 31.4 ms against 354.9 ms for ast-grep.
  When every file must be parsed, it is too close to call: 321.2 against 335.7 ms.

### Memory

<img src="results-memory.svg?v=83f013e" width="100%" alt="Peak memory of canon, alint and ast-grep on each workload">

Canon peaks at 11.8 MiB running the text checks on the generated files, against alint's 19.3 MiB and ast-grep's 17.2 MiB.
Parsing every file for the code patterns, it peaks at 10.8 MiB against ast-grep's 14.0 MiB.

### Size

<img src="results-size.svg?v=8e6c0e2" width="100%" alt="Lines of code of canon, alint and ast-grep">

`scripts/loc.sh` counts each project's lines of code, program and tests apart, without blanks, comments or generated code, at the versions the other charts time.
Canon covers most of what the other two check, and adds clash detection, as [Compared with others](#compared-with-others) sets out, yet it is under a twentieth of alint's size and under a third of ast-grep's.
Canon stays small enough for one person to read through and review in full.

### Limits the code works around

Canon's code holds no comments but upstream URLs, so the Go facts that shape it live here.

- Go's `regexp` skips ahead only to a literal a pattern starts with, so canon searches for a text a pattern needs anywhere in it before running the pattern.
- Go's `regexp` reads each invalid UTF-8 byte as U+FFFD, so a claim whose value holds U+FFFD is never tested as a plain literal, and no literal holding U+FFFD is used to skip a file.
- Under `(?i)`, `k` and `s` also match the Kelvin sign and the long s, which are not ASCII, so a case-folded skip-ahead literal uses only an ASCII span without `k` or `s`.
- `unix.Openat` copies each file name into a C string, and Windows' `NtCreateFile` into a UTF-16 string, the one allocation per file canon cannot avoid.

## Compared with others

[Alint](https://github.com/asamarts/alint) and [ast-grep](https://ast-grep.github.io) do other things than canon, and `scripts/compared` tries each row:

```
                             Canon                   alint                ast-grep
Rules written in             TOML                    YAML                 YAML
Forbidden text               yes                     yes                  yes
Required text in every file  yes                     yes                  a rule for what lacks it
File and folder presence     yes                     yes                  no
Patterns over syntax trees   11 languages            no                   yes
Finds rules that clash       yes, in text and value  no                   no
Rules tested by samples      on each check           with alint test      with ast-grep test
Settings in config files     JSON, TOML              JSON, TOML, YAML     JSON, YAML
Fixes files                  no                      yes                  yes
Bundled rulesets             no                      yes                  no
Output formats               text                    eight, with SARIF    text, JSON, GitHub, SARIF
```

Canon finds a clash from the rules alone, before any file breaks one. Its samples cover every regular expression and code pattern, and it reads single values from settings files.

## Prior art

- [Konsistent](https://github.com/vercel-labs/konsistent) states a repository's layout as conventions over path patterns with captures, such as "every component has a test beside it".
  Canon's Path checks cover its layout features, including captures, file and folder constraints and gates on which paths exist, and add text and value checks and static clash detection.
- [Minimatch](https://github.com/isaacs/minimatch) and [picomatch](https://github.com/micromatch/picomatch) set what a glob means.
  Canon's [glob test vectors](lib/glob/testdata/vectors.tsv) are cases both agree on, including `src/**` matching `src` itself.

## Project structure

```
main.go                  entry point, passes arguments to cli.Run
src/
  engine/                compares rules over code, text, values and paths, importing only lib/
  rules/                 reads canon.toml or .canon/ and checks its schema
  files/                 lists non-ignored files in the tree
  check/                 evaluates rules against the tree
  cli/                   check, show, uncovered and help commands
  testtree/              temporary-folder helpers for tests
  compare/               benchmark comparing canon against alint and ast-grep
lib/                     parts that know nothing of canon, each tested on its own
  pool/                  worker pool: each worker owns its state, results keep input order
  safe/                  Do: a panic comes back as an error
  guide/                 hint, skill and next lines for agents, and exit codes 0, 1 and 2
  glob/                  glob patterns with named captures, without regexp in common shapes
  prefilter/             Go regexp run only where a text every match needs appears
  shown/                 a path as a person should see it, quoted if a character doesn't print
fixtures/
  path/                  passing and breaking trees for Path checks
docs/
  start.md               a first rule, and where to read on
  check-text.md          rules on what files say
  check-files.md         rules on which files exist
  check-settings.md      rules on settings
  organize-rules.md      several files, shared rules, exceptions
  fix-a-clash.md         what to do about two rules that clash
  run-the-benchmarks.md  timing canon, and drawing the charts
  reference.md           every command, key and operator, and the common problems
  about-speed.md         what keeps a check fast
SKILL.md                 agent skill for writing rules and running canon check
AGENTS.md                links to this README, for coding agents
CLAUDE.md                links to this README, for Claude Code
.canon/                  canon's own rules, split by topic, its folder layout included
.canon-shared/           the canon rules shared word for word with the sibling projects
.hooks/                  the maintainer's Git hooks
.parity/                 which files canon keeps in step with its sibling projects
countersign.toml         the checks and hooks only the maintainer may approve changes to
.gitattributes           checks every text file out with LF line endings, on every platform
results.json             benchmark measurements
results-time.svg         the time chart, drawn from results.json
results-memory.svg       the peak memory chart, drawn from results.json
results-size.svg         the lines-of-code chart, written by scripts/loc.sh
assets/                  README header graphic
scripts/
  check                  runs the checks below
  bench-compare.sh       times canon against alint and ast-grep
  compared               tries each row of the comparison table
  loc.sh                 draws results-size.svg
.github/workflows/       the checks, the file names, and the release of main after them
```

## Testing instructions

Run each check from the repository's root:

```sh
scripts/check lint       # gofmt, go vet, exhaustive, and the size chart
scripts/check test       # go test on every package, so every language's tests run
scripts/check coverage   # that every statement in lib/ is covered
scripts/check decisions  # canon's own rules
scripts/check github     # the page on GitHub, with gh
scripts/check bce        # that no hot file has more bounds checks than it pins
scripts/check chart      # that results.json and the README's charts are the newest
```

When `lint` names `results-size.svg`, the chart shows another line count than the files have: `scripts/loc.sh` draws it again.
[Dogtag](https://whaaaley.github.io/dogtag/) holds each name to Conventional Files, and `names.yaml` runs it on every push: `go run github.com/whaaaley/dogtag@v0.5.0`.
[Exhaustive](https://github.com/nishanths/exhaustive) fails a `switch` on one of canon's enum types that leaves out a value.
Tests that need files build them in temporary folders. The Path checks also run every case in `fixtures/path`, and `lib/glob` every vector in `lib/glob/testdata`.
`chart` fails unless `results.json` measures the newest release tag at the commit it points at, and each chart's address in the README names the latest commit that changed its SVG. It needs the full Git history.
A GitHub page passes with a description of 115 to 140 characters, a website, at least five topics including `go`, and the README's badge block.

## Releases

`.github/workflows/release.yaml` runs [cadence](https://github.com/whaaaley/cadence), at the version it pins, once the checks pass:

- Cadence numbers the release from the Conventional Commits since the newest one: before 1.0.0 a `feat` or a breaking change raises the minor version, and anything else the patch.
- It tags the commit the checks ran on, and never moves or reuses a tag, because the Go module proxy caches each version for good.
- The checks include `scripts/check chart`, which stops the release when `results.json` names no release, or another commit than its tag's, or when a README chart link is out of date.
  It cannot ask for the newest release there, since CI never reruns the benchmark: the charts are remeasured on a machine after a release, where the check does ask for the newest.
- Each binary job skips a file the release already holds, so a second run adds only those it lacks.
  Choose **Re-run failed jobs** for it, which works after a newer release too: **Re-run all jobs** asks cadence again, and it refuses a commit older than the newest release.

## Code style

Canon is written in Go with these dependencies:

- `github.com/pelletier/go-toml/v2` reads the rules file.
- `golang.org/x/sys` holds the Go project's own system calls for opening files on each platform.
- `github.com/whaaaley/treescan` parses source with tree-sitter's C runtime, compiled in one file with its walk over each tree. Each language's tree-sitter grammar comes through its own Go module.
  Nothing is copied into the repository. A language joins when its grammar has a Go module.

How the code is kept:

- All system calls sit in files named for their platform, such as `src/cli/read_hot_unix.go`.
- `scripts/check lint` checks formatting with `gofmt` and runs `go vet` and exhaustive.
- Each package's enum types live in its `types.go`, and `rules.Load` reads each from `canon.toml` once.

## Unsupported

These features were proposed and decided against:

- **Import checks, and languages canon does not parse.** Canon matches code patterns on syntax trees in eleven languages, bash, c, css, go, html, json, python, rust, tsx, typescript and yaml, and plain text, paths and values in any file.
  Leave import graphs and other languages to [ast-grep](https://ast-grep.github.io/) or [Semgrep](https://semgrep.dev/).

## Common issues

**`go install github.com/whaaaley/canon@latest` installs an older version.** The Go module proxy can take a while to learn about a new release.
Name the version instead of `@latest`, such as `@v0.7.8`.

**Canon refuses code patterns.** It was built without a C compiler, or with `CGO_ENABLED=0`. Every other check still runs.
Install a C compiler and run `go install` again.

**`canon check` says `does not parse as go` of a file that compiles.** The file uses syntax newer than its language's tree-sitter grammar.
The newest Go grammar, v0.25.0, knows neither `new(1)`, a `new` given a value, nor a method with type parameters, as `func (t T) M[P any]()`.
The newest TypeScript grammar, v0.23.2, refuses a file that uses `using` as a value or a parameter, as in `f(using)`: rename the variable there.
Until the grammar knows it, leave the file out with a `!` pattern in the rule's `paths`, or hold it with a `regex` pattern.

## License

Canon is released under the [MIT license](LICENSE), copyright 2026 Dustin Dowell.
