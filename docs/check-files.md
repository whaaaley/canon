# Check which files exist

[Start here](start.md)

## Require a file beside another

This rule needs a test beside every component, except each `index.tsx`:

```toml
[[rule]]
title = "Test every component"
paths = ["src/{area}/{name}.tsx", "!src/{area}/index.tsx"]
exists = ["src/${area}/${name}.test.ts"]
why = """
A component without a test breaks unseen.
"""
```

`{name}` remembers a part of the path, and `${name}` uses it again. The path with `!` is an exception.

```
"Test every component": src/ui/card.tsx needs src/ui/card.test.ts
```

## Forbid files

This rule allows no `.cjs` file under `src/`:

```toml
[[rule]]
title = "No CommonJS files"
paths = ["src/**/*.cjs"]
forbidden = true
why = """
The project uses ES modules only.
"""
```

```
"No CommonJS files": src/old.cjs is forbidden
```

## Forbid a file beside another

`absent` is the opposite of `exists`. With `unless`, the rule applies only while a file is missing:

```toml
[[rule]]
title = "Migrations live beside a schema"
paths = ["src/{name}"]
kind = "dir"
unless = ["src/${name}/schema.ts"]
absent = ["src/${name}/migrations"]
why = """
Migrations without a schema are left over.
"""
```

```
"Migrations live beside a schema": src/billing needs src/billing/migrations absent
```

`kind = "dir"` makes the rule about folders. An empty folder counts as missing. `if` is the opposite of `unless`: the rule applies only while a file exists.

## Turn a folder's name into a component's

`${name:pascal}` writes `open-ai` as `OpenAi`:

```toml
[[rule]]
title = "Each provider has a nav"
paths = ["src/providers/{provider}"]
kind = "dir"
exists = ["src/nav/${provider:pascal}Nav.tsx"]
why = """
Without a nav, nobody can reach the provider.
"""
```

```
"Each provider has a nav": src/providers/open-ai needs src/nav/OpenAiNav.tsx
```
