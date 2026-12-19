# shown

Writes a path the way a person should see it: as it is when it is valid UTF-8 of printable runes, and Go-quoted otherwise, so a newline or stray byte in a file name cannot break a line of output.

It leaves out shell quoting and terminal escapes; the quoted form is for reading, not pasting into a shell.
