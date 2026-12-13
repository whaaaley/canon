<h1 align="center"><img src="logos/canon-header-even.svg" alt="canon (n.): the body of rules a house writes for itself and is held to."></h1>

<p align="center">
  <a href="https://github.com/whaaaley/canon/actions/workflows/release.yaml"><img src="https://github.com/whaaaley/canon/actions/workflows/release.yaml/badge.svg" alt="Release"></a>
  <a href="https://pkg.go.dev/github.com/whaaaley/canon"><img src="https://pkg.go.dev/badge/github.com/whaaaley/canon.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License: MIT"></a>
</p>

Canon is a typed rule checker for coding agents.
Canon checks a project's rules against each other through a type system, not just against files directly.

<img src="results.svg" width="100%" alt="Time and peak memory of canon, alint, Archgate and konsistent on shared checks">

A project's rules are the choices it holds itself to, such as "use SQLite", "return errors instead of panicking" or "every component has a test beside it".
Canon reads them from one file, `canon.toml`, where each rule is data that `canon check` tests.

Each rule lists the paths it applies to as patterns, such as `src/**` for everything under `src/`, and states typed checks in three domains: Text, Value, and Path.
Because each check is typed data rather than free prose, Canon's type system can prove whether two rules contradict each other from the rules alone, before checking any file:

- Text: what the files say, such as `{ op = "not contains", value = "panic(" }`;
- Value: a named setting checked for consistency across rules (without reading files), such as `{ key = "test.coverage", op = ">=", value = 80 }`;
- Path: which files exist, such as `exists = ["src/${name}.test.ts"]` beside each `src/{name}.ts`.

For example, this rule keeps `panic(` out of the code under `src/`:

```toml
[[rule]]
title = "Return errors instead of panicking"
paths = ["src/**"]
claims = [{ op = "not contains", value = "panic(" }]
```

If `src/run.go` holds `panic(`, `canon check` prints the problem and exits 1:

```
"Return errors instead of panicking": not contains "panic(" is held by src/run.go
```

`canon check` reports three kinds of problem:

- two rules that clash, such as one requiring coverage of at least 80 and another, on the same files, allowing at most 50, found from the rules alone;
- a rule the files break, such as a rule saying no file holds `panic(` while `src/run.go` does;
- a stale rule, whose paths match nothing because the files were moved or deleted.

No language model is involved.
`canon check` compares data by fixed rules, so the same rules and files always give the same problems.
Canon does not read a rule's prose.

Canon is meant to be run by an AI agent in a loop, such as from [saga](https://github.com/whaaaley/saga): run `canon check`, fix each problem it reports, and run `canon check` again until it passes.
An agent could also make the check pass by loosening the rules, and canon checks the rules as written, so a change to `canon.toml` needs a person to read it, in review or in the harness running the agent.

## Background

A project that writes its decisions down, as architecture decision records or another list, ends up with a long document that people read and judge by eye.
As it grows, two problems go unnoticed.
First, a new rule can contradict an older one that still stands.
That happens when whoever writes the new rule, a person or an agent searching the list, misses the older one.
Second, an old rule can keep naming files that were moved or deleted, so it governs nothing while still reading as a rule.
Nothing fails in either case, so the rules drift away from the project without anyone noticing.
Canon turns both problems into a check that fails.
Each rule states its paths as patterns and what it requires as data.
`canon check` then reports rules that clash, rules the files break, and patterns that match nothing.

Each rule is edited in place when the project changes its mind, and keeps the options it turned down in its `rejected` list, so the file holds the rules that stand today and why each one won.

## Install

Canon is a single Go program that builds and runs on Linux only.
Canon opens each governed file through `openat` with symlinks refused, a system call Go's `syscall` package does not provide on macOS or Windows, so `go install` fails there.

1. Install canon with the Go version `go.mod` names, or later:

   ```sh
   go install github.com/whaaaley/canon@latest
   ```

2. `go install` puts `canon` in Go's bin folder, usually `~/go/bin`, which needs to be on your `PATH`.
   To check, run `canon check` in a folder with no `canon.toml`.
   Canon prints `canon: canon.toml not found`, which means canon is installed.

## A first run

1. Write `canon.toml` with `version = 3`, the `ignore` and `uses` lists, a `[keys]` table and your first rules, as [The rules file](#the-rules-file) shows.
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
    Canon reads canon.toml in the current folder and reports each
    pair of rules that clash, each rule the files break, and each rule
    whose paths match nothing, one problem per line. No language model
    is involved: the same rules and files always give the same problems.
    Every run except canon help and a successful canon show ends
    with a hint: line and a next: line for an agent.

COMMANDS
    check
        Read the rules and print one line per problem.

    show <path>...
        Print each rule whose paths match any of the given paths, one
        line per rule as its quoted title.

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

This section lists exit codes, the lines canon prints for agents, the file's format, the three categories, which paths a pattern matches, how rules clash, and every problem `canon check` reports.

### Exit codes and refusals

- `0`: for `canon check`, no problems; for `canon show`, the output was printed; for `canon help`, the page was printed.
- `1`: `canon check` found problems, each printed on its own line.
- `2`: canon refused to run, printing why:
  - an unknown command or extra argument: `usage: canon check | canon show <path>... | canon help`;
  - `canon.toml` is missing: `canon: canon.toml not found`;
  - `version` is not 3: `canon: canon.toml has version <v>, and this canon reads version 3`;
  - `uses` is not empty: `canon: uses is reserved and must be empty`;
  - `canon show` on a `canon.toml` with schema problems: `canon: <first problem>`;
  - `canon.toml` or the project folder cannot be read: `canon: <reason>`.

### Guidance for agents

Every run except a successful `canon show` and `canon help` ends with lines for an agent reading the output:

- `hint:` what the result means;
- `next:` the command or action to take next.

A successful `canon show` prints only its output, since a script reads it.
The `hint:` and `next:` lines say only what to do.
For example, a failed check's `next:` line says to fix each problem printed above it.

### The rules file

`canon.toml` starts with its version, two lists and a `[keys]` table, then one `[[rule]]` table per rule:

```toml
version = 3
ignore = [".git/**", "build/**"]
uses = []

[keys]
"db.engine" = { scope = "project", values = ["sqlite", "postgres"] }
"test.coverage" = { scope = "file" }

[[rule]]
title = "Use SQLite for storage"
paths = ["src/**", "!src/generated/**"]
rules = [
  { key = "db.engine", op = "=", value = "sqlite" },
  { key = "test.coverage", op = ">=", value = 80 },
]
claims = [{ op = "not contains", value = "panic(" }]
body = """
Store application data in SQLite and keep coverage at 80% or more.
"""

[[rule.rejected]]
option = "Postgres"
why = """
The app runs as a single binary with no external database to operate.
"""
```

- `title` names the rule in a few words, unique in the file.
- `paths` lists the patterns of the paths the rule is about, at least one; a pattern starting with `!` removes paths, as [Which paths a pattern matches](#which-paths-a-pattern-matches) describes.
- `kind` is `"file"` or `"dir"`, and limits `paths` to files or to folders; without it `paths` matches both.
- `claims` is a list of Text checks, each `{ op, value }`, as [Text](#text) describes.
- `rules` is a list of Value checks, each `{ key, op, value }`, on a key in `[keys]`, as [Value](#value) describes.
- `forbidden`, `exists`, `absent`, `if` and `unless` are the Path checks, as [Path](#path) describes.
- `rejected` lists the options the rule turned down, each a `[[rule.rejected]]` table of `option` and `why`, kept when the rule is edited; `why` is a multi-line string, one sentence per line.
- `body` is free text of any length, written as a multi-line string, which canon never reads.

A rule holds at least one check: a claim, a value rule, `forbidden`, `exists` or `absent`.
A rule with none states nothing canon can check, and `canon check` reports it.
`canon check` reports a problem for any other key, a value of the wrong type, or a missing `title` or `paths`.
A TOML syntax error names the line number, and a schema problem names the key and, when known, the rule's quoted title.

`[keys]` names every setting a value rule may use, each with a `scope` of `file` or `project` and, optionally, the `values` it allows.
`ignore` lists patterns of paths no rule governs.
`uses` is reserved for shared rule sets and must be empty.
`version` is the file format's version, an integer, which is 3 today.
Canon refuses a file with any other version, or none, and exits 2.
`ignore` and `uses` are required arrays of strings, and `[keys]` is a required table, all before the first `[[rule]]`, as TOML requires of top-level keys.
Any other top-level key is a problem.

A rule is changed by editing it in place.
When an edit turns an option down, the option and why go into the rule's `rejected` list, so the file keeps what each rule replaced without keeping the replaced rules.

### Text

A claim is a TOML table of `op` and `value`, stating what the governed files hold:

| op | value | holds when |
| --- | --- | --- |
| `contains` | text | some governed file contains it |
| `not contains` | text | no governed file contains it |
| `matches` | regular expression | some governed file matches it, where `^` and `$` match at every line boundary |
| `not matches` | regular expression | no governed file matches it |

A rule's claims are tested against the regular files its `paths` match.
Folders are ignored, regular expressions use Go's RE2 syntax, a `contains` or `matches` claim passes once any governed file holds it, and a `not contains` or `not matches` claim fails naming every governed file that holds it:

```
"Run canon check": contains "canon check" is held by no governed file
"No panic": not contains "panic(" is held by src/run.go, src/cli.go
```

A required claim whose pattern no text can match, such as `matches "^a^"`, is reported on its own as `"No empty match": matches "^a^" can hold on no file`.

### Value

A value rule is a TOML table of `key`, `op` and `value`.
Each value rule allows a set of values for its key:

| op | value | allows |
| --- | --- | --- |
| `=` | text, number or bool | exactly that value |
| `!=` | text, number or bool | every value but that one |
| `<`, `<=`, `>`, `>=` | number | numbers below, at or below, above, or at or above it |
| `in` | non-empty list of one type | one of the listed values |
| `not in` | non-empty list of one type | none of the listed values |

When the key lists `values`, each rule is first narrowed to those values.
For example, on a `db.engine` key that allows only `sqlite` and `postgres`, the rules `!= "sqlite"` and `!= "postgres"` clash.
Numbers are integers or finite floats, compared exactly over all real numbers.
So `1` and `1.0` are one number, and no number is both `< 80` and `>= 80`.

A key's `scope` says which value rules are compared:

- `file`: for each path, the value rules on the key from every rule governing that path.
- `project`: every value rule on the key, wherever its rule's paths sit.

Every value rule in a rule applies to every path the rule governs.
A choice that differs by path is written as two separate rules.
A key reads no file: its value rules are compared with each other, which is a check, even though no file holds the setting.

### Path

The Path fields state which paths exist beside each path `paths` matches.
`paths` may hold captures: `{name}` matches one segment of `[a-zA-Z0-9_-]+` characters and binds it, the same name twice must bind the same segment, and `{name:matches(re)}` also requires the segment to match the unanchored RE2 pattern `re`.
A target in `exists`, `absent`, `if` or `unless` names a path with `${name}` for a bound segment, or `${name:pascal}` for it in PascalCase (splitting on `-` and `_`, so `user-card` and `user_card` become `UserCard`).
When a rule lists multiple positive `paths` patterns, every positive pattern must bind each capture its targets reference.

| field | value | holds when |
| --- | --- | --- |
| `forbidden = true` | bool | no path `paths` matches exists |
| `exists` | list of targets | for each match, every target exists |
| `absent` | list of targets | for each match, no target exists |
| `if` | list of targets | the rule applies to a match only when every target exists |
| `unless` | list of targets | the rule applies to a match only when no target exists |

For example, this rule needs a test beside every component except an area's index:

```toml
[[rule]]
title = "Test every component"
paths = ["src/{area}/{name}.tsx", "!src/{area}/index.tsx"]
exists = ["src/${area}/${name}.test.ts"]
```

And this one keeps migrations out of every package that has no schema:

```toml
[[rule]]
title = "Migrations live beside a schema"
paths = ["src/{name}"]
kind = "dir"
unless = ["src/${name}/schema.ts"]
absent = ["src/${name}/migrations"]
```

This one needs a nav component beside each AI provider's folder, turning the folder's name into PascalCase:

```toml
[[rule]]
title = "Each AI provider has a nav"
paths = ["src/providers/{provider:matches(ai$)}"]
kind = "dir"
exists = ["src/nav/${provider:pascal}Nav.tsx"]
```

For `src/providers/openai`, the target is `src/nav/OpenaiNav.tsx`, and a folder such as `src/providers/stripe` is not matched, since its name does not end in `ai`.

Canon lists files rather than empty folders, so a folder counts as existing only when at least one file sits under it.
An `exists` target naming a folder therefore passes once any file lies inside that folder.
Each failure names the rule, the match and the target:

```
"Test every component": src/ui/card.tsx needs src/ui/card.test.ts
"No CI workflows": .github/workflows/ci.yml is forbidden
"Migrations live beside a schema": src/billing needs src/billing/migrations absent
```

### Which paths a pattern matches

A pattern matches paths under the folder holding `canon.toml`, at any depth, as paths relative to that folder.
`*` matches within one path segment, `**` matches any number of segments, and `?` matches one character other than `/`.
A trailing `/**` also matches the folder itself, so `src/**` matches `src`, as minimatch and picomatch do.
A pattern starting with `!` removes the paths it matches from what the rule's other patterns match.
`{name}` and `{name:matches(re)}` are captures, as [Path](#path) describes.
Every other character, `[` and `]` included, matches only itself.

A path matching any pattern in the top-level `ignore` list never counts, so a project lists `.git/**` there to leave out its git folder.
Canon never follows a symlink, so a symlink is governed by no rule, whatever its target.
`canon check` reads each file a claim tests, and reports a file larger than `fileLimit` in `src/cli/cli.go` as `<path>: cannot read: larger than the file limit` instead of reading it.
When a path holds invalid UTF-8 or a non-printable character, canon prints it written in Go's quoted form, as `"a\nb.go"`, so each problem stays on one line.
Canon needs no version control.

A rule whose `paths` match no path of its `kind` is stale, and reported as `"No old files": src/old/** matches no file`, or `matches no folder` for `kind = "dir"`.
A `forbidden` rule and a rule with an `absent` list are never stale, since their point is that nothing matches.

### Clashes

A clash is two rules that no files could satisfy together, found from the rules alone, so a clash shows before anyone writes the files.
Every clash line names the rules and an example: a text, a path or the values each rule allows.
A rule with several value rules on the key lists them joined by `and`, as `"Coverage range" allows >= 80 and <= 90`.

Two rules are compared only when neither has `if` or `unless`.
A gate that is off on the tree makes every rule under it pass, so gated rules are left to the check against the tree.

- **Text against Text.** A required claim (`contains`, `matches`) and a forbidden claim (`not contains`, `not matches`) clash when every text the required claim accepts is one the forbidden claim bans, and every path the required rule governs is governed by the forbidden rule.
  A required claim holds as long as some governed file holds it, so the required rule's paths must lie inside the forbidden rule's, not merely overlap them.
  The paths are compared as patterns, without the files: two rules on `src/**` and `src/*.go` clash even in a project holding no `.go` file yet.
  For example, `contains "foo"` and `not matches "f.o"` clash, while `contains "foo"` and `not contains "bar"` do not.
- **Two forbidden claims** never clash, since a file holding neither meets both.
- **Two required claims** never clash on a pattern matching more than one path, since two files can each hold one.
- **Value against Value.** Value rules on one key clash when no single value is allowed by all of them, compared all together, since three rules can rule out every value even when no two of them do.
  A `project` key is compared from the rules alone.
  A `file` key is compared from the rules alone when one rule's paths lie inside the paths of every other rule on that key, all of those rules share the same `kind`, and none uses a `!` pattern.
  Otherwise canon checks the key on each matching path in the tree.
- **Path against Path.** An `exists` target clashes with a `forbidden` rule, or with an `absent` list of the same rule, when every path the target can name is one the other bans, and the banning rule has no `kind`.
  An `exists` target can be met by a file or by a folder holding one, so a ban limited to one kind is not compared.

A clash line reads:

```
Conflict: "Codex review" and "No agent flags" cannot both hold on src/review.go: "Codex review" contains "--agent codex" requires "--agent codex", which "No agent flags" not matches "--agent \\w+" forbids
Conflict: "High coverage" and "Low coverage" cannot both hold for test.coverage on src/reports/daily.go: "High coverage" allows >= 80, "Low coverage" allows <= 50
Conflict: "Use SQLite" and "Use Postgres" cannot both hold for db.engine across the project: "Use SQLite" allows = "sqlite", "Use Postgres" allows = "postgres"
Conflict: "Test every component" and "No test files" cannot both hold: "Test every component" needs src/ui/card.test.ts, which "No test files" forbids
```

Paths that share the same clashing group of rules are merged onto one line.
Three or more rules are named as `"Rule A", "Rule B" and "Rule C" cannot all hold`, and a rule clashing with itself as `"Rule A" cannot hold`.

Each comparison is sound: canon never reports a clash files could satisfy.
Where an exact comparison is not built yet, canon compares less and may miss a clash; each known miss is listed here:

- an `exists` target ignores any `matches(...)` filter on its captures, which widens the target and can only hide a clash;
- an `exists` target treats a repeated capture as independent segments and `${name:pascal}` as any segment, which widens the target and can only hide a clash; when a `forbidden` or `absent` pattern uses either, canon skips the comparison;
- a `forbidden` rule or an `absent` list whose rule has a `kind` is not compared with an `exists` target;
- a `forbidden` rule or an `absent` list whose rule has `!` patterns is not compared, with a warning;
- a Text pair where either rule's paths hold a `!` pattern is not compared;
- two required claims on one literal path, where one file must hold both, are not compared;
- an `exists` target in one rule against an `absent` list in another is not compared, since the two rules' captures bind apart;
- a pair whose search hits the fixed limits in `src/engine/text/machine.go` (`stateLimit` on states visited or `workLimit` on the steps it takes) is skipped without failing; canon prints `warning: "Codex review" and "No agent flags" were not decided within the search limit` instead.

Two `contains`-style claims, `contains` against `not contains`, need no search: they clash exactly when the forbidden text is part of the required text.
Any other Text pair first searches for the shortest text the required claim accepts, and is settled by that text when the forbidden claim does not hold it.
Only a pair that test leaves open is searched in full.

### What it checks

`canon check` reports:

- two rules with the same title;
- a file that is not valid TOML, an unknown key, a value of the wrong type, or a missing required field;
- a regular expression that does not compile, in a claim or a capture;
- a value rule whose key is not in `[keys]`, or whose `op` is not an operator;
- a value rule whose value has the wrong type for its operator, is outside the key's `values`, or is `inf`, `-inf` or `nan`;
- a claim whose `op` is not one of the four, or whose value is not text;
- a target naming a capture its rule's `paths` do not bind;
- a rule with no check;
- a rule whose paths match nothing, as [Which paths a pattern matches](#which-paths-a-pattern-matches) describes;
- two rules that clash, as [Clashes](#clashes) describes;
- a `matches` claim whose pattern no text can match;
- a claim the governed files break;
- a Path check the tree breaks.

While any schema problem remains (invalid TOML, unknown keys, bad types, invalid regexes, or unbound captures), `canon check` stops after reporting those and skips clash, stale, and file checks.

## Performance

The chart at the top times canon against [alint](https://github.com/asamarts/alint), [Archgate](https://cli.archgate.dev) and [konsistent](https://github.com/vercel-labs/konsistent), three other tools that check a repository's files and layout against its rules, and records each run's peak memory.
The benchmark runs two suites, each holding only checks every tool in that suite can state:

- **Text and path checks (9 checks):** Canon, alint and Archgate run the same five forbidden-text checks, two required-text checks and two file-existence checks; konsistent is omitted because it does not check plain file text.
- **Path checks (5 checks):** Canon, alint, Archgate and konsistent run the same four file-existence checks and one forbidden-path check.

Each tool gets those checks in its own format: `canon.toml` for canon, `.alint.yml` for alint, a JSON conventions file for konsistent, and for Archgate one ADR whose rules file states each check as the plain test a user would write.
Both suites run on a copy of this repository, reporting median wall time and peak memory per check.
`results.json` holds every median with the fastest and slowest run.

Canon's Value checks and its clashes between rules have no counterpart in alint, Archgate or konsistent, so the chart does not time them.

To run it, install alint, Archgate and konsistent, run `archgate init` in any folder to get the `rules.d.ts` its rules files reference, then from this repository's root:

```sh
scripts/bench "$(command -v alint)" "$(command -v archgate)" <folder>/.archgate/rules.d.ts "$(command -v konsistent)"
```

`scripts/bench` builds canon and `bench/compare` from the working tree.
`bench/compare` copies the repository's tracked files, writes each tool's rules into the copy, warms the file cache with one untimed run, and times `BENCH_RUNS` runs (15 by default).
Each run is its own process, so memory is the process's whole peak, the runtime each tool needs included.

What keeps it fast:

- **Each step worked out once.** The pattern search numbers every set of pattern states it reaches and keeps each step between them, since a search reaches the same set again and again.
- **Small tables.** Steps sit in rows made only when a step reads them, and a set is stored once, found by a hash of its contents.
- **No search where none is needed.** Two `contains` claims are compared directly, a `contains` claim is never searched for whether some text can hold it, and a pair whose required claim's shortest text escapes the forbidden claim is settled by that text alone.
- **A pattern skipped when it cannot match.** A file lacking the literal every match of a pattern needs is never run through the pattern.
- **Each pattern compiled on first use.** A claim's regular expression and search machine are built only once a file or a search needs them.
- **Each path pattern compiled once.** A rule's patterns compile once per run rather than once per file.
- **Each file read once.** A governed file is read into one string sized from the file, tested against every claim on it, and dropped.
- **A small runtime.** Canon runs once and exits, so `main.go` triggers garbage collection sooner than Go's default.
  It also caps Go at two processors because the check runs on one goroutine and extra processors add only garbage-collection thread memory.

## Prior art

Writing rules down is not new; canon's part is checking them against the files and against each other.
Each tool below shaped part of its design, and each entry says which part.

### Structure checkers

- [konsistent](https://github.com/vercel-labs/konsistent) states a repository's layout as conventions over path patterns with captures, such as "every component has a test beside it".
  Canon's Path checks cover konsistent's layout features (`paths`, `!`, captures with `matches`, `haveType`, `haveFiles`, `mustNot`, `if`, and `ifNot`) while adding text checks, value checks, and static clash detection.
- [eslint-plugin-boundaries](https://github.com/javierbrea/eslint-plugin-boundaries) names element types by path patterns with captures.
  Canon's `{name}` captures and `${name}` targets follow the same idea for paths rather than imports.
- [dependency-cruiser](https://github.com/sverweij/dependency-cruiser) writes each rule as a pair of path patterns with a kind such as forbidden.
  A rule's `paths` and its checks follow the same shape: where the rule applies, then what must or must not hold.

### Pattern matching

- [minimatch](https://github.com/isaacs/minimatch) and [picomatch](https://github.com/micromatch/picomatch) set what a glob means.
  Canon's `testdata/glob` vectors are cases both agree on, including `src/**` matching `src` itself.
- Regular-expression intersection decides whether two patterns can both hold.
  Canon builds each pattern as a state machine and searches two machines together for a text one accepts and the other rejects, the same search for text claims and path targets alike.
- [ast-grep](https://ast-grep.github.io/) and [Semgrep](https://semgrep.dev/) match code by its syntax tree.
  Canon's claims are plain text and regular expressions instead, which suit any file type, and syntax-aware rules are left to ast-grep and Semgrep.
- [oxlint](https://oxc.rs/docs/guide/usage/linter.html) overrides apply a rule only to the files a glob matches, the same scoping a rule's `paths` gives.

### Formats and manifests

- [TOML](https://toml.io/) holds the rules, for its multi-line strings, its numbers, and parsers that refuse a malformed file.
- [pre-commit](https://pre-commit.com/) hooks are declared by `id`, `name` and `entry` in a manifest another project references.
  Canon is meant to be run the same way, as a command any harness calls, with no knowledge of the harness.
- `gofmt -l` lists files that differ from the one accepted form and exits without changing them.
  `canon check` reports problems the same way and never rewrites the rules.

## Project structure

The files a reader or contributor needs, from the program outward:

- `main.go`: the program's entry point.
  `main.go` passes its arguments to `cli.Run`.
- `src/engine/`: the three categories, `text/`, `value/` and `path/`, and `engine.go`, which compares rules within and across them.
  `src/engine/` imports nothing outside itself.
- `src/rules/`: reads `canon.toml` and checks its schema.
- `src/files/`: lists the tree.
- `src/check/`: runs the rules against the tree.
- `src/cli/`: the commands.
- `testdata/glob/` and `testdata/fixtures/`: the glob vectors, and a passing and a breaking tree for each Path check.
- `scripts/check`: runs the lint and test checks below, and `decisions` checks canon's own rules.
- `scripts/hooks/post-commit`: a git hook that runs `parity check --skip-missing` after each commit, used once `git config core.hooksPath scripts/hooks` points git at it.
- `parity.answers.json`: the reasons for each difference [parity](https://github.com/whaaaley/parity) finds between canon and parity, which canon follows as its template.
- `scripts/bench`, `bench/compare/` and `results.json` and `results.svg`: the benchmark and the chart shown in [Performance](#performance).
- `chapters/` and `sagas/`: Canon is developed with [saga](https://github.com/whaaaley/saga), a harness that runs work as ordered steps each passed by a check or a review.
  `chapters/` and `sagas/` hold the steps that build canon.
- `canon.toml`: canon's own rules, its folder layout included.
- `SKILL.md`: the rules an agent follows when it uses canon.
- `AGENTS.md` and `CLAUDE.md`: links to this README, for agents that look for those names.
- `tools.config.json`, `scripts/review` and `scripts/build`: saga's settings and the scripts that hand steps to the reviewer and builder.
- `.github/workflows/check.yaml`: runs the lint and test checks on pull requests and releases.
- `.github/workflows/release.yaml` and `scripts/ci/create-release.sh`: on every push to `main`, run the checks, then publish a GitHub release, which is what `go install github.com/whaaaley/canon@latest` installs.

## Testing instructions

Run each check from the repository's root:

- `scripts/check lint` checks formatting with `gofmt` and runs `go vet`.
- `scripts/check test` runs `go test ./...`.
  Tests that need files build them in their own temporary folders, and the Path checks also run every case in `testdata/fixtures` and every vector in `testdata/glob`.
- `scripts/check decisions` runs `canon check` on canon's own rules.

## Code style

Canon is written in Go with one dependency, `github.com/BurntSushi/toml`, which reads the rules file.
The code is formatted by `gofmt` and checked by `go vet`, which `scripts/check lint` runs.

## Unsupported

These features were proposed and decided against:

- **Language-specific AST or import checks.** Canon checks paths, plain text, and typed value rules across any file type.
  Syntax-aware and import or export checks stay in tools that parse that language.
- **A built-in seal or request workflow.** Canon checks `canon.toml` as written with no state folder or keys.
  Gating edits to `canon.toml` belongs in code review or the harness running the agent.
- **Migration from earlier formats.** Canon reads format version 3 only and refuses older formats rather than carrying legacy readers.

## Common issues

**`canon: canon.toml has version 2, and this canon reads version 3`.** The file was written for an earlier canon, and canon reads version 3 only.
Rewrite it as version 3 by hand, as [The rules file](#the-rules-file) describes.

**`go install github.com/whaaaley/canon@latest` installs a version behind the latest.** The Go module proxy can take a while to learn about a new release.
Install the version by name, such as `go install github.com/whaaaley/canon@v0.2.0`, or try again later.

## License

Canon is released under the [MIT license](LICENSE), copyright 2026 Dustin Dowell.
