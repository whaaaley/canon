# glob

Parses a slash-path pattern once and matches many paths against it: literals, `*`, `**`, and named `{name}` captures with optional constraints.
It also reports whether a pattern is exact or literal, a sample path it matches, and the regular language it accepts.

It leaves out file-system walking, ignore files and anything about rules; callers bring the paths.
