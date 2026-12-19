# compare

The program scripts/bench-compare.sh builds to time canon against alint and ast-grep, and to count each project's lines of code.

It writes the same checks in each tool's own format, runs the tools in turn on a copy of this repository and on 10,000 generated Go files, and rewrites results.json and its three charts.

It is not part of canon: canon never imports it, and it reaches canon only as a built binary.
