package cli

const page = `NAME
    canon - check a project's rules

SYNOPSIS
    canon check [--skip <title>]...
    canon show <path>...
    canon uncovered
    canon --version
    canon help

DESCRIPTION
    Canon reads canon.toml, or the .canon folder, in the current
    folder and reports problems with the rules and the files.

COMMANDS
    check [--skip <title>]...
        Read the rules and print each problem. --skip leaves the rule
        with that title out for this run, and the output names it.

    show <path>...
        Print each rule whose paths match any of the given paths, as
        its quoted title, why, skips and rejected options.

    uncovered
        Print each file no rule's paths govern, ignored files and the
        rules themselves aside, then how many there are.

    --version, -v
        Print the version canon was built at, such as v0.7.24, or
        (devel) for a build outside a release.

    help, --help
        Print this page.

EXIT STATUS
    0   check: no problems; show and uncovered: the output was
        printed; --version: the version was printed; help: the page
        was printed.
    1   check: problems, each printed on its own line.
    2   canon refused to run, printing why.

FILES
    canon.toml
        The rules, in the current folder, which hold all of canon's
        configuration as well as the rules.

    .canon/
        The rules split across .toml files, read in name order, in
        place of canon.toml; .canon/canon.toml holds version, ignore
        and uses. canon refuses when both exist.

    <path>.toml
        A shared rules file that uses names by its path inside the
        project, checked with the project's own rules.

`
