# What keeps canon fast

[Back to the README](../README.md#performance)

## Each step worked out once

To find clashes, canon runs a search machine built from each pattern.
It numbers every set of machine states the search reaches and keeps each step between two sets, since a search reaches the same set again and again.

## Small tables

The table of steps gets a row only when the search first asks for a step from that set, and each set is stored once, found by a hash of its contents.

## No search where none is needed

Two `contains` claims are compared directly, and a `contains` claim is never searched for whether some text can hold it.
For any other pair, canon first tries the shortest text the required claim allows; if the forbidden claim does not hold on that text, the pair cannot clash and no full search runs.

## A pattern skipped when it cannot match

A file lacking the literal every match of a pattern needs is never run through the pattern.
A `sync` pattern that starts a line with a literal is tried only at lines starting with it, and one that never spans lines runs only on the lines holding its literal.

## A case-insensitive pattern skipped in the same way

A case-insensitive pattern passes over a file that holds none of the texts one of which every match needs, compared without case.
For `(?i)pancake|waffle` those are `pancake` and `waffle`.
The letters `s` and `k` also match the long s (U+017F) and the Kelvin sign (U+212A), so a needed text with either letter never skips a file that holds one of those two.

## A claim run only on lines that could match

A `matches` claim that never spans lines runs only on the lines holding a text every match needs.
When a pattern has no single such text, as with `(Kind|Op) == "`, canon finds a small set, here `== "` and `!= "` and their variants, and runs the pattern only on lines holding one of them.
Go's `regexp` still does all matching, and a randomized test checks that the result never differs from running it on the whole file.

## Search machines built on first use

`canon check` compiles each named pattern once at the start, to test its hits and misses before any file is read.
A claim's search machine for clash detection is built only once a search needs it.

## Fast path matching and containment

Common capture-free globs, `lib/*/*_test.go` included, match directly without compiling regular expressions, and ignored `/**` folders are skipped without descending.
Clash detection compares only rule pairs that could clash, and settles most of them from their literal texts or one short sample text before any full search of both claims together.
Two sets of paths whose globs start or end with different fixed text, such as `src/*.go` and `lib/**`, share no path, so canon rules out their overlap from those ends and skips the search.
On canon's own rules that leaves 231 of 746 searches.

## Each file read once

Canon keeps the last folder it opened, so files in one folder open it once.
It reads each governed file into one reused buffer, tests it against every claim, and then reads the next file over it.

## The file list kept once

Canon keeps each path relative to the root in a string of its own, so no path carries the root's text.
The files each rule governs are a slice of that one sorted list for as long as they stand next to each other in it, and are copied only once a gap appears.
What each file is tested against is kept in arrays indexed by the file's place in the list, not in maps keyed by path.
Each language's table of what a syntax node can hold is built into the binary, so a check that uses no code pattern spends no heap on it.

## Small heaps for the parsers

Each worker that parses holds tree-sitter's memory in a heap of its own.
On Linux with glibc, canon asks for those heaps to grow by 4 KiB past what is needed rather than 128 KiB, which took 0.8 MiB off a run that parses 10,000 files and left its CPU time unchanged.

## At most one allocation per clean file

The loop over governed files lives in `_hot.go` files, chosen from a profile of `BenchmarkCheck/Wide`.
Opening a file costs the one allocation the system call makes for its name, and testing a file that holds no claim costs none.
Canon's rules ban the allocations visible in a hot file's text, and an `AllocsPerRun` test beside each one fails when its per-file work allocates more.

## Bounds checks pinned per hot file

`scripts/check lint` builds with `-gcflags=-d=ssa/check_bce/debug=1` and counts the bounds checks the compiler leaves in each hot file.
Each file has a pinned count in the script, and lint fails when a file holds more, so a change cannot add a bounds check to a hot loop unnoticed; a change that removes some lowers the count.
Most that remain index tree-sitter's node tables, which the compiler cannot prove in range.

## A small runtime

Canon runs once and exits, so `main.go` triggers garbage collection sooner than Go's default.
It starts on two processors, and a check that has 256 files or more to read shares them among up to ten workers, one for every 128 files and at most one per processor, each with its own reader and buffer.

## Rejected experiments

Each was measured on real rules files and dropped, so a later reader need not run it again.

- **SMT claims:** Z3 timed out on pairs the automata search proves in a millisecond.
- **Glob overlap:** reporting rules that share a file but no key or claim flagged only independent topics on one file, so it would be noise on every rules file.
- **Stale forbidden claims:** flagging forbidden claims whose text never appeared in history cannot tell a guardrail written ahead of time from a leftover, and most flags were guardrails.
- **Mined rules:** a mechanical miner recovered none of 43 real required claims, and an agent recovered 4 of 11 and 2 of 15, so mining cannot bootstrap a rules file.
- **Pattern lint:** only 5 of 29 flags on claim text were real weaknesses, too few for a check that fails.
- **Memory past 20%:** the Go heap never passes 1 MB on typical rules files and the rest of the peak is the Go runtime, so further memory stages were dropped.

