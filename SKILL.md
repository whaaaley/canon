---
name: canon
description: "Keeps a project's rules in canon.toml checkable through the canon CLI: writes each rule with the paths it applies to, its why, and checks in Text, Value, or Path domains, and runs canon check until no rules clash, the files follow them, and none is stale. Use when adding, changing, or rewriting a rule, running canon show before editing, running or reading canon check, or setting up canon.toml."
---

Run every `canon` command from the folder holding `canon.toml`, as `canon check`
Canon reads `canon.toml` from the working directory, so another directory reads another rules file or none

Run `canon show <path>...` before changing files, reading each rule's quoted title, `why`, and `rejected` options as constraints the change must follow
`canon show` prints every rule whose paths match those files and exits 2 if `canon.toml` has schema problems, so running it first prevents breaking an existing rule or reviving a rejected option

Read [README.md](README.md) for the full schema, operators, and problem formats before writing a rule
`canon check` reports any unknown key, wrong type, or missing field as a schema problem

Add each rule the work makes as a new `[[rule]]` table, with a unique `title`, its `paths`, a non-empty `why` explaining the rule, and at least one check: a claim, a value rule, `forbidden`, `exists`, or `absent`
`canon check` reports any rule missing `title`, `paths`, a non-empty `why`, or a check, and prints `why` indented beneath every problem its rule causes

Pick `claims` for regular file contents, `rules` for declared settings checked only against other rules on `[keys]`, and `forbidden`, `exists`, or `absent` (with optional `kind`, `if`, and `unless`) for file and non-empty folder presence
Value `rules` read no files, `claims` ignore folders, and Path checks count a folder only when at least one file sits under it

Write each check as the rule itself, holding exactly when the rule is followed
A check that holds whatever the code does passes every run while the rule is broken

Split a choice that differs by path into two rules, using a `!` pattern in `paths` to leave paths out, rather than one rule with mixed checks
Every check in a rule applies to every path the rule matches, so a mixed rule clashes with itself

Change a rule by editing it in place, updating its `why`, and adding each turned-down option to its `rejected` list as a `[[rule.rejected]]` table with `option` and a multi-line `why`
The file holds only the rules that stand, `canon check` prints `why` under every problem it causes, and `canon show` prints both `why` and `rejected` so turned-down options stay visible

Show the user every rule you add, change, or remove in `canon.toml` before running `canon check` on it
Canon checks the rules as written, so a rule loosened until the files pass goes unnoticed unless a person reads the change

Leave `[keys]` and `ignore` for the user to widen, showing each key, scope, or ignore pattern a rule needs added
An agent widening either weakens what `canon check` requires without the user's sign-off

Write a new `canon.toml` starting with `version = 3`, `ignore`, `uses = []`, and a `[keys]` table before the first `[[rule]]`, as [README.md](README.md) shows
Canon refuses any other version or a non-empty `uses` list with exit 2

Run `canon check` until it exits 0, fixing each problem it prints
Exit 1 lists schema errors first and skips clash, stale, and file checks until they pass; exit 2 is a refusal whose `next:` line names the fix

Follow the `next:` line Canon prints after every run, reading its `hint:` first
`hint:` summarizes the result and `next:` names the single step to take

Fix a broken check by changing the files to follow it, or by editing its rule with the user's acceptance, never by loosening the check
`canon check` tests every Text and Path check against the tree, so loosening a check hides a broken rule

Fix a clash by editing one of the rules it names, reading the example or allowed values on the `Conflict:` line alongside each rule's printed `why`
`canon check` reports a clash only when no files can satisfy all named rules together, so no file edit can clear it

Fix a stale rule (`matches no file` or `matches no folder`) by updating its `paths` to the moved files or removing the obsolete rule with the user's acceptance
A `forbidden` or `absent` rule is never stale, and empty folders do not count for `kind = "dir"`

When `canon check` prints `warning: ... were not decided within the search limit`, rewrite those patterns into simpler regexes matching the same texts; when it prints `warning: ... was/were not compared, since ... has ! patterns`, check that pair by hand
Either warning marks a pair Canon could not prove clash-free, so leaving it unchecked can hide a real clash
