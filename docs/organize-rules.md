# Organize your rules

[Start here](start.md)

## Split the rules into files

Move `canon.toml` to `.canon/canon.toml`, then add files beside it:

```
.canon/
  canon.toml
  docs.toml
  tests.toml
```

Every file starts with `version = 4`. `ignore`, `gitignore` and `uses` stay in `.canon/canon.toml`.

A project has `canon.toml` or `.canon/`, never both.

## Share rules between projects

Put the shared file inside the project, as a copy or a Git submodule, and name it in `uses`:

```toml
uses = ["team/go.toml"]
```

A shared file looks like any file in `.canon/`. A rule in it may match nothing in your project, so canon doesn't report a misspelled path there. `canon show <path>` prints which rules a file falls under.

## Skip a folder

Add the folder to `ignore`, at the top of `canon.toml`. Canon then skips everything in it, for every rule:

```toml
ignore = [".git/**", "build/**"]
```

To skip what Git ignores too, add `gitignore = true` below it.

## Make an exception

`[[skip]]` leaves a rule out for some paths and keeps the reason:

```toml
[[skip]]
rule = "Return errors instead of panicking"
paths = ["src/legacy/**"]
why = """
The old importer is deleted next month.
"""
```

Once those files are gone, canon tells you to remove the exception:

```
"Return errors instead of panicking": skip src/legacy/** matches no path the rule governs
```

## Leave a rule out once

Name the rule by its title:

```sh
canon check --skip "Return errors instead of panicking"
```

Don't use this in hooks or CI.

## Find files without a rule

This lists every file that no rule is about:

```sh
canon uncovered
```
