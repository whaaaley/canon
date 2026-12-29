# Start here

Canon checks your project against rules you write down.

## 1. Write a rule

Save this as `canon.toml` in your project's folder:

```toml
version = 4
ignore = [".git/**"]
uses = []

[keys]

[[rule]]
title = "No TODO in the source"
paths = ["src/**"]
claims = [{ op = "not contains", value = "TODO" }]
why = """
Open work belongs in the issue tracker, where someone will see it.
"""
```

The rule has four parts:

| Part | Says |
| --- | --- |
| `title` | what the rule is called |
| `paths` | which files it is about |
| `claims` | what must be true of them |
| `why` | the reason, shown to whoever breaks it |

`canon.toml` needs the lines above `[[rule]]` once. When you [split the rules](organize-rules.md), each further file needs only `version = 4`.

## 2. Check it

```sh
canon check
```

If a file breaks the rule, canon names the rule, the file and the reason:

```
"No TODO in the source": not contains "TODO" is held by src/greet.sh
  why: Open work belongs in the issue tracker, where someone will see it.
hint: 1 problem
next: fix each problem printed above, then run canon check again
```

Once the file is fixed:

```
hint: no problems
next: add each new rule to canon.toml, then run canon check again
```

## 3. See which rules a file falls under

```sh
canon show src/greet.sh
```

```
"No TODO in the source"
  why: Open work belongs in the issue tracker, where someone will see it.
hint: 1 matching rule
next: follow the rule printed above, then run canon check
```

## What next

| I want to | Read |
| --- | --- |
| forbid or require text or code | [Check what files say](check-text.md) |
| say which files must or must not exist | [Check which files exist](check-files.md) |
| hold a setting to a value | [Check a setting](check-settings.md) |
| skip a folder | [Skip a folder](organize-rules.md#skip-a-folder) |
| split my rules, share them, or make an exception | [Organize your rules](organize-rules.md) |
| understand a `Conflict:` line | [Fix two rules that clash](fix-a-clash.md) |
| look something up | [Reference](reference.md) |
