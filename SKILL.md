---
name: canon
description: Write, revise, or troubleshoot rules in canon.toml. Use for checkable file, text, or declared-value constraints, or to diagnose Canon schema errors, stale patterns, conflicts, and failed checks.
---

# Canon rules

Run commands from the project root, the folder holding `canon.toml` or `.canon/`, never from inside `.canon/`, where only part of a split config is seen.
Before editing governed files, run `canon show <path>...` and read each matching rule's `why` and rejected alternatives.
For syntax, see the [reference](docs/reference.md), whose sections are **Top of the file**, **A rule**, **Text checks**, **Patterns**, **Settings**, **File checks** and **Path patterns**.
To do one thing, such as skipping a folder or fixing a clash, see the pages listed in [Start here](docs/start.md#what-next).

## Choose a check

- **Text** uses `claims`.
  Positive `contains` and `matches` need a match in at least one governed file.
  Negative claims fail if any governed file matches.
  `matches` and `not matches` take `pattern`, the name of an entry in `[patterns]`, such as `{ op = "not matches", pattern = "legacy" }`.
  Define each pattern once as `[patterns.<name>]` with `regex`, at least one `hits` text it must match, and at least one `misses` text it must not.
  `canon check` tests every sample.
  Regexes use Go's RE2 syntax, with `^` and `$` matching at line boundaries.
  A pattern can hold code in any of canon's eleven languages in place of `regex`, as `language = "go"` and `code = "panic($$$ARGS)"`, matched on syntax trees: `$NAME` is one node and `$$$NAME` any run of nodes.
  Add `each = true` to require a positive claim in every governed file.
- **Path** uses `forbidden`, `exists`, `absent`, or `tree`, which holds a drawn tree, such as a README's project structure, to the files.
  Use captures in targets such as `src/${name}.test.go` to require a companion per match.
  `if` and `unless` gate checks but do not define checks themselves.
- **Value** uses `rules` and keys declared in `[keys]` to compare declared constraints at project or file scope, and a key's `source` to hold them to a value in a JSON or TOML config file.
  Use Text claims for config files a `source` cannot read, such as YAML.

A trailing `/**` also matches its base folder.
Use `kind = "file"` or `kind = "dir"` to narrow scope.
Negative path patterns remove matches from the rule's scope.
When requirements differ by path, split them into separate rules with their own scopes.
Canon skips ignored paths and symlinks.

## Write and verify

Start a new config with `version = 4`, `ignore`, `uses = []`, and `[keys]` before the first `[[rule]]`.
To add a rule set shared between projects, copy it or add it as a Git submodule inside the project and list its `.toml` file in `uses`.
Each rule needs a unique `title`, at least one `paths` pattern, a multiline `why`, and a check.
Edit changed rules in place.
Leave a rule out for named paths only when the user agrees, with a `[[skip]]` table of `rule`, `paths` and `why`, and never pass a failing check by adding `--skip`.
Record meaningful alternatives with `[[rule.rejected]]`, giving each an `option` and a multiline `why`.

Prefer a check on the actual requirement over an exact quotation of surrounding documentation.
Try a passing and a failing case for each new check.
Use a temporary fixture if testing a failure would change unrelated files.

```toml
[[rule]]
title = "Each migration has a rollback"
paths = ["migrations/{name}.up.sql"]
kind = "file"
exists = ["migrations/${name}.down.sql"]
why = """
Each migration ships with a rollback for operators.
"""
```

Run `canon check` and use the output to decide what to fix.
Each problem is a line saying what failed, most often after the rule's quoted title with the rule's `why` indented below it, and the output ends with a `hint:` count and a `next:` step.
Run `canon uncovered` to list the files no rule governs, each one to cover with a rule or delete.

- **Exit 2:** Canon could not run.
  Check the directory, config version, and error message.
- **Exit 1:** Fix schema errors first, since they stop the tree check.
  For a stale pattern, check the path spelling, kind, and ignore list.
  Empty folders do not count, and `forbidden` and `absent` rules and the rules of a file in `uses` are exempt.
  For conflicts, reconcile the named rules' overlapping requirements.
  For failed checks, fix the files or revise the rule if the requirement changed.
- **Exit 0:** No problems, but there may be warnings.
  Inspect pairs manually when a search reaches its limit or Canon skips a comparison because of `!` patterns.
  Simplify regexes only if they still match the same texts.

Avoid making a check pass by adding an ignore or loosening a rule unless that change reflects the intended requirement.

Run `canon --version` to see which release is installed, and `go install github.com/whaaaley/canon@latest` when it is behind the newest tag.
A build outside a release prints `(devel)` or a pseudo-version, never a release tag.
