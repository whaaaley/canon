package cli

// The man page decide help prints, held byte for byte as the fenced block under the README's Usage heading.
const page = `NAME
    decide - check a project's decision log

SYNOPSIS
    decide check
    decide lint
    decide decide <id> accept|reject --key <k>
    decide help

DESCRIPTION
    decide reads decisions.toml in the current folder and reports each
    decision that contradicts another, each claim the governed files
    break, and each entry that matches no file, one problem per line.
    No language model is involved: the same log and files always give
    the same problems. Every run but a settled request and this page
    ends with a hint: line and a next: line for an agent.

COMMANDS
    check
        Read the log and print one line per problem. Refuses while
        the log differs from what the user last accepted.

    lint
        Run the same checks as check without the seal, for CI: reads
        and writes none of decide's state and files no request. Only
        check confirms the log is the one the user accepted.

    decide <id> accept|reject --key <k>
        Settle request <id> with the key in its <id>.key file. Only
        the user runs it, usually through saga's window.

    help, --help
        Print this page.

EXIT STATUS
    0   check and lint: the log is consistent; decide: the request was
        settled; help: the page was printed.
    1   check and lint: the log has problems, each printed on its own
        line.
    2   decide refused to run, printing why.

FILES
    decisions.toml
        The log, in the current folder, which holds all of decide's configuration
        as well as the log.

    $XDG_STATE_HOME/decide/<project>/
        The pinned log, its signing secret and the decided requests.

    $XDG_STATE_HOME/saga/unlock/<project>/decide/
        The requests waiting on the user, each <id>.toml and <id>.key.

ENVIRONMENT
    XDG_STATE_HOME
        Where decide keeps its state; $HOME/.local/state when unset.

    HOME
        Used when XDG_STATE_HOME is unset.
`
