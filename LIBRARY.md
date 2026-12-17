# Library

`lib/` holds small parts that know nothing of canon, so another tool can copy a part's folder as it is.
This page sets each part's goal and what it leaves out on purpose.
A missing feature listed under **Not in scope** is a decision, not a gap: add it to the tool that needs it, or propose a new part, rather than growing this one.

Every part follows the same rules, which `canon.toml` enforces:

- It imports nothing from `src/`, only the standard library and other `lib/` parts.
- It has a test beside each file, its tests cover every statement, which `scripts/check coverage` checks, and its test pins its allocations with `testing.AllocsPerRun`.
- Its enum types live in its `types.go`.
- It has no comments but upstream URLs, so this page carries the reasons.

## pool

**Goal.** Run one function over a slice on several goroutines, with each result kept at its input's index.

- `Map(in, out, size, start)` fills `out[i]` from `in[i]`. `start` makes one `Worker` per goroutine, so each worker owns its state, such as a reused buffer, with no locks.
- Workers take batches of 64 items. Input too small for two batches runs on one worker, on the calling goroutine.
- `Size(items, perWorker)` picks a worker count from `GOMAXPROCS`.
- The first error stops the pool; a panic in a worker comes back as a `*safe.Panic`. Every worker that started is closed.
- Per item it allocates nothing.

**Not in scope.**

- Streams, channels of input or output, or input of unknown length: the caller passes a slice.
- Changing `GOMAXPROCS`: the caller sets it, as canon does for large scans.
- Retries, timeouts, cancellation by context, or rate limits.
- Errors from every item: `Map` returns only the first; a worker that wants all of them writes them into `out`.

## safe

**Goal.** Turn a panic into an error at a boundary, so a bug reaches the user as a message and an exit code rather than a crash.

- `Call` and `Do` run a function and return its error, or a `*Panic` holding the panic's value and stack.
- `Async` runs a function on a new goroutine and sends one `Result` on a channel.
- `Panic` unwraps to the panic's value when that value is an error, so `errors.Is` sees through it.
- When nothing panics it allocates nothing.

**Not in scope.**

- Logging, reporting or printing the stack: the caller decides what to show.
- Retrying or recovering state after a panic.
- Groups of goroutines, waiting on many results, or cancellation: `Async` is for one function.

## guide

**Goal.** End a command-line tool's output with the lines an agent reads next, and return the matching exit code.

- `Block` writes `hint:`, `skill:` and `next:` lines, skipping any that is empty.
- `Exit` has three codes: `OK` (0), `Problems` (1) and `Refused` (2).
- `Refuse` prints why the tool refused to run, then the block, and returns 2.
- `Count` writes "1 problem" or "3 problems".
- Writing a block allocates nothing.

**Not in scope.**

- Colors, terminal detection, or other output formats such as JSON.
- More exit codes: a tool that needs them defines its own.
- Plural rules beyond one and many: `Count` takes both words.

## glob

**Goal.** Parse a path pattern once and match many slash-separated paths against it, fast.

- `*` matches within one folder name, `?` matches one character but `/`, and `**` matches any number of folders, `src/**` including `src` itself.
- `{name}` captures one folder name or part of one, and `{name:matches(re)}` also requires it to match `re`. `Match` returns the captures; a name captured twice must match the same text.
- Common shapes match without a regular expression: an exact path, `dir/**`, `**/*.go`, `src/*.go`, and one `*` per folder name such as `lib/*/*_test.go`. Others compile a regular expression on first use, safely from many goroutines.
- `Language`, `Exact`, `Literal` and `Sample` describe the pattern for a caller that compares patterns with each other.
- The cases in `testdata/vectors.tsv` are ones minimatch and picomatch agree on.
- Matching allocates nothing.

**Not in scope.**

- Walking folders or reading the file system: the caller lists the paths.
- Negation with `!` and lists of patterns: the caller keeps its own included and excluded lists.
- Comparing patterns, such as whether one contains or overlaps another: canon does that in `src/engine/path` with its own search machine.
- Filling a target such as `${name}.go` from captures: that is canon's syntax.
- Brace alternation such as `{a,b}`, character classes such as `[a-z]`, and backslash escapes: `{a,b}` and `[a-z]` match themselves.
- Windows paths: the caller converts `\` to `/` first.
- Case-insensitive matching.
