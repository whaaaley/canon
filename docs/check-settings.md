# Check a setting

[Start here](start.md)

## Hold a config file to a value

Name the setting under `[keys]`, say where it stands, and write a rule on it:

```toml
[keys]
"test.coverage" = { scope = "project", source = { path = "package.json", at = ["jest", "coverageThreshold", "global", "lines"] } }

[[rule]]
title = "High coverage"
paths = ["src/**"]
rules = [{ key = "test.coverage", op = ">=", value = 80 }]
why = """
Bugs in the core cost the most.
"""
```

```
"High coverage": test.coverage is 70 in package.json, and the rule allows >= 80
```

`at` lists the names that lead to the value, outermost first. Canon reads `.json` and `.toml` files, but not YAML or JSON with comments.

A setting that isn't in the file is a problem too, since canon doesn't know the tool's default.

## Keep rules on one decision in agreement

Leave out the `source`. Canon then reads no file and only compares your rules:

```toml
[keys]
"db.engine" = { scope = "project", values = ["sqlite", "postgres"] }

[[rule]]
title = "Use SQLite"
paths = ["src/**"]
rules = [{ key = "db.engine", op = "=", value = "sqlite" }]
why = """
The app ships as one program, with no database to run.
"""

[[rule.rejected]]
option = "Postgres"
why = """
Needs a server to run and back up.
"""
```

If someone later adds a rule for `postgres`, canon reports a [clash](fix-a-clash.md). `rejected` keeps what you turned down, and `canon show` prints it.

## Allow different values in different folders

Use `scope = "file"`. Then only rules about the same file have to agree.
