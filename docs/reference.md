# Reference

[Start here](start.md)

Look things up here. To learn how to do something, see the pages listed in [Start here](start.md#what-next).

- [Commands](#commands)
- [Top of the file](#top-of-the-file)
- [A rule](#a-rule)
- [Text checks](#text-checks)
- [Patterns](#patterns)
- [Settings](#settings)
- [File checks](#file-checks)
- [Path patterns](#path-patterns)
- [Common problems](#common-problems)

## Commands

| Command | Does |
| --- | --- |
| `canon check` | checks the rules and the files |
| `canon check --skip "<title>"` | the same, without that rule; may be repeated |
| `canon show <path>...` | prints the rules for these paths |
| `canon uncovered` | lists the files no rule is about |
| `canon --version` | prints the version |
| `canon help` | prints the help page |

`canon show` goes by `paths` alone, so it also prints rules for a file that `ignore` leaves out of `canon check`.

| Exit code | Means |
| --- | --- |
| 0 | no problems |
| 1 | problems found |
| 2 | canon couldn't run, and says why |

An unknown command prints how to call canon:

```
usage: canon check [--skip <title>]... | canon show <path>... | canon uncovered | canon --version | canon help
```

Every run ends with a `hint:` line and a `next:` line:

- `hint:` says what the result means.
- `next:` says what to do now.

## Top of the file

```toml
version = 4
ignore = [".git/**", "build/**"]
uses = []
gitignore = true

[keys]
```

| Key | Needed | Holds |
| --- | --- | --- |
| `version` | yes | `4` |
| `ignore` | yes | paths canon skips |
| `uses` | yes | [shared rules files](organize-rules.md#share-rules-between-projects) |
| `[keys]` | yes | [settings](#settings) your rules name; may be empty |
| `gitignore` | no | `true` also skips what the root `.gitignore` and `.git/info/exclude` ignore |
| `[patterns]` | no | [patterns](#patterns) your claims name |

In a `.canon/` folder these belong in `.canon/canon.toml`. The other files need only `version`, and may hold `[keys]`, `[patterns]`, `[[rule]]` and `[[skip]]`.

The folder holds `.toml` files only, with no folder in it. A title, key or pattern name may stand in one of them, not in two.

A file in `uses` is a `.toml` file inside the project. It may not hold `[[skip]]`.

`gitignore` reads no `.gitignore` in a folder below, and not your own global one. Name such paths in `ignore`.

## A rule

```toml
[[rule]]
title = "No tabs in YAML"
paths = ["**/*.yaml"]
claims = [{ op = "not contains", value = "\t" }]
why = """
YAML refuses tabs as indentation.
"""

[[rule.rejected]]
option = "Format on save"
why = """
Not every editor does it.
"""
```

| Key | Needed | Holds |
| --- | --- | --- |
| `title` | yes | a name no other rule has |
| `paths` | yes | [path patterns](#path-patterns) |
| `why` | yes | the reason |
| `kind` | no | `"file"` or `"dir"`; without it, both |
| `claims` | a check | [text checks](#text-checks), each `{ op, value }` or `{ op, pattern }` |
| `sync` | a check | [values two files share](#values-two-files-share) |
| `tree` | a check | [a drawn tree of the files](#a-drawn-tree) |
| `rules` | a check | [settings](#settings), each `{ key, op, value }` |
| `forbidden` | a check | [`true`: no such file](#file-checks) |
| `exists` | a check | [files that must exist](#file-checks) |
| `absent` | a check | [files that must not exist](#file-checks) |
| `if` | no | [files that must exist for the rule to apply](#file-checks) |
| `unless` | no | [files that must be missing for the rule to apply](#file-checks) |
| `[[rule.rejected]]` | no | an `option` you turned down, and `why` |

Every rule needs at least one of the keys marked as a check.

A `[[skip]]` needs `rule`, `paths` and `why`. Its `paths` take no `!`.

## Text checks

```toml
claims = [
  { op = "contains", value = "set -e", each = true },
  { op = "not matches", pattern = "legacy" },
]
```

| `op` in `claims` | Takes | Holds when |
| --- | --- | --- |
| `contains` | `value` | one file has the text |
| `not contains` | `value` | no file has it |
| `matches` | `pattern` | one file matches |
| `not matches` | `pattern` | no file matches |

`each = true` on `contains` or `matches` asks it of every file.

### Values two files share

```toml
sync = [{ path = "src/version.go", source = '^const Version = ([0-9]+)$', target = '^version = ([0-9]+)$', relation = "equal" }]
```

| Key in `sync` | Holds |
| --- | --- |
| `path` | the file to take values from |
| `source` | a regular expression for that file, with exactly one group in parentheses, which holds the value |
| `target` | the same for each file in `paths` |
| `relation` | `"equal"`: both have the same values. `"subset"`: `paths` may have more |
| `source_within`, `target_within` | optional, with one group too: look only in what that group matches |

Values count as a set, so one found twice counts once. A file in `paths` may hold none, but the source must hold at least one: with none, the check fails.

It also fails when a `_within` matches nothing. Each expression may match 1,024 times in a file, and repeated values count here.

`path` names one file, not a pattern, and `ignore` must not cover it. A rule with `sync` can't use `forbidden` or `kind = "dir"`. Except in a shared rule, each of its `paths` without `!` must match a file.

## Patterns

```toml
[patterns.legacy]
regex = '(?i)legacy'
hits = ["LegacyKey"]
misses = ["legal paths"]
```

| Key | Holds |
| --- | --- |
| `regex` | a regular expression in [Go's syntax](https://pkg.go.dev/regexp/syntax); `^` and `$` match at each line |
| `code` and `language` | code to find, instead of `regex` |
| `hits` | texts it must match, at least one |
| `misses` | texts it must not match, at least one |

A name is lowercase words joined by `-`. A pattern no claim uses is a problem, except in a shared file. Each text in `hits` and `misses` is tested as if it were a whole file.

`code` holds one declaration, statement or expression, and more than one is refused. The texts in `hits` and `misses` may hold more.

In `code`, `$NAME` is one piece of code and `$$$NAME` any number. `$_` and `$$$` are the same without a name. A name used twice must match the same text.

A code pattern looks only at files with the endings of its language, and skips comments.

Binary files are skipped by `matches` and `not matches`, but not by `contains` and `not contains`.

A file is binary when one of its first 8,000 bytes is zero.

### Languages

| `language` | Files ending in |
| --- | --- |
| `bash` | bash, bats, cgi, command, env, fcgi, ksh, sh, tmux, tool, zsh |
| `c` | c, h |
| `css` | css, scss |
| `go` | go |
| `html` | html, htm, xhtml |
| `json` | json |
| `python` | py, py3, pyi, bzl, bazel |
| `rust` | rs |
| `tsx` | tsx |
| `typescript` | ts, cts, mts |
| `yaml` | yaml, yml |

A file with syntax newer than its grammar doesn't parse. The newest Go grammar, v0.25.0, knows neither `new(1)`, a `new` given a value, nor a method with type parameters, as `func (t T) M[P any]()`. The newest TypeScript grammar, v0.23.2, refuses `using` as a value, as in `f(using)`: rename the variable there. Else take the file out with a `!` path, or use a `regex`.

## Settings

```toml
[keys]
"db.engine" = { scope = "project", values = ["sqlite", "postgres"] }

[[rule]]
title = "Use SQLite"
paths = ["src/**"]
rules = [{ key = "db.engine", op = "=", value = "sqlite" }]
why = """
There is no database to run.
"""
```

| Key in `[keys]` | Holds |
| --- | --- |
| `scope` | `"project"`: all rules on it must agree. `"file"`: only rules about the same file |
| `values` | optional: the only values allowed |
| `source` | optional, for `"project"`: the `path` of a `.json` or `.toml` file, and `at`, the names leading to the value |

| `op` in `rules` | `value` | Allows |
| --- | --- | --- |
| `=` | text, a number, `true` or `false` | that value |
| `!=` | text, a number, `true` or `false` | every other value |
| `<` | a number | smaller numbers |
| `<=` | a number | that number and smaller ones |
| `>` | a number | larger numbers |
| `>=` | a number | that number and larger ones |
| `in` | a list of one type | one of the listed values |
| `not in` | a list of one type | none of the listed values |

All rules on one key use one type: text, numbers, or `true` and `false`.

The file in `source` must exist, and `ignore` must not cover it.

## File checks

```toml
paths = ["docs/{page}.md"]
exists = ["docs/images/${page}.png"]
```

| Key | Holds when |
| --- | --- |
| `forbidden = true` | nothing matches `paths` |
| `exists` | every listed path exists |
| `absent` | no listed path exists |

| Key | The rule applies when |
| --- | --- |
| `if` | every listed path exists |
| `unless` | no listed path exists |

`exists`, `absent`, `if` and `unless` may use what `paths` remembered: `${name}`, or `${name:pascal}` for `UserCard` from `user-card`.

When a rule has several `paths`, each one without `!` must remember the names you use.

A folder exists while a file lies in it.

### A drawn tree

```toml
tree = { within = '(?s)<files>(.*?)</files>', omit = ["**/.*", "LICENSE"] }
```

| Key in `tree` | Holds |
| --- | --- |
| `within` | a regular expression with exactly one group in parentheses, which holds the tree. Its first match counts |
| `omit` | optional: [path patterns](#path-patterns) the tree may leave out, with all below them. What it lists of them has to be there |

#### How it is read

| In the tree | Means |
| --- | --- |
| a line | one path, up to the first space. The rest describes it |
| a line further in | something in the folder above it. Below a file, it goes on with the description |
| `├──`, `└──` and `│` | the same as spaces, so the output of `tree` can stand there. What follows `├──` or `└──` is always a name |
| a folder with nothing below it | the folder and all in it |
| a folder with something below it | the folder, and all in it has to be listed |
| `*.svg`, `<name>/` | every path it matches, at least one. What stands below is what they have in common: it has to be in one of them, and what else they hold needn't be listed |

It is compared with the files canon checks, so it needn't list those that `ignore` and `gitignore` leave out. A folder that `ignore` covers, or a Git submodule, may be listed once the folder is there, also as `<name>/`. A file canon doesn't check may not. One that `gitignore` leaves out may not, since a fresh clone lacks it. Links to other files count here, though canon doesn't follow them.

A rule with `tree` can't use `forbidden` or `kind = "dir"`.

## Path patterns

Paths start at the project's folder: the one that holds `canon.toml`, or the `.canon/` folder.

| Pattern | Matches |
| --- | --- |
| `src/*.go` | `src/a.go`, not `src/x/a.go` |
| `src/**` | `src` and everything in it |
| `src/**/*.go` | `src/a.go` and `src/x/a.go` |
| `src/?.go` | `src/a.go`, not `src/ab.go` |
| `!src/old/**` | takes these paths out again |
| `src/{name}.ts` | `src/card.ts`, and remembers `card` |
| `src/{name:matches(^use)}.ts` | `src/use-card.ts`, not `src/card.ts` |

`{name}` takes one part between two slashes, of letters, digits, `-` and `_`. The same name twice must be the same text. The expression in `matches()` may match anywhere in it.

`[` and `]` are plain characters. Links to other files are never followed.

Each path without `!` must match something, except in a shared rule and in one with `forbidden` or `absent`.

## Common problems

| Canon says | Do |
| --- | --- |
| `is held by src/a.go` | remove the text from that file |
| `is held by no governed file` | add the text to one of the files |
| `is not held by src/a.go` | add the text to that file |
| `src/a.tsx needs src/a.test.ts` | add the missing file |
| `src/a.cjs is forbidden` | delete or move the file |
| `needs src/b absent` | delete or move `src/b` |
| `lists src/a.go` or `leaves out src/a.go` | correct [the tree](#a-drawn-tree), or write it into `omit` |
| `matches no file` or `matches no folder` | the files were moved or deleted: fix `paths`, or delete the rule |
| `Conflict:` | [fix the clash](fix-a-clash.md) |
| `states no check` | add a check to the rule |
| `can hold on no file` | no text can match the pattern: correct it |
| `source matched no item` | correct `source`, or the file it reads |
| `capture did not participate` | the expression matched without its group: write the group so that every match fills it |
| `no claim uses it` | delete the pattern |
| `does not parse as go` | the code is broken, or newer than canon's parser: take the file out with a `!` path |
| `larger than the file limit` | the file is over 8 MiB: take it out with a `!` path, or add it to `ignore` |

A path with a character that doesn't print is shown in quotes, such as `"a\nb.go"`.

If the rules file itself has a mistake, canon reports only that. Fix it first, then check again.
