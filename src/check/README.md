# check

Runs a loaded rules file over a list of files on parallel workers and returns the problems and warnings.
It reads each file once and skips files no rule governs.

It leaves out the rules format, which src/rules loads, and the claims themselves, which src/engine evaluates.
