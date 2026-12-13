package cli

const page = `NAME
    canon - check a project's rules

SYNOPSIS
    canon check
    canon show <path>...
    canon help

DESCRIPTION
    Canon reads canon.toml in the current folder and reports problems
    with the rules and the files. Every run ends with a hint: line and
    a next: line for an agent.

COMMANDS
    check
        Read the rules and print each problem.

    show <path>...
        Print each rule whose paths match any of the given paths, as
        its quoted title, why, and rejected options.

    help, --help
        Print this page.

EXIT STATUS
    0   check: no problems; show: the output was printed; help:
        the page was printed.
    1   check: problems, each printed on its own line.
    2   canon refused to run, printing why.

FILES
    canon.toml
        The rules, in the current folder, which hold all of canon's
        configuration as well as the rules.

`
