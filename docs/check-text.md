# Check what files say

[Start here](start.md)

## Forbid a text

This rule allows no `TODO` in any file under `src/`:

```toml
[[rule]]
title = "No TODO in the source"
paths = ["src/**"]
claims = [{ op = "not contains", value = "TODO" }]
why = """
Open work belongs in the issue tracker.
"""
```

## Require a text

This rule needs `canon check` in a workflow file:

```toml
[[rule]]
title = "Run canon in CI"
paths = [".github/workflows/*.yaml"]
claims = [{ op = "contains", value = "canon check" }]
why = """
A rule nobody runs is soon broken.
"""
```

One matching file is enough.

## Require a text in every file

With `each = true`, every file in `paths` must have the text, not only one:

```toml
claims = [{ op = "contains", value = "set -e", each = true }]
```

```
"Every script stops on errors": each contains "set -e" is not held by scripts/a.sh
```

## Use a regular expression

Give the pattern a name, with texts it must match and texts it must not:

```toml
[patterns.legacy]
regex = '(?i)legacy'
hits = ["LegacyKey"]
misses = ["legal paths"]

[[rule]]
title = "No legacy handling"
paths = ["src/**"]
claims = [{ op = "not matches", pattern = "legacy" }]
why = """
The app reads only the current format.
"""
```

Canon tests `hits` and `misses` on every check, so a wrong pattern is found before it misses something.

## Match code

A code pattern finds real calls and skips comments:

```toml
[patterns.panic-call]
language = "go"
code = "panic($$$ARGS)"
hits = ["func f() { panic(1) }"]
misses = ["func f() { recover() }"]

[[rule]]
title = "Return errors instead of panicking"
paths = ["src/**"]
claims = [{ op = "not matches", pattern = "panic-call" }]
why = """
A panic ends the program without saying what to do.
"""
```

| Write | It stands for |
| --- | --- |
| `$NAME` | one piece of code, such as a name or a value |
| `$$$NAME` | any number of pieces, such as all arguments |

See the [languages](reference.md#languages).

## Keep two files in step

`sync` takes a value from one file and compares it with every file in `paths`:

```toml
[[rule]]
title = "The docs name the current version"
paths = ["docs/install.md"]
sync = [{ path = "src/version.go", source = '^const Version = ([0-9]+)$', target = '^version = ([0-9]+)$', relation = "equal" }]
why = """
Readers copy the version from this page.
"""
```

```
"The docs name the current version": docs/install.md differs from src/version.go: missing "4"; extra "3"
```

The part in parentheses is what gets compared.
