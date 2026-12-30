# What keeps canon fast

[Start here](start.md)

Canon does each piece of work once, and skips what can't change the answer. The numbers are in the [README](../README.md#performance).

## Finding clashes

### Each step worked out once

To find a clash, canon turns two patterns into search machines and looks for a text that would meet one rule and break the other. The search comes to the same place again and again, so canon keeps each step it has worked out.

### Small tables

A step gets its place in the table only when the search first asks for it.

### No search where none is needed

Two `contains` claims are compared directly. For other pairs, canon first tries the shortest text the first rule accepts. If the second rule allows that text, the two can't clash. Only the pairs left over are searched, up to a fixed limit.

### Search machines built on first use

Canon builds a pattern's search machine only once a search needs it.

### Fast path matching and containment

Common path patterns, such as `lib/*/*_test.go`, need no regular expression. Two patterns whose fixed start or end differs, such as `src/*.go` and `lib/**`, share no path, so canon doesn't compare them further. On canon's own rules that leaves 231 of 746 searches.

## Reading files

### Each file read once

Canon reads a file into one buffer, tests it against every claim, and reads the next file over it.

### A pattern skipped when it cannot match

Every match of `TODO: .*` holds the text `TODO: `. A file without that text is never run through the pattern. Patterns that ignore case are skipped in the same way.

### A claim run only on lines that could match

A pattern that stays within one line runs only on the lines that hold its text. A randomized test checks that the answer never differs from running it on the whole file.

### The file list kept once

The files a rule is about are a slice of one sorted list, so they are copied only when the slice has a gap.

## Using little memory

### At most one allocation per clean file

Opening a file costs one allocation, for its name. Testing a file that breaks nothing costs none, and a test fails when that changes.

### Bounds checks pinned per hot file

Go checks that an index is in range each time a list is read. `scripts/check bce` counts those checks in the busiest files, and fails when a change adds one.

### Small heaps for the parsers

Each worker that parses code has its own heap, which grows in small steps. That saves 0.8 MiB when 10,000 files are parsed on Linux.

### A small runtime

Canon runs once and exits, so it frees memory early. It starts on two processors. From 256 files on, it has a worker for every 128 files, at most ten and never more than there are processors.

## Limits the code works around

These facts about Go shape the code, which holds no comments but the addresses of other projects.

- Go's `regexp` skips ahead only to a literal a pattern starts with, so canon searches for a text a pattern needs anywhere in it before running the pattern.
- Go's `regexp` reads each invalid UTF-8 byte as U+FFFD, so a claim whose value holds U+FFFD is never tested as a plain literal, and no literal holding U+FFFD is used to skip a file.
- Under `(?i)`, `k` and `s` also match the Kelvin sign and the long s, which are not ASCII, so a case-folded skip-ahead literal uses only an ASCII span without `k` or `s`.
- `unix.Openat` copies each file name into a C string, and Windows' `NtCreateFile` into a UTF-16 string, the one allocation per file canon cannot avoid.
