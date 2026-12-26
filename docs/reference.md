# Canon reference

[Back to the README](../README.md)

## What it does

### Exit codes and refusals

Each refusal prints a message and exits 2:

- an unknown command or extra argument: `usage: canon check [--skip <title>]... | canon show <path>... | canon uncovered | canon --version | canon help`;
- `canon.toml` is missing: `canon: canon.toml not found`;
- `version` is not 4 in any rules file: `canon: <file> has version <v>, and this canon reads version 4`;
- a file `uses` lists is missing: `canon: <file> not found`;
- both `canon.toml` and `.canon/` exist: `canon: canon.toml and .canon/ both exist; keep one`;
- `.canon/` lacks its root file: `canon: .canon/ has no canon.toml`;
- `.canon` is a file: `canon: .canon must be a folder`;
- `--skip` names no rule, or the same one twice: `canon: --skip "<title>" names no rule`;
- `canon show` or `canon uncovered` on a `canon.toml` with schema problems: `canon: <first problem>`;
- `canon.toml` or the project folder cannot be read: `canon: <reason>`.

### Guidance for agents

Every run ends with a `hint:` line and a `next:` line for an agent reading the output:

- `hint:` what the result means;
- `next:` the command or action to take next.

Passing `canon check` (exit 0):

```
hint: no problems
next: add each new rule to canon.toml, then run canon check again
```

Failing `canon check` (exit 1):

```
"Return errors instead of panicking": not contains "panic(" is held by src/run.go
  why: Panics crash the CLI without printing the exit code or guidance lines.
"Test every component": src/ui/card.tsx needs src/ui/card.test.ts
  why: Every component carries a colocated test so UI changes stay covered.
hint: 2 problems
next: fix each problem printed above, then run canon check again
```

`canon show src/run.go` (exit 0):

```
"Use SQLite for storage"
  why: The app ships as one binary with no database to operate.
  rejected "Postgres": Needs a server to run and back up.
"Return errors instead of panicking"
  why: Panics crash the CLI without printing the exit code or guidance lines.
hint: 2 matching rules
next: follow each rule printed above, then run canon check
```

Refusal (exit 2):

```
canon: canon.toml not found
hint: canon could not read the rules
next: fix what the line above names, then run canon check again
```

### The rules file

Canon uses TOML for its multiline strings, numeric values, and strict parsing.

`canon.toml` starts with its version, two lists and a `[keys]` table, then a `[patterns]` table holding each regular expression claims use, then one `[[rule]]` table per rule:

```toml
version = 4
ignore = [".git/**", "build/**"]
uses = []

[keys]
"db.engine" = { scope = "project", values = ["sqlite", "postgres"] }

[[rule]]
title = "Use SQLite for storage"
paths = ["src/**"]
rules = [{ key = "db.engine", op = "=", value = "sqlite" }]
why = """
The app ships as one binary with no database to operate.
"""

[[rule.rejected]]
option = "Postgres"
why = """
Needs a server to run and back up.
"""

[[rule]]
title = "Return errors instead of panicking"
paths = ["src/**", "!src/generated/**"]
claims = [{ op = "not contains", value = "panic(" }]
why = """
Panics crash the CLI without printing the exit code or guidance lines.
"""
```

- `title` names the rule in a few words, unique in the file.
- `paths` lists the path patterns the rule applies to, at least one; a pattern starting with `!` removes paths, as [Which paths a pattern matches](#which-paths-a-pattern-matches) describes.
- `why` is required prose explaining the rule, printed indented beneath every problem its rule causes, every clash (labeled by each rule's title), and every `canon show` match; write it as a multi-line string, one sentence per line.
- `kind` is `"file"` or `"dir"`, and limits `paths` to files or to folders; without it `paths` matches both.
- `claims` is a list of Text checks, each `{ op, value }` or `{ op, pattern }`, as [Text](#text) describes; `pattern` names an entry in `[patterns]`, as [Named patterns](#named-patterns) describes.
- `sync` compares text captured in different files, as [Cross-file Text](#cross-file-text) describes.
- `rules` is a list of Value checks, each `{ key, op, value }`, on a key in `[keys]`, as [Value](#value) describes.
- `forbidden`, `exists`, `absent`, `if` and `unless` are the Path checks, as [Path](#path) describes.
- `rejected` optionally lists options the rule turned down, each a `[[rule.rejected]]` table of `option` and `why`, kept when the rule is edited and printed by `canon show` beneath the rule's `why`; `why` is a multi-line string, one sentence per line.

A rule holds at least one check: a claim, a `sync` comparison, a value rule, `forbidden`, `exists` or `absent`.
A rule with none states nothing canon can check, and `canon check` reports it.
`canon check` reports a problem for any other key, a value of the wrong type, or a missing `title`, `paths`, or `why`.
A TOML syntax error names the line number, and a schema problem names the key and, when known, the rule's quoted title.

`[keys]` names every setting a value rule may use, each with a `scope` of `file` or `project` and, optionally, the `values` it allows and the `source` its value is read from, as [Value](#value) describes.
`ignore` lists path patterns canon skips.
`gitignore = true` makes canon also skip what the root `.gitignore` and `.git/info/exclude` ignore, read by canon itself with no git, with `.gitignore` deciding where the two disagree: blank lines and `#` comments are skipped, a trailing `/` matches only folders, a `/` elsewhere anchors a pattern to the root, `*`, `?`, `[...]` and `**` match as in git, `!` re-includes a path whose folder is not ignored, and the last matching line decides.
`.git/info/exclude` holds a clone's own local files, which no tracked file should name.
Nested `.gitignore` files and the user's global excludes are not read, so every machine with the same clone gives the same answer; list such paths in `ignore`.
Without `gitignore`, or with `false`, canon reads no `.gitignore`.
`canon show` compares patterns alone, so it prints the rules of an ignored path too, though `canon check` never applies them there.
`uses` lists shared rules files to check with the project's own, as [Shared rules files](#shared-rules-files) describes.
`version` is the file format's version, an integer, which is 4 today.
Canon refuses a file with any other version, or none, and exits 2.
`ignore` and `uses` are required arrays of strings, and `[keys]` is a required table, all before the first `[[rule]]`, as TOML requires of top-level keys.
Any other top-level key is a problem.

Edit a rule in place when it changes, update its `why`, and record turned-down alternatives in its `rejected` list.

#### One file or a folder

A project may split its rules across a `.canon/` folder in place of `canon.toml`, never both.
Canon reads every `.toml` file in `.canon/` in name order, `.canon/canon.toml` first, and enforces all of them as one rule set:

- every file starts with the same `version`;
- `ignore`, `gitignore` and `uses` live only in `.canon/canon.toml`;
- `[keys]`, `[patterns]`, `[[rule]]` and `[[skip]]` tables may sit in any file, and a key, pattern or rule title defined twice across files is a problem naming both;
- a rule may name a pattern from another file, and clashes are found across all files as in one;
- a file with no rules, keys, patterns or skips, a file not ending in `.toml`, or a subfolder is a problem.

Each schema problem from the folder starts with its file, as `.canon/docs.toml: "Rule one": missing why`, and the why under a problem or in `canon show` names its file, as `why (.canon/docs.toml):`.
A project with one `canon.toml` and no shared files prints these lines without the file's name.

#### Shared rules files

`uses` names rules files the project shares with others, such as a team's or a language's, each by its path from the project's root, written with `/`:

```toml
uses = ["team/go.toml", "team/docs.toml"]
```

Each one is a `.toml` file inside the project, so a copy or a Git submodule both work.
Canon downloads nothing, and reports a path that leaves the project or passes through a symlink, so every machine with the same clone gives the same answer.

A shared file is written and read like any other file in `.canon/`: it starts with `version`, may hold `[keys]`, `[patterns]` and `[[rule]]` tables, and leaves `ignore`, `gitignore`, `uses` and `[[skip]]` to the project.
Its rules are enforced with the project's own, clashes between the two included, and its keys and patterns may be used by either.
A project with no use for part of a shared file is no problem, so three reports are left out for it:

- a rule path that matches nothing;
- a `contains` or `matches` claim of a rule that governs no file;
- a pattern no claim uses.

A shared rule whose paths are misspelled is therefore not reported; `canon show <path>` prints the rules that govern a file, each with the file it comes from.

#### Leaving a rule out

A `[[skip]]` table leaves one rule out for named paths and keeps the reason, for one of the project's own rules or a shared one:

```toml
[[skip]]
rule = "Return errors instead of panicking"
paths = ["src/legacy/**"]
why = """
The old importer is deleted next month.
"""
```

`rule` is the rule's title, `paths` lists at least one path pattern, none starting with `!`, and all three keys are required.
The rule then checks nothing on those paths, as if its own `paths` excluded them, so what [Clashes](#clashes) says about `!` patterns holds for it too, and a rule skipped on every path it governs is left out of clashes.
`canon show` still prints the rule for a skipped path, with its why, and then each skip's paths and why.
`canon uncovered` lists a path whose every rule is skipped, since nothing checks it.
A skip pattern that matches no path the rule governs, after its `!` patterns, `if` and `unless`, is reported, so a skip goes when the files it was for do:

```
"Return errors instead of panicking": skip src/legacy/** matches no path the rule governs
```

`canon check --skip "<title>"` leaves a whole rule out for one run, and may be repeated.
The rules file is unchanged, a pattern only that rule uses is not tested, and the output names each rule left out:

```
left out for this run: "Return errors instead of panicking"
hint: no problems, with 1 rule left out
next: run canon check without --skip before calling the work done
```

Leave `--skip` out of hooks and CI, where every rule should hold.

### Text

A claim is a TOML table of `op` and either `value` or `pattern`, and optionally `each`, stating what the governed files hold:

| op | takes | holds when |
| --- | --- | --- |
| `contains` | `value`,&nbsp;text | some governed file contains it |
| `not contains` | `value`,&nbsp;text | no governed file contains it |
| `matches` | `pattern`,&nbsp;a&nbsp;name&nbsp;in&nbsp;`[patterns]` | some governed file matches its regex, where `^` and `$` match at every line boundary |
| `not matches` | `pattern`,&nbsp;a&nbsp;name&nbsp;in&nbsp;`[patterns]` | no governed file matches its regex |

A rule's claims are tested against the regular files its `paths` match.
Folders are ignored, regular expressions use Go's RE2 syntax, a `contains` or `matches` claim passes once any governed file holds it, and a `not contains` or `not matches` claim fails naming every governed file that holds it:

```
"Run canon check": contains "canon check" is held by no governed file
"No panic": not contains "panic(" is held by src/run.go, src/cli.go
```

A `contains` or `matches` claim with `each = true` must hold in every governed file instead of in one, and fails naming every governed file that does not hold it.
`each` is refused on `not contains` and `not matches`, which already hold in every governed file.
An `each` claim whose paths govern no file is reported like any required claim, as held by no governed file, beside the stale pattern:

```toml
[[rule]]
title = "Every part pins its allocations"
paths = ["lib/*/*_test.go"]
claims = [{ op = "contains", value = "testing.AllocsPerRun(", each = true }]
```

```
"Every part pins its allocations": each contains "testing.AllocsPerRun(" is not held by lib/safe/safe_test.go
```

A required claim whose regex no text can match, such as a pattern `never` holding `^a^`, is reported on its own as `"No empty match": matches never ('^a^') can hold on no file`.

#### Named patterns

Every regular expression a claim uses is defined once in the top-level `[patterns]` table, under a name, with texts it must match and texts it must not:

```toml
[patterns.legacy]
regex = '(?i)legacy'
hits = ["legacy fields", "LegacyKey"]
misses = ["legal paths only"]

[[rule]]
title = "No legacy handling"
paths = ["src/**"]
claims = [{ op = "not matches", pattern = "legacy" }]
why = """
Canon reads only the current format.
"""
```

- The name is lowercase words joined by `-`, such as `legacy` or `closed-set-field`.
- `regex` uses Go's RE2 syntax and is compiled with `(?m)`, as every claim is.
- `hits` and `misses` each list at least one text.
  `canon check` reports a hit the regex does not match and a miss it does match, so a wrong regex fails before any file is read.
  Each sample is tested as if it were a whole file's contents.
- `matches` and `not matches` take `pattern` and never `value`.
  `contains` and `not contains` take `value` and never `pattern`.
- `matches` and `not matches` read only text, a code pattern as well as a regular expression.
  A file with a zero byte in its first 8,000 bytes is binary, as git has it: `not matches` passes over it, and a `matches` claim that fails says which files are binary.
  `contains` and `not contains` read every file.
- A pattern no claim names is reported as `patterns.<name>: no claim uses it`.
- A problem names the pattern and shows its regex: `"No legacy handling": not matches legacy ('(?i)legacy') is held by src/a.go`.

`canon show` and `canon uncovered` refuse a `canon.toml` with a schema problem in `[patterns]` or in a claim's `pattern`, as they refuse every schema problem.
Both still work when a sample is misjudged, which only `canon check` reports.

#### Code patterns

A pattern can hold code in place of a regular expression; canon matches it on each file's syntax tree, parsed with the language's tree-sitter grammar:

```toml
[patterns.panic-call]
language = "go"
code = "panic($$$ARGS)"
hits = ["func f() { panic(1) }"]
misses = ["func f() { recover() }"]
```

- A pattern holds `regex` or `code`, never both, and `code` needs `language`.
- `language` names one of eleven languages, each parsed by its tree-sitter grammar's own Go module, and a claim naming a code pattern governs only the files among its paths with that language's suffixes:

  | Language | Suffixes | Language | Suffixes |
  | --- | --- | --- | --- |
  | `bash` | bash, bats, cgi, command, env, fcgi, ksh, sh, tmux, tool, zsh | `python` | py, py3, pyi, bzl, bazel |
  | `c` | c, h | `rust` | rs |
  | `css` | css, scss | `tsx` | tsx |
  | `go` | go | `typescript` | ts, cts, mts |
  | `html` | html, htm, xhtml | `yaml` | yaml, yml |
  | `json` | json | | |

- Canon built by a plain `go install` parses all eleven; a code pattern in any other language is refused.
- `$NAME` stands for one named node, `$$$NAME` for any run of nodes, and `$_` and `$$$` for either without a name; the same `$NAME` used twice must match the same text.
  Placeholders outside quotes and comments become names the grammar accepts, as ast-grep's `expando_char` makes them: `µ` in go, python and rust, `𐀀` in c, `_` in css, and `$` itself elsewhere.
  So `code` must not hold `µ` or `𐀀` where they stand for `$`, and in css `code` must not name what a placeholder becomes, as `_X` for `$X`; other names that start with `_`, such as the selector `._card`, stay literal.
- A node whose whole text is a placeholder is the placeholder, so `$X` in bash, which bash parses as an expansion, stands for one node too.
- `code` must parse as one declaration, statement or expression of the language, and so must each sample; Go code is parsed after a `package` line, and every other language as a whole file, as ast-grep parses it.
- Comments in governed files are skipped.
- A governed text file that holds the pattern's longest literal but does not parse is reported with the pattern's language, as `lib/a.go: does not parse as go` or `lib/a.py: does not parse as python`.
  A valid file is reported too when it uses syntax newer than its language's grammar: tree-sitter-go v0.25.0 knows neither `new(1)`, a `new` given a value, nor a method with type parameters, as `func (t T) M[P any]()`.
  Leave such a file out of the rule with a `!` pattern in its `paths`, or hold it with a `regex` pattern.
- Two code claims clash when the forbidden pattern covers the required one, as `$PKG.Fatal($$$A)` covers `log.Fatal($$$A)`.
  Otherwise canon searches every tree the language's grammar allows for a file that holds the required pattern and lacks the forbidden one.
  When no such tree exists they clash, as `$$$A + 1` clashes with a ban on `$X + 1` in Go, since a sum always has a left side.
  When the search finds a file, canon parses it back and checks both patterns against it before reporting that the claims do not clash.
- Two required code claims clash when no tree holds both.
- The search runs over a model of the language's syntax trees built from its grammar's `grammar.json` and `node-types.json`, generated into canon from the pinned grammar.
  Where the model cannot follow the grammar exactly, it allows more trees than the language has, never fewer, so a search that finds no tree proves that no such file exists either:
  - precedence and associativity are ignored, so the model holds trees a parser would group another way;
  - a token defined by a regular expression, such as an identifier or a number, takes any text;
  - a token the grammar's external scanner makes, or a node renamed from one, takes any text, and one the tree hides takes no place;
  - a hidden rule that refers to itself allows any sequence of the node types it can reach;
  - a node type that `node-types.json` gives children is never treated as a leaf, even when its grammar rule is a single token;
  - a pattern node that has no children may hold its own text, whatever children the grammar gives its type;
  - comments are left out, since patterns skip them.
  Because the model allows more trees than the language, a file the search finds may not be real code, so canon parses it back before relying on it.
- Canon warns instead of deciding when a pattern that covering did not settle uses the same placeholder twice, when the file the search built does not parse back, or when the search passes its limit.
- A code claim is not compared with a text claim, nor with a rule that bans paths its paths overlap; canon warns instead.

#### Cross-file Text

A `sync` entry compares captures from one source file with captures from each regular file governed by the rule.
Use `relation = "subset"` to require every source value in each target.
Use `relation = "equal"` to also reject extra target values.

```toml
[[rule]]
title = "The reference documents the current rule format"
paths = ["docs/reference.md"]
sync = [{ path = "src/rules/rules.go", source = '^const Version = ([0-9]+)$', target = '^version = ([0-9]+)$', relation = "equal" }]
why = """
The example uses the format version Canon accepts.
"""
```

- `path` names a literal regular file under the project root.
  `path`, `source`, `target` and `relation` are required.
  The source must be visible after applying ignore patterns and skipping symlinks.
- `source` and `target` are regexes with exactly one capture group.
  Optional `source_within` and `target_within` regexes also take one capture group.
  Each captured region is a separate input to the item pattern, with its own start and end anchors.
- Captures compare byte for byte.
  An empty capture is a value, the empty text.
  Duplicate values count once.
  A source with no items or a supplied region pattern with no matches fails.
  A target with no items is an empty set.
  An unmatched capture fails.
  Each side allows up to 1,024 regions and 1,024 item matches per file before deduplication.
- A rule with `sync` needs a regular-file match for each positive path pattern after exclusions.
  Gates can skip the comparison for a matched file.
  A rule with `sync` cannot use `kind = "dir"` or `forbidden = true`.

Canon compares the captured contents during `check`.
The `sync` check does not take part in rule clash analysis.

### Value

A value rule declares a constraint on a named setting in `[keys]`, and canon checks that the rules governing the same project or path can all agree on a value.
It reads no file unless the key names a [source](#a-value-read-from-a-config-file).
Each value rule is a TOML table of `key`, `op` and `value` that allows a set of values for its key:

| op | value | allows |
| --- | --- | --- |
| `=` | text,&nbsp;number&nbsp;or&nbsp;bool | exactly that value |
| `!=` | text,&nbsp;number&nbsp;or&nbsp;bool | every value but that one |
| `<` | number | numbers below that value |
| `<=` | number | numbers at or below that value |
| `>` | number | numbers above that value |
| `>=` | number | numbers at or above that value |
| `in` | non&#8209;empty&nbsp;list&nbsp;of&nbsp;one&nbsp;type | one of the listed values |
| `not in` | non&#8209;empty&nbsp;list&nbsp;of&nbsp;one&nbsp;type | none of the listed values |

When the key lists `values`, each rule is first narrowed to those values.
For example, on a `db.engine` key that allows only `sqlite` and `postgres`, the rules `!= "sqlite"` and `!= "postgres"` clash.
Numbers are integers or finite floats, compared as exact reals.
So `1` and `1.0` are one number, and no number is both `< 80` and `>= 80`.

A key's `scope` says which value rules are compared:

- `file`: for each path, the value rules on the key from every rule governing that path.
- `project`: every value rule on the key, wherever its rule's paths sit.

Even when a key lists no `values`, its value rules must use one type, whichever paths they govern, and canon reports a mix, as in `k: rules mix number and bool values`.
A rule whose `if` or `unless` leaves it no file to govern takes no part in this.
A bool is only ever `true` or `false`, so where two rules on one key are compared, `!= true` and `!= false` clash.

Every value rule applies to every path the rule matches.
A choice that differs by path is written as two separate rules.

#### A value read from a config file

A key of scope `project` may name the config file that sets it, so the rules on it are held to the setting itself and not only to each other:

```toml
[keys]
"test.coverage" = { scope = "project", source = { path = "package.json", at = ["jest", "coverageThreshold", "global", "lines"] } }

[[rule]]
title = "High coverage"
paths = ["src/**"]
rules = [{ key = "test.coverage", op = ">=", value = 80 }]
why = """
Core packages hold business logic that regressions hit hardest.
"""
```

`path` is a `.json` or `.toml` file inside the project, written with `/`, and `at` lists the table keys leading to the value, outermost first.
Canon parses the file and compares the value with each rule on the key:

```
"High coverage": test.coverage is 70 in package.json, and the rule allows >= 80
```

Numbers are compared by value, so `80` and `80.0` are the same.
A whole JSON number that fits a signed 64-bit integer is compared digit for digit.
Any other JSON number is compared as a 64-bit float, the way a decimal in a rule is.
It must equal the shortest decimal that names that float: `0.1` does, while `79.999999999999999` would become `80`, so it is a problem.
A number with more digits than Go's rational parser takes, about a million after the point, is a problem too.
Canon names the number, or its first 40 characters when it is longer:

```
keys test.coverage: package.json holds 79.999999999999999 at jest > coverageThreshold > global > lines, which cannot be compared exactly
```

A TOML decimal is a 64-bit float by TOML's own definition.

These are problems too, each starting with `keys <key>:`:

- the file is missing, ignored, unreadable or does not parse;
- the file holds nothing at `at`, or holds something other than text, a number canon can compare, or a bool;
- the key lists `values` and the file's value is not one of them.

Canon reads the value and never the tool's default, so a setting the file leaves out is reported.
A key no rule uses is not read, and neither is one used only by rules that a `[[skip]]`, an `if` or `unless`, or being shared leaves with no file to govern.
YAML, JSON with comments and config files written as code are not read.

### Path

The Path fields state which paths exist beside each path `paths` matches.
`paths` may hold captures: `{name}` matches one segment of `[a-zA-Z0-9_-]+` characters and binds it, the same name twice must bind the same segment, and `{name:matches(re)}` also requires the segment to match the unanchored RE2 pattern `re`.
A target in `exists`, `absent`, `if` or `unless` names a path with `${name}` for a bound segment, or `${name:pascal}` for it in PascalCase (splitting on `-` and `_`, so `user-card` and `user_card` become `UserCard`).
When a rule lists multiple positive `paths` patterns, every positive pattern must bind each capture its targets reference.

| field | value | holds when |
| --- | --- | --- |
| <code>forbidden&nbsp;=&nbsp;true</code> | bool | no path `paths` matches exists |
| `exists` | list&nbsp;of&nbsp;targets | for each match, every target exists |
| `absent` | list&nbsp;of&nbsp;targets | for each match, no target exists |
| `if` | list&nbsp;of&nbsp;targets | the rule applies to a match only when every target exists |
| `unless` | list&nbsp;of&nbsp;targets | the rule applies to a match only when no target exists |

For example, this rule needs a test beside every component except an area's index:

```toml
[[rule]]
title = "Test every component"
paths = ["src/{area}/{name}.tsx", "!src/{area}/index.tsx"]
exists = ["src/${area}/${name}.test.ts"]
why = """
Every component carries a colocated test so UI changes stay covered.
"""
```

And this one keeps migrations out of every package that has no schema:

```toml
[[rule]]
title = "Migrations live beside a schema"
paths = ["src/{name}"]
kind = "dir"
unless = ["src/${name}/schema.ts"]
absent = ["src/${name}/migrations"]
why = """
Packages without a schema should not hold orphaned database migrations.
"""
```

This one needs a nav component beside each AI provider's folder, turning the folder's name into PascalCase:

```toml
[[rule]]
title = "Each AI provider has a nav"
paths = ["src/providers/{provider:matches(ai$)}"]
kind = "dir"
exists = ["src/nav/${provider:pascal}Nav.tsx"]
why = """
Each AI provider needs a sidebar navigation entry to stay reachable in the UI.
"""
```

For `src/providers/openai`, the target is `src/nav/OpenaiNav.tsx`, and a folder such as `src/providers/stripe` is not matched, since its name does not end in `ai`.

Canon lists files rather than empty folders, so a folder counts as existing only when a file sits under it.
An `exists` target naming a folder passes once any file sits under it.
Each failure names the rule, the match and the target:

```
"Test every component": src/ui/card.tsx needs src/ui/card.test.ts
"No CI workflows": .github/workflows/ci.yml is forbidden
"Migrations live beside a schema": src/billing needs src/billing/migrations absent
```

### Which paths a pattern matches

A pattern matches paths relative to the folder holding `canon.toml`, at any depth.
`*` matches within one path segment, `**` matches any number of segments, and `?` matches one character other than `/`.
A `**` beside other characters in its segment, as in `src/gen**`, matches any text, `/` included.
A trailing `/**` also matches the folder itself, so `src/**` matches `src`, as minimatch and picomatch do.
A pattern starting with `!` removes the paths it matches from what the rule's other patterns match.
`{name}` and `{name:matches(re)}` are captures, as [Path](#path) describes.
Every other character, `[` and `]` included, matches only itself.

Paths matching `ignore` never count, so a project lists `.git/**` there to skip its git folder.
Canon never follows a symlink, so a symlink is governed by no rule, whatever its target.
Canon opens each folder of a governed path from the one before without following a link, and keeps the last folder it opened for the next file in it, so a folder moved or replaced while a check runs is read as it was when canon opened it.
`canon check` reads each file a claim tests, and reports a file larger than `fileLimit` in `src/cli/cli.go` as `<path>: cannot read: larger than the file limit` instead of reading it.
No binary file is too large when only `matches` and `not matches` claims govern it and no [cross-file check](#cross-file-text) reads it, since canon then reads just its first bytes.
When a path holds invalid UTF-8 or a non-printable character, canon prints it written in Go's quoted form, as `"a\nb.go"`, so each problem stays on one line.
Canon needs no version control.

A rule whose `paths` match no path of its `kind`, once its `!` patterns are applied, is stale, and reported as `"No old files": src/old/** matches no file`, or `matches no folder` for `kind = "dir"`.
A `forbidden` rule and a rule with an `absent` list are never stale, since their point is that nothing matches.

### Clashes

A clash is two rules that no files could satisfy together, found from the rules alone, so a clash shows before anyone writes the files.
Every clash line names the rules and an example: a text, a path or the values each rule allows.
A rule with several value rules on the key lists them joined by `and`, as `"Coverage range" allows >= 80 and <= 90`.

Two rules are compared only when neither has `if` or `unless`.
A gate that is off on the tree makes every rule under it pass, so gated rules are left to the check against the tree.

- **Text against Text.** A required claim (`contains`, `matches`) and a forbidden claim (`not contains`, `not matches`) clash when every text the required claim accepts is one the forbidden claim bans, and every path the required rule governs is governed by the forbidden rule.
  A required claim holds as long as some governed file holds it, so the required rule's paths must lie inside the forbidden rule's, not merely overlap them.
  A required claim with `each = true` must hold in every governed file, so it clashes once the two rules' paths overlap: a path both patterns match, such as `lib/pool/pool_test.go` for `lib/*/*_test.go` and `lib/pool/**`, would have to hold and not hold the text.
  The paths are compared as patterns, without the files: two rules on `src/**` and `src/*.go` clash even in a project holding no `.go` file yet.
  For example, `contains "foo"` and `not matches "f.o"` clash, while `contains "foo"` and `not contains "bar"` do not.
  Clashes are worked out for text files, so those two clash although a [binary file](#text) holding `foo` would pass both: a rule meant for binary files names their paths, and the other leaves them out with a `!` pattern.
- **Two forbidden claims** never clash, since a file holding neither meets both.
- **Two required claims** clash when one file must hold both and no text holds both, such as `matches '\Apackage main'` and `matches '\Apackage lib'`, which both fix how a file starts.
  One file must hold both when both claims have `each = true` and their paths overlap, when a plain claim's paths lie inside an `each` claim's, or when both are plain claims on the same single literal path.
  Two plain claims on a pattern matching more than one path never clash, since two files can each hold one, and two `contains` claims never clash, since one file can hold both texts.
  Two claims of one rule are compared too, and so is each pair of claims, not three at once.
  A clash names the shared path, or the rules' patterns when both rules share them, so a clash found from the patterns alone shows the file that would break one of the rules: `Conflict: "Starts main" and "Starts lib" cannot both hold on src/*.go: no file can hold both "Starts main" each matches "\\Apackage main" and "Starts lib" each matches "\\Apackage lib"`.
- **Value against Value.** Value rules on one key clash when no single value is allowed by all of them, compared all together, since three rules can rule out every value even when no two of them do.
  A `project` key is compared from the rules alone.
  A `file` key is compared from the rules alone when one rule's paths lie inside the paths of every other rule on that key, all of those rules share the same `kind`, and none uses a `!` pattern.
  Otherwise canon checks the key on each matching path in the tree.
- **Text or Value against Path.** A rule clashes with a `forbidden` rule that bans every path one of its patterns can match, since canon reports a pattern that matches nothing, so the rule needs a path the other bans.
  Every rule whose patterns must match something is compared this way, whatever it checks.
  A shared rule, and one with `forbidden` or `absent`, may match nothing, so it is not.
  The two rules must share a `kind`, or the ban must have none.
  For example, `paths = ["src/*.go"]` with a claim and `paths = ["src/**"]` with `forbidden = true` clash, as `"Needs" needs a path matching src/*.go, which "Bans" forbids`.
- **Path against Path.** An `exists` target clashes with a `forbidden` rule, with an `absent` list of the same rule, or with an `absent` list of another rule whose `paths` begin with the requiring rule's patterns in the same order, so every file binds its captures through the same pattern in both, when every path the target can name is one the other bans, and the banning rule has no `kind`.
  An `exists` target can be met by a file or by a folder holding one, so a ban limited to one kind is not compared.

For regex-based Text and Path comparisons, Canon searches two state machines together for a string the first accepts and the second rejects.
This searches the intersection of the first pattern and the complement of the second.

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

- an `exists` target ignores capture `matches(...)` filters, which widens the target and can only hide a clash;
- an `exists` target treats a repeated capture as independent segments and `${name:pascal}` as any segment, which widens the target and can only hide a clash; when a `forbidden` or `absent` pattern uses either, canon skips the comparison;
- a `forbidden` rule or an `absent` list whose rule has a `kind` is not compared with an `exists` target;
- an `exists` target that a `forbidden` rule's `!` patterns might leave free, and an `absent` list whose rule has `!` patterns, are not compared, with a warning;
- a Text pair is not compared when a `!` pattern might leave the required claim a file the forbidden claim does not govern;
- two paths patterns are taken to overlap only when canon finds a path both match, so a pair whose overlap is not decided within the search limit is not compared, with a warning when either claim states code;
- an `exists` target is compared against another rule's `absent` list only when the banning rule's `paths` begin with the requiring rule's patterns in the same order, since otherwise their captures bind apart;
- a pair whose search hits the fixed limits in `src/engine/text/machine.go` (`stateLimit` on states visited or `workLimit` on the steps it takes) is skipped without failing; canon prints `warning: "Codex review" and "No agent flags" were not decided within the search limit` instead.

Two `contains`-style claims, `contains` against `not contains`, need no search: they clash exactly when the forbidden text is part of the required text.
Any other Text pair first finds the shortest text the required claim accepts; when the forbidden claim does not hold on it, the pair cannot clash.
Only a pair that test leaves open is searched in full.

### What it checks

`canon check` reports:

- two rules with the same title;
- a file that is not valid TOML, an unknown key, a value of the wrong type, or a missing required field;
- a regular expression that does not compile, in a claim or a capture;
- a value rule whose key is not in `[keys]`, or whose `op` is not an operator;
- a value rule whose value has the wrong type, is outside the key's `values`, or is `inf`, `-inf` or `nan`;
- a claim whose `op` is not one of the four, or whose value is not text;
- a target naming a capture its rule's `paths` do not bind;
- a rule with no check;
- a rule whose paths match nothing, as [Which paths a pattern matches](#which-paths-a-pattern-matches) describes;
- two rules that clash, as [Clashes](#clashes) describes;
- a `matches` claim whose pattern no text can match;
- a claim the governed files break;
- a `sync` comparison that cannot extract its inputs or whose captured values differ under its relation;
- a Path check the tree breaks.

While any schema problem remains (invalid TOML, unknown keys, bad types, invalid regexes, or unbound captures), `canon check` stops after reporting those and skips clash, stale, and file checks.
