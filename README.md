# decide

[![Release](https://github.com/whaaaley/decide/actions/workflows/release.yaml/badge.svg)](https://github.com/whaaaley/decide/actions/workflows/release.yaml)
[![Go Reference](https://pkg.go.dev/badge/github.com/whaaaley/decide.svg)](https://pkg.go.dev/github.com/whaaaley/decide)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

decide is a command-line tool, built for coding agents, that checks a project's decision log.

<img src="results.svg" width="100%" alt="Time and peak memory of decide check on decide's, parity's and saga's decision logs">

A decision log lists the choices a project has made and why, such as "split the code by area" or "test coverage stays at 80% or more".
Many projects keep a decision log as architecture decision records, one markdown file per decision.
decide reads the log from one file, `decisions.toml`, where each decision is data that `decide check` tests.

Each decision lists the files it governs as globs, which are file-path patterns: `src/**` means every file under `src/`.
Each decision then states what it requires as data instead of prose, in one of two forms:

- a rule fixes or limits a named setting, such as `{ key = "test.coverage", op = ">=", value = 80 }`;
- a claim states what the governed files hold, such as `{ op = "not contains", value = "panic(" }`.

For example, this decision keeps `panic(` out of the code under `src/`:

```toml
[[decision]]
id = "D-0001"
title = "Return errors instead of panicking"
files = ["src/**"]
decided_by = "Dustin"
date = 2026-12-10
claims = [{ op = "not contains", value = "panic(" }]
```

If `src/run.go` holds `panic(`, `decide check` prints the problem and exits 1:

```
D-0001: not contains "panic(" is held by src/run.go
```

`decide check` reports three kinds of problem:

- decisions that contradict each other, such as one requiring coverage of at least 80 and another, on the same files, allowing at most 50;
- a claim the files break, such as a decision saying no file holds `panic(` while `src/run.go` does;
- a stale entry, such as a decision whose globs match no file because the files were moved or deleted.

No language model is involved.
`decide check` compares data by fixed rules, so the same log and files always give the same problems.
decide does not read a decision's prose.

decide is meant to be run by an AI agent in a loop, such as from [saga](https://github.com/whaaaley/saga): run `decide check`, fix each problem it reports, and run `decide check` again until it passes.
An agent could also make the check pass by editing the log, so decide remembers the log as you last accepted it.
When anyone, an agent included, changes a decision by hand, `decide check` refuses to run and files a request for the change.
You accept or reject each request with `decide decide`, and `decide check` runs again once every change is settled, as [Trust](#trust) explains.

## Background

A project that records its decisions, as architecture decision records or another log, ends up with a long log that people read and judge by eye.
As the log grows, two problems go unnoticed.
First, a new decision can contradict an older decision that still stands.
That happens when whoever writes the new decision, a person or an agent searching the log, misses the older decision.
Second, an old decision can keep listing files that were moved or deleted, so it governs nothing while still reading as a rule.
Nothing fails in either case, so the log drifts away from the project without anyone noticing.
decide turns both problems into a check that fails.
Each decision states its files as globs and its rule as data.
`decide check` then reports contradictory decisions, and globs that match no file.

## Install

decide is a single Go program that builds and runs on Linux only.
decide opens each governed file through `openat` with symlinks refused, a system call Go's `syscall` package does not provide on macOS or Windows, so `go install` fails there.

1. Install decide with the Go version `go.mod` names, or later:

   ```sh
   go install github.com/whaaaley/decide@latest
   ```

2. `go install` puts `decide` in Go's bin folder, usually `~/go/bin`, which needs to be on your `PATH`.
   To check, run `decide check` in a folder with no `decisions.toml`. decide prints `decide: decisions.toml not found`, which means decide is installed.

## A first run

1. Write `decisions.toml` with `version = 2`, the `unclaimed` and `ignore` lists, a `[keys]` table and your first decisions, as [The log](#the-log) shows.
2. Run `decide check`. On a log decide has never seen, `decide check` refuses with `not pinned yet` and files one request showing the whole log, as [When decide refuses](#when-decide-refuses) describes.
3. Accept that request with `decide decide <id> accept --key <k>`, as [Deciding a request](#deciding-a-request) shows, or with saga's Accept button. decide now remembers the log.
4. Run `decide check` again. It now checks the log, printing each problem on its own line.
5. Fix each problem by changing the governed files, or by superseding or correcting a decision and accepting the request that change files, and run `decide check` again until it exits 0.

## Usage

`decide help` prints this page, and `decide --help` prints the same.

```
NAME
    decide - check a project's decision log

SYNOPSIS
    decide check
    decide lint
    decide decide <id> accept|reject --key <k>
    decide help

DESCRIPTION
    decide reads decisions.toml in the current folder and reports each
    decision that contradicts another, each claim the governed files
    break, and each entry that matches no file, one problem per line.
    No language model is involved: the same log and files always give
    the same problems. Every run but a settled request and this page
    ends with a hint: line and a next: line for an agent.

COMMANDS
    check
        Read the log and print one line per problem. Refuses while
        the log differs from what the user last accepted.

    lint
        Run the same checks as check without the seal, for CI: reads
        and writes none of decide's state and files no request. Only
        check confirms the log is the one the user accepted.

    decide <id> accept|reject --key <k>
        Settle request <id> with the key in its <id>.key file. Only
        the user runs it, usually through saga's window.

    help, --help
        Print this page.

EXIT STATUS
    0   check and lint: the log is consistent; decide: the request was
        settled; help: the page was printed.
    1   check and lint: the log has problems, each printed on its own
        line.
    2   decide refused to run, printing why.

FILES
    decisions.toml
        The log, in the current folder, which holds all of decide's configuration
        as well as the log.

    $XDG_STATE_HOME/decide/<project>/
        The pinned log, its signing secret and the decided requests.

    $XDG_STATE_HOME/saga/unlock/<project>/decide/
        The requests waiting on the user, each <id>.toml and <id>.key.

ENVIRONMENT
    XDG_STATE_HOME
        Where decide keeps its state; $HOME/.local/state when unset.

    HOME
        Used when XDG_STATE_HOME is unset.
```

## What it does

This section lists exit codes, the lines decide prints for agents, the log's format, which files a glob matches, and every problem `decide check` reports.

### Exit codes and refusals

- `0`: for `decide check` and `decide lint`, the log is consistent; for `decide decide`, the request was settled, though other requests may still wait; for `decide help`, the page was printed.
- `1`: the log has problems, each printed on its own line.
- `2`: decide refused to run, printing why:
  - an unknown command or extra argument: `usage: decide check | decide lint | decide decide <id> accept|reject --key <k> | decide help`;
  - the log differs from the log the user last accepted, as [When decide refuses](#when-decide-refuses) lists;
  - `decisions.toml` is missing: `decide: decisions.toml not found`;
  - `version` is not 2: `decide: decisions.toml has version <v>, and this decide reads version 2`.

### Guidance for agents

Every run except a successful `decide decide` and `decide help` ends with lines for an agent reading the output:

- `hint:` what the result means;
- `next:` the command or action to take next.

A successful `decide decide` prints only its result, `accepted <entry>` or `rejected <entry>`, since saga's window runs `decide decide` rather than an agent.
The `hint:` and `next:` lines say only what to do.
For example, a failed check's `next:` line says to fix each problem printed above it.

### The log

`decisions.toml` starts with its version, two lists and a `[keys]` table, then one `[[decision]]` table per decision:

```toml
version = 2
unclaimed = []
ignore = ["build/**"]

[keys]
"code.layout" = { scope = "project", values = ["split-by-area", "one-file"] }
"code.file_lines" = { scope = "file" }

[[decision]]
id = "D-0058"
title = "Split the code by area"
files = ["src/**"]
except = ["src/generated/**"]
decided_by = "Dustin"
date = 2026-12-04
rules = [
  { key = "code.layout", op = "=", value = "split-by-area" },
  { key = "code.file_lines", op = "<=", value = 400 },
]
claims = [{ op = "not contains", value = "panic(" }]
body = """
Any amount of free text: the decision, why, and what it rejected.
"""
```

- `id` is `D-` and four digits, unique in the log.
- `title` names the decision in a few words.
- `files` lists the globs of the files it governs, at least one, and `except` optionally lists globs of files it leaves out.
- `decided_by` names who decided, a person or an agent, and `date` is a TOML date.
- `supersedes` and `superseded_by` name another decision's id; a decision with `superseded_by` is inactive.
- `body` is free text of any length, which decide never reads.
- A decision may hold `rules`, `claims`, or both. `decide check` compares rules and claims between decisions, and tests each claim against the files:
  - `claims`: a list of tables, each `{ op, value }`, stating what the governed files hold, as [Claims](#claims) describes;
  - `rules`: a list of tables, each `{ key, op, value }`, stating what value a setting in `[keys]` may take, as [Rules](#rules) describes.

`decide check` reports a problem for any other key, a value of the wrong type, or a missing `id`, `title`, `files`, `decided_by` or `date`.
The problem names the key and, when known, the decision's id and line number.

`[keys]` names every setting a rule may use, each with a `scope` of `file` or `project` and, optionally, the `values` it allows.
`unclaimed` lists the ids of decisions allowed to stand with no rules or claims.
`ignore` lists globs of files no decision governs.
`version` is the log format's version, an integer, which is 2 today.
decide refuses a log with any other version, or none, and exits 2.
`unclaimed` and `ignore` are required arrays of strings, and `[keys]` is a required table.
`unclaimed`, `ignore` and `[keys]` come before the first `[[decision]]`, as TOML requires of top-level keys.
Any other top-level key is a problem.

### Rules

A rule is a TOML table of `key`, `op` and `value`, so TOML reads it and decide needs no parser of its own.
Each rule allows a set of values for its key:

| op | value | allows |
| --- | --- | --- |
| `=` | text, number or bool | exactly that value |
| `!=` | text, number or bool | every value but that one |
| `<`, `<=`, `>`, `>=` | number | numbers below, at or below, above, or at or above it |
| `in` | non-empty list of one type | one of the listed values |
| `not in` | non-empty list of one type | none of the listed values |

Rules on one key conflict when no single value is allowed by all of them.
decide checks all the rules together, not two at a time, because three rules can rule out every value even when no two of them do.
When the key lists `values`, each rule is first narrowed to those values.
For example, on a `db.engine` key that allows only `sqlite` and `postgres`, the rules `!= "sqlite"` and `!= "postgres"` conflict.
Numbers are integers or finite floats, compared exactly over all real numbers.
So `1` and `1.0` are one number, and no number is both `< 80` and `>= 80`.

A key's `scope` says which rules are compared:

- `file`: for each file, the rules on the key from every active decision governing that file.
- `project`: every rule on the key from every active decision, wherever the decision's files sit.

A decision governs the files its `files` globs match, minus those its `except` globs match and those `ignore` matches.
Every rule in the decision applies to all of the files the decision governs.
A choice that differs by path is written as two separate decisions.

A conflict line names the decisions, the key, and the shared files or the project:

```
Conflict: D-0001 and D-0002 cannot both hold for test.coverage on src/reports/daily.go, src/reports/weekly.go
Conflict: D-0004 and D-0009 cannot both hold for db.engine across the project
```

Files that share the same conflicting group of decisions are merged onto one line.
Three or more decisions are named as `D-0001, D-0002 and D-0003 cannot both hold`, and a self-contradicting decision as `D-0001 cannot hold`.

### Claims

A claim is a TOML table of `op` and `value`.
A claim has the same shape as a rule but no key, because a claim is about what the governed files hold rather than about a named setting:

| op | value | holds when |
| --- | --- | --- |
| `contains` | text | some governed file contains it |
| `not contains` | text | no governed file contains it |
| `matches` | regular expression | some governed file matches it, where `^` and `$` match at every line boundary |
| `not matches` | regular expression | no governed file matches it |

`decide check` uses claims in two ways: it tests them against the files, and it compares them between decisions.

It tests each active decision's claims against the files the decision governs.
A `contains` or `matches` claim fails when no governed file holds it, and a `not contains` or `not matches` claim fails naming every governed file that holds it:

```
D-0021: contains "decide check" is held by no governed file
D-0030: not contains "\"blue\"" is held by src/theme.go, src/view.go
```

It also compares claims between decisions, to find two that no files could ever satisfy together.
A required claim is a `contains` or `matches` claim, and a forbidden claim is a `not contains` or `not matches` claim.
The two contradict when every text the required claim accepts is one the forbidden claim forbids, however the two are written.
For example, `contains "foo"` and `not matches "f.o"` contradict, while `contains "foo"` and `not contains "bar"` do not.
The pair is compared only when every file the required claim's decision governs is also governed by the forbidden claim's decision, since a required claim holds as long as some governed file holds it.
A required claim whose pattern no text can match, such as `matches "^a^"`, is reported on its own as `D-0004: matches "^a^" can hold on no file` and is not compared with any forbidden claim, so every conflict line has an example.
A conflict line names both claims and an example text the first requires and the second forbids, written in Go's quoted form on one line:

```
Conflict: D-0002 and D-0009 cannot both hold on src/review.go: D-0002 contains "--agent codex" requires "--agent codex", which D-0009 not matches "--agent \\w+" forbids
```

Two `contains`-style claims, `contains` against `not contains`, need no search: they contradict exactly when the forbidden text is part of the required text.
Any other pair first searches for the shortest text the required claim accepts: when that search finds one and the forbidden claim does not hold it, the pair is compatible with no further search.
Only a pair that test leaves open, including one whose shortest-text search passes the limits below, is searched in full, and deciding it can take too long when both patterns are large.
The search stops past either of two fixed limits in `src/claims/machine.go`, `stateLimit` on the states it visits and `workLimit` on the steps it takes across them.
check then prints the pair as `warning: D-0002 and D-0009 were not decided within the search limit` and does not count it as a problem.

### Which files a glob matches

A glob matches the files under the folder holding `decisions.toml`, at any depth, as paths relative to that folder.
A file matching any glob in the top-level `ignore` list never counts, so a project lists `.git/**` there to leave out its git folder.
Only regular files count: decide never follows a symlink, so a symlink is governed by no decision, whatever its target.
`decide check` reads each governed file a claim tests, and reports a file larger than `fileLimit` in `src/cli/cli.go` as `<path>: cannot read: larger than the file limit` instead of reading it.
Every path decide prints that holds invalid UTF-8 or any character that is not printable is written in Go's quoted form, as `"a\nb.go"`, so each problem stays on one line.
decide needs no version control.
decide has no claim that a file must exist.
A glob only scopes a decision, and a glob matching no file is reported as a stale entry.
Which files a folder should hold is left to a structural checker such as konsistent.
`*` matches within one path segment, `**` matches any number of segments, and `?` matches one character other than `/`.
Every other character, `[`, `]`, `{` and `}` included, matches only itself.

### What it checks

`decide check` reports:

- two decisions with the same id;
- a file that is not valid TOML, an unknown key, a value of the wrong type, or a missing required field;
- an id that is not `D-` and four digits;
- a regular expression that does not compile;
- a rule whose key is not in `[keys]`, or whose `op` is not an operator;
- a rule whose value has the wrong type for its operator, is outside the key's `values`, or is `inf`, `-inf` or `nan`;
- an active decision with neither rules nor claims whose id is not in `unclaimed`;
- a glob matching no file;
- a `supersedes` or `superseded_by` link naming the decision itself, naming no decision, or naming a decision whose opposite field does not name the first decision back;
- active decisions whose rules on one key no single value satisfies, compared per file or across the project by the key's scope, as [Rules](#rules) describes;
- a required and a forbidden claim of two active decisions that no text can satisfy together, where every file the required claim governs is governed by the forbidden one, as [Claims](#claims) describes;
- a `matches` claim whose pattern no text can match;
- a `contains` or `matches` claim no governed file holds, or a `not contains` or `not matches` claim some governed file holds;
- a claim whose `op` is not one of the four, whose value is not text, or whose pattern does not compile.

A rule conflict line names every decision involved and the key, then the shared files or `across the project`.
A claim conflict line names both decisions, every shared file, both claims and an example text.
After its problems, check prints `<n> active decisions have no claim:` followed by their ids, or `none`.
check lists the ids of active decisions without rules or claims because only a person can judge whether decisions without rules or claims are right.
When the log has schema problems, check says the count is unknown until the schema problems are fixed.

## Trust

An agent running decide could make `decide check` pass without following the log, by editing `decisions.toml` by hand.
For example, the agent could widen `[keys]`, `unclaimed` or `ignore`, or rewrite a decision instead of superseding it.
To guard against this, decide remembers the log as the user last accepted it.
When the log changes, decide refuses to run and asks the user to accept or reject each change.

Remembering the log makes a hand edit visible and blocks `decide check` until the user decides.
decide cannot prevent hand edits, because an agent runs under the user's own account.

### Where decide keeps its state

decide keeps its state outside the project, in `$XDG_STATE_HOME/decide/<project>/`, or `$HOME/.local/state/decide/<project>/` when `XDG_STATE_HOME` is unset.
`<project>` is the absolute path of the folder holding `decisions.toml`, without its leading `/`.

The folder holds `decided/` for the decision records and three files:

- `lock`: held while a command runs, so two runs never write the state at once.
- `secret`: 32 random bytes in hex, written once and readable only by the user.
- `state.json`: what decide remembers, signed with HMAC-SHA256 using that secret.

If neither `XDG_STATE_HOME` nor `HOME` is set, or the folder cannot be written, `decide decide` and `decide check` on a log decide can read exit 2, naming the folder.
If `state.json` fails its signature check, `decide decide` and `decide check` exit 2 with `decide state for <project> was changed outside decide`.

### What decide remembers

`state.json` records one pin per entry, where a pin is the entry's value as the user last accepted it:

- `keys`, `unclaimed` and `ignore`, each as one entry;
- each decision, as `decision <id>`, holding its whole table.

Each pin is the entry re-encoded as TOML with sorted keys, so `1`, `1.0` and `"1"` pin differently and every integer stays exact.
`version` has no pin, since `decide check` refuses any other value.

### When decide refuses

`decide check` first parses the log as TOML and checks its `version`.
If the log parses and its version is 2, `decide check` compares the log with its pins before checking anything else.
Any other schema problem, such as a missing `[keys]` table or a decision with no title, does not stop this comparison.
A difference refuses with exit 2, naming the first changed entry in the order `keys`, `unclaimed`, `ignore`, then decisions by id:

- `decisions.toml: keys changed outside decide`, and the same for `unclaimed` and `ignore`;
- `decisions.toml: decision D-0007 changed outside decide`, or `removed outside decide`;
- `decisions.toml: decision D-0020 is new and waits on the user`.

A new decision is how an agent-made decision reaches the user: it is pinned only once the user accepts it.
The refusal ends with `next: wait for the user's decision on request <id>`.
Putting a changed entry back the way it was pinned clears the refusal with nothing to press.

On a log decide has not seen before, or whose state folder was deleted, nothing is pinned yet.
decide never pins on trust: it exits 2 with `decide state for <project> is not pinned yet`, writes the `secret` if it is missing, and raises one request of kind `unpinned` showing every entry.
Accepting the `unpinned` request pins the log as it stands, so neither a first run nor a deleted state folder can pin an edit unseen.

### Requests

Each changed or new entry raises one request, except a value the user already rejected, which keeps refusing without a new request.
A request is two files, `<id>.key` and `<id>.toml`, in the request folder.
The request folder is `$XDG_STATE_HOME/saga/unlock/<project>/decide/`, or `$HOME/.local/state/saga/unlock/<project>/decide/` when that variable is unset.
Each file is written under a temporary name and then renamed into place.
[saga](https://github.com/whaaaley/saga)'s window reads each tool's requests from that tool's own folder under the project, and shows each request as a row with Accept and Reject.
decide writes the same files whether or not a window reads them.

- `<id>.key` holds the request's key, one line of 32 random hex digits; the state keeps only its SHA-256.
- `<id>.toml` holds `tool` (always `"decide"`), `project`, `kind` (`list-changed`, `decision-changed`, `decision-removed`, `decision-added` or `unpinned`), `title` (the refusal's first line), `detail` (the pinned value and the current value), and `binding`, the SHA-256 of the kind, the entry and its current value.

If the entry changes again, the request is replaced under a new id and key; if it is put back, the request is removed.
Once `decide check` has read a supported log and opened the state, it first reissues a request whose key is missing or does not match, and removes a key with no request.

### Deciding a request

The user settles a request from the folder holding `decisions.toml`:

```sh
decide decide <id> accept|reject --key <k>
```

`<k>` is the line in `<id>.key`.
An agent never runs `decide decide`. `decide decide` works in five steps:

1. `decide decide` takes decide's lock on the state folder.
2. `decide decide` checks the key: a wrong key exits 2 with `that key is not request <id>'s`, and a request whose entry changed since exits 2 with `request <id> is stale: a newer request replaces it`.
3. `decide decide` reads an optional code from standard input, which a front end may pass: one line of lowercase hex digits, at most 128 bytes. Anything longer, or not lowercase hex, exits 2 with `the code on standard input must be lowercase hex digits, at most 128`.
4. `decide decide` writes the decision as a signed record, `decided/<id>.toml`, holding the code as `window`, before acting on it.
5. `decide decide` applies the decision once, pinning the entry's current value on accept or recording the rejected value on reject, then removes both request files and prints `accepted <entry>` or `rejected <entry>`.

Accept pins the entry's current value.
Reject pins nothing, and the entry keeps refusing with `next: put <entry> back as pinned` until it is put back; the rejection is forgotten once the entry is pinned to another value.
If decide stops between writing the record and acting on it, the next `decide check` finishes the decision, so a crash never loses or repeats a decision.

### Keeping agents out

An agent runs as the user, so no file permission can keep a key from the agent.
A front end that passes a code, such as saga's window, can compare each record's `window` with the codes it issued, and so spot a decision it did not make.
The agent's harness can deny reading `*.key` in the request folder and running `decide decide`.
The user adds these rules to the harness, and decide never writes them itself.

### Checking without the seal

A CI runner has none of decide's state, so `decide check` there always refuses with `not pinned yet`.
`decide lint` runs every check `decide check` runs and prints the same problems, warnings and count of decisions with no claim, without the seal.
`decide lint` never reads or writes decide's state folder, never pins, and never files a request, so it runs alike on any machine.

`decide lint` refuses with exit 2 where `decide check` does, apart from the seal:

- an unknown argument;
- a missing or unreadable `decisions.toml`;
- a `version` other than 2;
- a project folder it cannot list.

Its last lines say the seal was skipped:

- on a pass, `hint: the log is consistent, but lint skips the seal, so only decide check confirms the user accepted this log`;
- on a failure, `hint: the log has <n> problems, and lint skips the seal`, then `next: fix each problem printed above, then run decide lint again`.

A passing `decide lint` therefore shows that the files follow the log, not that the user accepted the log.
In CI, a pull request shows every change to `decisions.toml` to whoever reviews it, so review stands in for the seal there.
Locally, keep `decide check` as the gate, since `decide lint` passes a hand-edited log the user never accepted.

decide's trust design is copied from [parity](https://github.com/whaaaley/parity)'s trust, so a user who knows parity's trust design knows decide's.

## Performance

The chart at the top times `decide check` on three real decision logs, decide's own, [parity](https://github.com/whaaaley/parity)'s and [saga](https://github.com/whaaaley/saga)'s, and records each run's peak memory.
Each row names its log's active decisions, their claims and the project's files.
The kind of claim sets the cost more than the count does: saga's log has the fewest decisions yet takes the longest, since a few long regular expressions make its claim search the most work.
`results.json` holds every median with the fastest and slowest run.

To run it, clone parity and saga beside decide, then from decide's root:

```sh
scripts/bench ../decide ../parity ../saga
```

`scripts/bench` builds `bench/measure` from the working tree, runs it on every log `BENCH_RUNS` times, 15 by default, with the `gcPercent` and `procs` set in `main.go`, and then `bench/chart` writes `results.json` and `results.svg`.
Each run is its own process, so memory is the process's whole peak, the few MiB any Go program needs included.

What keeps it fast:

- **Each step worked out once.** The claim search numbers every set of pattern states it reaches and keeps each step between them, since a search reaches the same set again and again.
- **Small tables.** Steps sit in rows made only when a step reads them, and a set is stored once, found by a hash of its contents.
- **No search where none is needed.** Two `contains` claims are compared directly, a `contains` claim is never searched for whether some text can hold it, and a pair whose required claim's shortest text escapes the forbidden claim is settled by that text alone.
- **A pattern skipped when it cannot match.** A file lacking the literal every match of a pattern needs is never run through the pattern.
- **Each pattern compiled on first use.** A claim's regular expression and search machine are built only once a file or a search needs them.
- **Each glob compiled once.** A decision's globs compile once per run rather than once per file.
- **Each file read once.** A governed file is read into one string sized from the file, tested against every claim on it, and dropped.
- **A small runtime.** decide runs once and exits, so `main.go` collects garbage sooner than Go's default and runs on two processors, since its check runs on one goroutine and each further processor adds only a garbage collection thread's memory.

## Prior art

Writing down decisions is not new; decide's part is checking them.
Each tool below shaped part of its design, and each entry says which part.

### Decision record tools

- [adr-tools](https://github.com/npryce/adr-tools) writes each architecture decision record as a markdown file and links a new record to one it supersedes. decide keeps that supersede link, and checks that both records name each other.
- [log4brains](https://github.com/thomvaill/log4brains) creates records and publishes them as a website. log4brains does not check a record against another record or against code.
- [MADR](https://github.com/adr/madr) is a markdown template for one record, with fields for the decision's context, the options weighed and the outcome. MADR is a format rather than a tool, so nothing checks it. decide's `body` holds that same prose, and adds the claims a command can check.
- [mcp-adr-analysis-server](https://github.com/tosin2013/mcp-adr-analysis-server) has a language model judge decisions against code and against each other. decide instead has each decision state claims a command checks, so the same log and files always give the same problems: two decisions whose claims cannot both hold fail `decide check`.

### Pattern checkers

- [dependency-cruiser](https://github.com/sverweij/dependency-cruiser) writes each rule as a pair of path patterns with a kind such as forbidden. A decision's `files` globs and its `contains` and `not contains` claims follow the same shape: where the rule applies, then what must or must not appear.
- [ast-grep](https://ast-grep.github.io/) and [Semgrep](https://semgrep.dev/) match code by its syntax tree. decide's claims are plain text and regular expressions instead, which suit any file type, and syntax-aware rules are left to ast-grep and Semgrep.
- [oxlint](https://oxc.rs/docs/guide/usage/linter.html) overrides apply a rule only to the files a glob matches, the same scoping a decision's `files` gives.

### Formats and manifests

- [TOML](https://toml.io/) holds the log, for its multi-line strings, its dates and numbers, and parsers that refuse a malformed file.
- [pre-commit](https://pre-commit.com/) hooks are declared by `id`, `name` and `entry` in a manifest another project references. decide is meant to be run the same way, as a command any harness calls, with no knowledge of the harness.
- [GitHub Actions](https://docs.github.com/en/actions/reference/workflows-and-actions/metadata-syntax) declares an action's `name`, inputs and how it runs in an `action.yml` that a workflow references with `uses:`. decide needs no such manifest, since a harness calls it as a plain command, but follows the same idea of a tool that plugs into a runner it knows nothing about.
- `gofmt -l` lists files that differ from the one accepted form and exits without changing them. `decide check` reports problems the same way and never rewrites the log.

## Project structure

The files a reader or contributor needs, from the program outward:

- `main.go`: the program's entry point. `main.go` passes its arguments to `cli.Run`.
- `src/`: the code, one Go package per area, with tests beside each except the `testtree` test helper.
- `scripts/check`: runs the lint, test and structure checks below, and `decisions` checks decide's own log.
- `scripts/hooks/post-commit`: a git hook that runs `parity check --skip-missing` after each commit, used once `git config core.hooksPath scripts/hooks` points git at it.
- `parity.answers.json`: the reasons for each difference [parity](https://github.com/whaaaley/parity) finds between decide and parity, which decide follows as its template.
- `scripts/bench`, `bench/` and `results.json` and `results.svg`: the benchmark and the chart shown in [Performance](#performance).
- `chapters/` and `sagas/`: decide is developed with [saga](https://github.com/whaaaley/saga), a harness that runs work as ordered steps each passed by a check or a review. `chapters/` and `sagas/` hold the steps that build decide.
- `decisions.toml`: decide's own decision log.
- `SKILL.md`: the rules an agent follows when it uses decide.
- `AGENTS.md` and `CLAUDE.md`: links to this README, for agents that look for those names.
- `tools.config.json` and `scripts/review`: saga's settings, and the script that hands a step to the reviewer.
- `.github/workflows/check.yaml`: runs the lint, test and structure checks on pull requests and releases.
- `.github/workflows/release.yaml` and `scripts/ci/create-release.sh`: on every push to `main`, run the checks, then publish a GitHub release tagged `v0.1.<run>`, which is what `go install github.com/whaaaley/decide@latest` installs.
- `konsistent.json`: the repository's layout as [konsistent](https://github.com/vercel-labs/konsistent) conventions, so the file tree can be read and checked from one file. `package.json` and `pnpm-lock.yaml` pin konsistent as decide's only Node dependency, which `go install` ignores.

## Testing instructions

Run each check from the repository's root:

- `scripts/check lint` checks formatting with `gofmt` and runs `go vet`.
- `scripts/check test` runs `go test ./...`. Tests that need files build them in their own temporary folders.
- `scripts/check structure` runs konsistent against `konsistent.json`. `scripts/check structure` is the only check that needs Node: run `pnpm install` once first to install konsistent.
- `scripts/check decisions` runs `decide check` on decide's own log.

## Code style

decide is written in Go with one dependency, `github.com/BurntSushi/toml`, which reads the log.
The code is formatted by `gofmt` and checked by `go vet`, which `scripts/check lint` runs.

## Common issues

**`decide state for <project> is not pinned yet`.** decide has not seen this log before, or its state folder was deleted.
Accept the `unpinned` request decide filed, as [Trust](#trust) describes, and run `decide check` again.

**`decisions.toml: decision D-0007 changed outside decide`.** Someone edited the log by hand.
Put the entry back the way it was pinned, or have the user accept or reject the request decide filed for the change.

**`decide: decisions.toml has version <v>, and this decide reads version 2`.** The log is written in a format this version of decide does not read.
Rewrite the log in the format [The log](#the-log) shows, since decide reads no other format.

**`go install github.com/whaaaley/decide@latest` installs a version behind the latest.** The Go module proxy can take a while to learn about a new release.
Install the version by name, such as `go install github.com/whaaaley/decide@v0.1.14`, or try again later.

## License

decide is released under the [MIT license](LICENSE), copyright 2026 Dustin Dowell.
