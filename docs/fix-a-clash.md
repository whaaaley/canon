# Fix two rules that clash

[Start here](start.md)

A clash means that no text file could ever meet both rules. Canon finds it from the rules, even before the files exist.

```
Conflict: "Name the reviewer" and "No agent flags" cannot both hold on src/review.go: "Name the reviewer" contains "--agent codex" requires "--agent codex", which "No agent flags" not contains "--agent" forbids
```

Read it in three parts:

| Part | Here |
| --- | --- |
| the two rules | "Name the reviewer" and "No agent flags" |
| where they meet | `src/review.go` |
| why both can't hold | one needs `--agent codex`, the other forbids `--agent` |

## Fix it

| If | Do |
| --- | --- |
| one rule is out of date | delete it |
| one file is an exception | leave it out of the wider rule: `paths = ["src/**", "!src/review.go"]` |
| the two rules are about different folders | narrow the `paths` of each |
| a limit is wrong | change its `value` |

## When canon isn't sure

```
warning: "Rule A" and "Rule B" were not decided within the search limit
```

This is not a failure. Canon couldn't tell whether the two rules clash, so look at them yourself. When both are patterns, give one of them a `hits` that the other rule accepts too: canon tries those first.

Canon never reports a clash that a text file could meet, but it can miss one. A binary file may meet both, since `contains` reads it and patterns skip it. Rules with `if` or `unless` are checked only against your files.
