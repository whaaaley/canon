---
name: decide
description: "Keeps a project's decision log in decisions.toml checkable through the decide CLI: logs each decision with the files it governs and the rules and claims it states, and runs decide check until the log holds no contradiction or stale entry. Use when logging, changing or superseding a decision, running or reading decide check, or setting up decisions.toml."
---

Run every decide command from the folder holding `decisions.toml`, as `decide check`
decide reads `decisions.toml` from the working directory, so another directory reads another log or none

Read [README.md](README.md) for the log's fields and every problem check reports before writing a decision
The README states the log's schema, and check reports every field or key outside the schema as a problem

Log each decision the work makes as a new `[[decision]]` table, with the next unused id, a `title`, its `files` globs, `decided_by`, `date`, a `body` saying what was decided, why and what it rejected, and at least one rule or claim
A decision with no rules or claims is judged only by a reader, so check reports an active decision with no rules or claims whose id the user has not listed in `unclaimed`

Write each rule or claim as the decision itself, a rule `{ key, op, value }` or a claim `{ op, value }` that holds exactly when the decision is followed
A claim that holds whatever the code does passes every check while the decision is broken

Fix a claim `decide check` reports as broken by changing the files to follow it, or by superseding its decision with one the user accepts, never by loosening the claim
check tests every claim against its governed files, so a claim edited to pass reads as a decision followed when it is not

Fix a claim conflict by superseding one of the two decisions, reading the example text the conflict line gives as a text one claim requires and the other forbids
check reports a required and a forbidden claim only when no text can satisfy both on the files they share, so no file edit can pass both

Rewrite the patterns of two decisions a `warning: ... were not decided within the search limit` line names, which check prints only when the required claim's shortest text is held by the forbidden one or that text's own search passed the limit, into simpler ones matching exactly the same texts, rerunning `decide check`, and supersede a decision with the user's sign-off for any change in what a pattern matches
check passes while it prints the warning, so a contradiction between those two claims goes unchecked, and a pattern changed in meaning to clear the warning reads as the same decision when it is not

Split a choice that differs by path into two decisions, using `except` to leave files out, rather than one decision with mixed rules
Every rule in a decision applies to every file it governs, so a mixed decision conflicts with itself

Name the agent in `decided_by` for a decision the agent made, never the user
The log records who made each choice, so crediting the user with an agent's decision misstates what the user signed off

Change a decision by adding a new decision that supersedes the old decision, setting `supersedes` on the new decision and `superseded_by` on the old decision
check reports a supersede link that only one of the two decisions states, and editing a decision in place loses the record of what the decision replaced

Leave `[keys]`, `unclaimed` and `ignore` for the user to widen, showing the user each key, scope, id or glob a decision needs added
An agent widening any of them weakens what check requires without the user's sign-off

Write a new log as `version = 2`, with `unclaimed`, `ignore` and a `[keys]` table before the first `[[decision]]`, as the README's log example shows
decide refuses any other version and reads no other format

Follow the `next:` line decide prints after every run except a successful `decide decide` and `decide help`, reading its `hint:` first
The `hint:` line says what the result means, and the `next:` line names the one step to take

Run `decide lint` only in CI, keeping `decide check` as every local and saga gate
lint skips the seal, so a pass there shows the files follow a log the user may never have accepted

Run `decide check` until it exits 0, fixing each problem it prints
Exit 1 lists the log's problems, and while any malformed field or unknown key remains, check skips the contradiction, claim and stale-glob checks until the malformed fields and unknown keys are fixed; exit 2 is a refusal whose `next:` line names the step to take

Wait for the user when decide refuses with `not pinned yet`, `waits on the user` or `changed outside decide`, reporting the request id it names
Only the user settles a request, and decide refuses every run while the log holds a change the user has not accepted

Put an entry back as pinned when decide prints `next: put <entry> back as pinned`
The user rejected that change, so decide files no new request and refuses until the entry matches what was accepted

Never run `decide decide`, or read a file under decide's state folder or a `.key` in its request folder, unless the user directs it
A decision the agent settles itself is the hand edit the seal exists to catch

Run `scripts/check structure` after adding, moving or renaming a file in decide's own repository
konsistent.json states the layout's conventions, so a file a convention covers fails the check while it breaks that convention
