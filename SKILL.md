---
name: decide
description: "Keeps a project's rules in decisions.toml checkable through the decide CLI: writes each rule with the paths it is about and its Text, Value or Path checks, and runs decide check until no rules clash, the files follow them, and none is stale. Use when adding, changing or rewriting a rule, running or reading decide check, or setting up decisions.toml."
---

Run every decide command from the folder holding `decisions.toml`, as `decide check`
decide reads `decisions.toml` from the working directory, so another directory reads another rules file or none

Read [README.md](README.md) for the file's fields and every problem check reports before writing a rule
The README states the file's schema, and check reports every field or key outside the schema as a problem

Add each rule the work makes as a new `[[rule]]` table, with a unique `title`, its `paths`, a `body` saying what was decided and why, and at least one check: a claim, a value rule, `forbidden`, `exists` or `absent`
A rule with no check states nothing decide can test, so check reports it

Write each check as the rule itself, holding exactly when the rule is followed
A check that holds whatever the code does passes every check while the rule is broken

Fix a claim `decide check` reports as broken by changing the files to follow it, or by editing its rule with the user's acceptance, never by loosening the check
check tests every check against the tree, so a check edited to pass reads as a rule followed when it is not

Fix a clash by editing one of the rules it names, reading the example the line gives as a text, path or value one rule needs and the other bans
check reports a clash only when no files can satisfy both rules, so no file edit can pass both

Rewrite the patterns of two rules a `warning: ... were not decided within the search limit` line names, which check prints only when the required claim's shortest text is held by the forbidden one or that text's own search passed the limit, into simpler ones matching exactly the same texts, rerunning `decide check`
check passes while it prints the warning, so a clash between those two claims goes unchecked, and a pattern changed in meaning to clear the warning reads as the same rule when it is not

Run `decide show <path>...` before changing files, reading each rule it lists as one the change must follow
show lists every rule whose paths match those files, so a rule missed there is one the change can break unnoticed

Split a choice that differs by path into two rules, using a `!` pattern in `paths` to leave paths out, rather than one rule with mixed checks
Every check in a rule applies to every path it governs, so a mixed rule clashes with itself

Change a rule by editing it in place, adding each option it now turns down to its `rejected` list with why
The file holds only the rules that stand, so `rejected` is the one record of what a rule replaced

Leave `[keys]` and `ignore` for the user to widen, showing the user each key, scope or pattern a rule needs added
An agent widening any of them weakens what check requires without the user's sign-off

Write a new file as `version = 3`, with `ignore`, `uses = []` and a `[keys]` table before the first `[[rule]]`, as the README's example shows
decide refuses any other version and reads no other format

Follow the `next:` line decide prints after every run except a successful `decide show` and `decide help`, reading its `hint:` first
The `hint:` line says what the result means, and the `next:` line names the one step to take

Run `decide check` until it exits 0, fixing each problem it prints
Exit 1 lists the problems, and while any malformed field or unknown key remains, check skips the clash, tree and stale checks until the malformed fields and unknown keys are fixed; exit 2 is a refusal whose `next:` line names the step to take

Show the user every rule you add, change or remove in decisions.toml before running decide check on it
decide checks the rules as written, so a rule loosened until the files pass passes unless a person reads the change
